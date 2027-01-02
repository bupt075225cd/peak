// Package service 家庭资产账本业务逻辑。
//
// 本层是唯一接触明文的地方：仓储返回密文行，服务在内存中校验行 MAC 后解密、
// 聚合、再按需重新加密写回。任何日志都不得输出金额、名称与成员名。
package service

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"peak/apps/asset-service/internal/marketdata"
	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// 金额与字段边界。
const (
	// MaxAmountCents 单条金额上限（1 亿元），避免异常输入撑爆聚合。
	MaxAmountCents int64 = 100_000_000_00
	// MaxNameLen 名称长度上限（字符数）。
	MaxNameLen = 64
	// MaxNoteLen 备注长度上限。
	MaxNoteLen = 200
	// MaxMemberNameLen 成员昵称长度上限。
	MaxMemberNameLen = 32
	// MaxMembers 成员数量上限。
	MaxMembers = 20
	// MaxListLimit 列表单页上限。
	MaxListLimit = 100
	// MaxAssets 资产库条目上限。
	MaxAssets = 200
	// MaxSharesScaled 单笔交易数量上限（1e4 定点，即 10 亿股/份）。
	MaxSharesScaled int64 = 1_000_000_000 * 1_0000
	// MaxPriceScaled 单笔价格上限（1e4 定点，即 100 万元）。
	MaxPriceScaled int64 = 100_0000 * 1_0000
	// MaxShareAdjustRatio 份额合并/拆分比例上限（每 from 份最多折算为 to 份）。
	MaxShareAdjustRatio int64 = 10_000
	// sharesScale 数量定点倍数：1e4，支持场外基金 0.0001 份。
	sharesScale int64 = 1_0000
	// priceScale 价格定点倍数：1e4，支持 0.0001 元。
	priceScale int64 = 1_0000
	// amountDivisor 数量 × 价格 → 分 的除数（1e4 × 1e4 / 100）。
	amountDivisor int64 = sharesScale * priceScale / 100
)

// Options 服务可调参数。
type Options struct {
	ReauthWindow      time.Duration
	MaxItems          int
	DeletionGraceDays int
	// MaxReturnRecords 收益页单类记录（市值 / 流水）条数上限。
	MaxReturnRecords int
	// QuoteReadyAt 当日行情就绪时刻（东八区自 00:00 起）：在此之前不把今天算作缺失。
	QuoteReadyAt time.Duration
	// QuoteInteractiveWait 交互请求等待行情回补的最长时间；超时后剩余抓取转后台继续。
	QuoteInteractiveWait time.Duration
	// ExportRatePerMinute / ImportRatePerMinute 导出与导入按用户限频（次/分钟）。
	// 计数包含失败尝试，防止新鲜令牌被盗后批量拖库或对口令暴力试错。
	ExportRatePerMinute int
	ImportRatePerMinute int
}

// 隐私导出/导入操作标识（限流桶键）。
const (
	privacyOpExport = "export"
	privacyOpImport = "import"
)

// Service 账本业务服务。
type Service struct {
	repo    *repository.Repository
	keys    *security.Keys
	opts    Options
	now     func() time.Time
	quotes  marketdata.Provider
	symbols marketdata.SymbolSource
	fx      marketdata.FxProvider
	log     *zap.Logger

	// 导出/导入滑动窗口限流状态（进程内；单实例部署）。
	limitMu   sync.Mutex
	exportOps map[string][]time.Time
	importOps map[string][]time.Time

	// 后台行情回补任务（按行情来源 + 区间 + 标的去重）。
	quoteMu   sync.Mutex
	quoteJobs map[string]chan error
}

// New 创建服务。
func New(repo *repository.Repository, keys *security.Keys, opts Options) *Service {
	if opts.MaxItems <= 0 {
		opts.MaxItems = 2000
	}
	if opts.DeletionGraceDays <= 0 {
		opts.DeletionGraceDays = domain.LedgerDeletionGraceDays
	}
	if opts.ReauthWindow <= 0 {
		opts.ReauthWindow = 5 * time.Minute
	}
	if opts.MaxReturnRecords <= 0 {
		opts.MaxReturnRecords = 5000
	}
	if opts.QuoteReadyAt <= 0 {
		opts.QuoteReadyAt = defaultQuoteReadyAt
	}
	if opts.QuoteInteractiveWait <= 0 {
		opts.QuoteInteractiveWait = defaultQuoteInteractiveWait
	}
	if opts.ExportRatePerMinute <= 0 {
		opts.ExportRatePerMinute = 1
	}
	if opts.ImportRatePerMinute <= 0 {
		opts.ImportRatePerMinute = 1
	}
	return &Service{
		repo:      repo,
		keys:      keys,
		opts:      opts,
		now:       time.Now,
		quotes:    marketdata.NewMock(),
		symbols:   marketdata.NewMockSymbolSource(),
		fx:        marketdata.NewMockFx(),
		exportOps: map[string][]time.Time{},
		importOps: map[string][]time.Time{},
		quoteJobs: map[string]chan error{},
	}
}

// SetQuoteProvider 替换行情来源（由 main 按配置注入）。
func (s *Service) SetQuoteProvider(p marketdata.Provider) {
	if p == nil {
		s.quotes = marketdata.NewMock()
		return
	}
	s.quotes = p
}

// SetLogger 注入日志器（可选；未注入时降级路径仅上报指标）。
func (s *Service) SetLogger(log *zap.Logger) {
	s.log = log
}

// SetSymbolSource 替换资产名称检索来源（由 main 按配置注入）。
//
// 远端来源仅用于补齐本地字典缺失的全市场代码，失败时降级为本地结果。
func (s *Service) SetSymbolSource(src marketdata.SymbolSource) {
	if src == nil {
		s.symbols = marketdata.NewMockSymbolSource()
		return
	}
	s.symbols = src
}

// QuoteProviderName 返回当前行情来源名（状态展示用）。
func (s *Service) QuoteProviderName() string {
	if s.quotes == nil {
		return ""
	}
	return s.quotes.Name()
}

// nowUTC 返回规整到微秒精度的 UTC 时间。
//
// UpdatedAt 参与行 MAC，而数据库时间列（PostgreSQL timestamptz）只存微秒；
// 若写入纳秒，回读时精度已被截断，MAC 必然校验失败。写入前统一规整。
func (s *Service) nowUTC() time.Time {
	return security.RowTime(s.now())
}

// OwnerRef 把登录用户映射为业务伪名。
func (s *Service) OwnerRef(userID uint64) string {
	return s.keys.OwnerRef(userID)
}

// ReauthWindow 返回敏感操作允许的令牌新鲜度窗口。
func (s *Service) ReauthWindow() time.Duration { return s.opts.ReauthWindow }

// Meta 返回枚举元数据与同意状态（不需要先同意即可读取）。
func (s *Service) Meta(ctx context.Context, owner string) (*domain.LedgerMeta, error) {
	consent, err := s.repo.GetConsent(ctx, owner, domain.LedgerConsentPolicyVersion)
	if err != nil {
		return nil, err
	}
	return &domain.LedgerMeta{
		Categories:           domain.LedgerCategories(),
		Cashflow:             domain.LedgerCashflowMeta(),
		RiskTypes:            domain.LedgerRiskTypes(),
		Currencies:           domain.LedgerCurrencies(),
		Insurance:            domain.LedgerInsuranceEnums(),
		ConsentPolicyVersion: domain.LedgerConsentPolicyVersion,
		ConsentRequired:      consent == nil,
	}, nil
}

// ensureConsent 数据读写前校验单独同意是否已留痕。
func (s *Service) ensureConsent(ctx context.Context, repo *repository.Repository, owner string) error {
	consent, err := repo.GetConsent(ctx, owner, domain.LedgerConsentPolicyVersion)
	if err != nil {
		return err
	}
	if consent == nil {
		return bizerr.New(bizerr.CodeForbidden, "请先阅读并同意敏感个人信息处理告知")
	}
	return nil
}

// allowPrivacyOp 导出/导入按 owner 的滑动窗口限流：1 分钟内最多 opts 次数。
// 计数包含失败尝试（口令错误、校验未通过等），限制暴力试错与批量拖库。
func (s *Service) allowPrivacyOp(op, owner string) error {
	limit := s.opts.ExportRatePerMinute
	hits := &s.exportOps
	if op == privacyOpImport {
		limit, hits = s.opts.ImportRatePerMinute, &s.importOps
	}
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	now := s.now().UTC()
	cutoff := now.Add(-time.Minute)
	kept := (*hits)[owner][:0]
	for _, at := range (*hits)[owner] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= limit {
		return bizerr.New(bizerr.CodeRateLimited, "操作过于频繁，请 1 分钟后再试")
	}
	(*hits)[owner] = append(kept, now)
	return nil
}

// dekFor 读取或创建每用户密钥盐并派生 DEK。
func (s *Service) dekFor(ctx context.Context, repo *repository.Repository, owner string) ([]byte, int, error) {
	keyring, err := repo.GetKeyring(ctx, owner)
	if err != nil {
		return nil, 0, err
	}
	if keyring == nil {
		salt, err := security.NewSalt()
		if err != nil {
			return nil, 0, err
		}
		candidate := &domain.LedgerKeyring{OwnerRef: owner, Salt: salt, KeyVersion: s.keys.Version()}
		if err := repo.CreateKeyring(ctx, candidate); err != nil {
			// 并发首次写入：唯一键冲突时回退读取已存在的盐。
			if keyring, err = repo.GetKeyring(ctx, owner); err != nil || keyring == nil {
				return nil, 0, err
			}
		} else {
			keyring = candidate
		}
	}
	dek, err := s.keys.DeriveDEK(keyring.Salt, keyring.KeyVersion)
	if err != nil {
		return nil, 0, err
	}
	return dek, keyring.KeyVersion, nil
}

// ── 输入校验 ──────────────────────────────────────────────

// ItemInput 新增/更新条目的输入。
type ItemInput struct {
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	SubType     string  `json:"sub_type"`
	AmountCents int64   `json:"amount_cents"`
	Currency    string  `json:"currency"`
	RiskType    string  `json:"risk_type"`
	MemberID    *uint64 `json:"member_id"`
	Note        string  `json:"note"`
	// UpdatedAt 可选的更新时间（YYYY-MM-DD，默认当前时间，可回填历史日期）。
	UpdatedAt string `json:"updated_at,omitempty"`
}

// UpdateInput 更新输入，携带客户端版本号做乐观锁。
type UpdateInput struct {
	ItemInput
	Version uint32 `json:"version"`
}

// 直接标识符识别：命中即拒绝保存（从采集端杜绝身份证/银行卡/手机号入库）。
var (
	idCardRe   = regexp.MustCompile(`[1-9]\d{5}(19|20)\d{2}(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])\d{3}[\dXx]`)
	bankCardRe = regexp.MustCompile(`\d{16,19}`)
	phoneRe    = regexp.MustCompile(`1[3-9]\d{9}`)
)

// validateItem 校验并归一化输入。
func validateItem(in *ItemInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > MaxNameLen {
		return bizerr.New(bizerr.CodeInvalidArgument, "名称需为 1~64 个字符")
	}
	if in.AmountCents <= 0 || in.AmountCents > MaxAmountCents {
		return bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
	}
	if !isCategory(in.Category) {
		return bizerr.New(bizerr.CodeInvalidArgument, "资产分类不合法")
	}
	if in.Category == domain.LedgerCategoryInvestment {
		return bizerr.New(bizerr.CodeInvalidArgument, "投资理财已由投资收益页自动核算，请前往投资收益页记录")
	}
	if in.SubType == "" {
		in.SubType = defaultSubType(in.Category)
	}
	if !domain.LedgerSubTypeBelongsTo(in.Category, in.SubType) {
		return bizerr.New(bizerr.CodeInvalidArgument, "资产子类与分类不匹配")
	}
	if in.Currency == "" {
		in.Currency = domain.LedgerCurrencyCNY
	}
	if !isCurrency(in.Currency) {
		return bizerr.New(bizerr.CodeInvalidArgument, "币种不合法")
	}
	if in.RiskType == "" {
		in.RiskType = domain.LedgerRiskNone
	}
	if !isRiskType(in.RiskType) {
		return bizerr.New(bizerr.CodeInvalidArgument, "资产类型不合法")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > MaxNoteLen {
		return bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(in.Name + " " + in.Note); hit != "" {
		return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	return nil
}

// containsDirectIdentifier 返回命中的敏感模式说明。
func containsDirectIdentifier(text string) string {
	switch {
	case idCardRe.MatchString(text):
		return "疑似身份证号"
	case bankCardRe.MatchString(text):
		return "疑似银行卡号"
	case phoneRe.MatchString(text):
		return "疑似手机号"
	default:
		return ""
	}
}

func isCategory(key string) bool {
	for _, c := range domain.LedgerCategories() {
		if c.Key == key {
			return true
		}
	}
	return false
}

func isRiskType(key string) bool {
	for _, r := range domain.LedgerRiskTypes() {
		if r.Key == key {
			return true
		}
	}
	return false
}

func isCurrency(key string) bool {
	for _, c := range domain.LedgerCurrencies() {
		if c.Key == key {
			return true
		}
	}
	return false
}

func defaultSubType(category string) string {
	for _, c := range domain.LedgerCategories() {
		if c.Key == category && len(c.SubTypes) > 0 {
			return c.SubTypes[0].Key
		}
	}
	return ""
}

// notFound 统一越权/不存在语义：不泄露资源是否存在。
func notFound() error {
	return bizerr.New(bizerr.CodeNotFound, "记录不存在")
}
