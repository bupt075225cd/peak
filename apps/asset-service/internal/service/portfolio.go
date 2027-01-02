package service

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/observability"
	"peak/libs/security"
)

// maxSymbolResults 单次代码检索返回上限（本地与远端合并后仍受此限制）。
const maxSymbolResults = 20

// ── 资产库视图 ────────────────────────────────────────────

// SymbolView 资产字典条目（代码搜索用）。
type SymbolView struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Market   string `json:"market"`
	Currency string `json:"currency"`
}

// AssetInput 新增资产库条目。
type AssetInput struct {
	Symbol   string `json:"symbol"`
	Alias    string `json:"alias"`
	Kind     string `json:"kind"`
	Market   string `json:"market"`
	Currency string `json:"currency"`
}

// AssetPatchInput 修改类别、别名或归档状态。
type AssetPatchInput struct {
	Kind     *string `json:"kind"`
	Alias    *string `json:"alias"`
	Archived *bool   `json:"archived"`
}

// AssetView 资产库条目视图。
type AssetView struct {
	ID        uint64    `json:"id"`
	Symbol    string    `json:"symbol"`
	Name      string    `json:"name"`
	Alias     string    `json:"alias"`
	Kind      string    `json:"kind"`
	KindLabel string    `json:"kind_label"`
	Market    string    `json:"market"`
	Currency  string    `json:"currency"`
	Archived  bool      `json:"archived"`
	CreatedAt time.Time `json:"created_at"`
}

// TradeInput 新增交易。
type TradeInput struct {
	AssetID      uint64 `json:"asset_id"`
	Symbol       string `json:"symbol"`
	TradeDate    string `json:"trade_date"`
	Direction    string `json:"direction"`
	SharesScaled int64  `json:"shares_scaled"`
	PriceScaled  int64  `json:"price_scaled"`
	FeeCents     int64  `json:"fee_cents"`
	Note         string `json:"note"`
	// UnknownPrice 场外基金未知价申购：价格留空，T+1 确认净值。
	UnknownPrice bool `json:"unknown_price"`
	// MemberID 归属成员（nil = 本人）。
	MemberID *uint64 `json:"member_id"`
	// RiskType 交易类型：stable/long，缺省 long。
	RiskType string `json:"risk_type"`
}

// TradeView 交易视图（金额单位为分，数量/价格为 1e4 定点）。
type TradeView struct {
	ID           uint64 `json:"id"`
	AssetID      uint64 `json:"asset_id"`
	Symbol       string `json:"symbol"`
	Name         string `json:"name"`
	TradeDate    string `json:"trade_date"`
	Direction    string `json:"direction"`
	Status       string `json:"status"`
	RiskType     string `json:"risk_type"`
	SharesScaled int64  `json:"shares_scaled"`
	PriceScaled  int64  `json:"price_scaled"`
	FeeCents     int64  `json:"fee_cents"`
	AmountCents  int64  `json:"amount_cents"`
	// 以下为列表展示用的人民币折算值（仅 ListTrades 填充，外币记录按交易日汇率折算）。
	AmountCNYCents *int64    `json:"amount_cny_cents,omitempty"`
	FeeCNYCents    *int64    `json:"fee_cny_cents,omitempty"`
	PriceCNYScaled *int64    `json:"price_cny_scaled,omitempty"`
	Note           string    `json:"note"`
	MemberID       *uint64   `json:"member_id"`
	MemberName     string    `json:"member_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// TradeUpdateInput 修改交易：只允许调整类型与备注。
type TradeUpdateInput struct {
	RiskType *string `json:"risk_type"`
	Note     *string `json:"note"`
}

// CashAccountView 期初现金视图。
type CashAccountView struct {
	Currency     string `json:"currency"`
	OpeningDate  string `json:"opening_date"`
	OpeningCents int64  `json:"opening_cents"`
}

// CashAdjustmentInput 新增现金调整（分红/票息/费用/税）。
type CashAdjustmentInput struct {
	Symbol      string `json:"symbol"`
	Kind        string `json:"kind"`
	AdjustDate  string `json:"adjust_date"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
	// MemberID 归属成员（nil = 本人）。
	MemberID *uint64 `json:"member_id"`
}

// CashAdjustmentView 现金调整视图。
type CashAdjustmentView struct {
	ID          uint64 `json:"id"`
	Symbol      string `json:"symbol"`
	Kind        string `json:"kind"`
	AdjustDate  string `json:"adjust_date"`
	AmountCents int64  `json:"amount_cents"`
	// AmountCNYCents 列表展示用的人民币折算值（仅 ListCashAdjustments 填充）。
	AmountCNYCents *int64    `json:"amount_cny_cents,omitempty"`
	Note           string    `json:"note"`
	MemberID       *uint64   `json:"member_id"`
	MemberName     string    `json:"member_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// DividendReinvestmentInput 红利再投资：用户只需提供确认日期与分红所得份额，
// 净值优先使用显式传入的 price_scaled，否则按确认日（或之前最近可得）单位净值自动解析。
type DividendReinvestmentInput struct {
	Symbol       string  `json:"symbol"`
	AdjustDate   string  `json:"adjust_date"`
	SharesScaled int64   `json:"shares_scaled"`
	PriceScaled  int64   `json:"price_scaled"`
	Note         string  `json:"note"`
	MemberID     *uint64 `json:"member_id"`
}

// DividendReinvestmentView 红利再投资结果：同时生成一条现金分红与一笔买入交易。
type DividendReinvestmentView struct {
	Adjustment  CashAdjustmentView `json:"adjustment"`
	Trade       TradeView          `json:"trade"`
	PriceScaled int64              `json:"price_scaled"`
	PriceDate   string             `json:"price_date"`
	AmountCents int64              `json:"amount_cents"`
}

// ShareAdjustmentInput 新增份额调整（基金份额合并/拆分）。
type ShareAdjustmentInput struct {
	Symbol     string `json:"symbol"`
	Kind       string `json:"kind"`
	AdjustDate string `json:"adjust_date"`
	// RatioFrom/RatioTo 表示每 RatioFrom 份旧份额折算为 RatioTo 份新份额：
	// 合并时 RatioTo < RatioFrom，拆分时 RatioTo > RatioFrom。
	RatioFrom int64  `json:"ratio_from"`
	RatioTo   int64  `json:"ratio_to"`
	Note      string `json:"note"`
}

// ShareAdjustmentView 份额调整视图。
type ShareAdjustmentView struct {
	ID         uint64    `json:"id"`
	Symbol     string    `json:"symbol"`
	Kind       string    `json:"kind"`
	AdjustDate string    `json:"adjust_date"`
	RatioFrom  int64     `json:"ratio_from"`
	RatioTo    int64     `json:"ratio_to"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

// ── 密封小工具 ────────────────────────────────────────────

func (s *Service) sealInt(dek []byte, owner, rowUID, field string, value int64) ([]byte, error) {
	return s.keys.Seal(dek, []byte(strconv.FormatInt(value, 10)), security.BuildAAD(owner, rowUID, field))
}

func (s *Service) sealText(dek []byte, owner, rowUID, field, value string) ([]byte, error) {
	return s.keys.Seal(dek, []byte(value), security.BuildAAD(owner, rowUID, field))
}

func (s *Service) openInt(dek []byte, owner, rowUID, field string, sealed []byte) (int64, error) {
	plain, err := s.keys.Open(dek, sealed, security.BuildAAD(owner, rowUID, field))
	if err != nil {
		return 0, bizerr.New(bizerr.CodeInternal, "数据解密失败")
	}
	value, err := strconv.ParseInt(string(plain), 10, 64)
	if err != nil {
		return 0, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
	}
	return value, nil
}

func (s *Service) openText(dek []byte, owner, rowUID, field string, sealed []byte) (string, error) {
	plain, err := s.keys.Open(dek, sealed, security.BuildAAD(owner, rowUID, field))
	if err != nil {
		return "", bizerr.New(bizerr.CodeInternal, "数据解密失败")
	}
	return string(plain), nil
}

// openMemberSnapshot 解密成员名快照；成员归属上线前的旧记录没有快照，返回空串。
func (s *Service) openMemberSnapshot(dek []byte, owner, rowUID string, sealed []byte) (string, error) {
	if len(sealed) == 0 {
		return "", nil
	}
	return s.openText(dek, owner, rowUID, "member_name", sealed)
}

// memberKey 把可空成员 ID 转成行 MAC 使用的整数（0 表示未归属）。
func memberKey(id *uint64) uint64 {
	if id == nil {
		return 0
	}
	return *id
}

// ── 资产字典 ──────────────────────────────────────────────

var symbolPattern = regexp.MustCompile(`^[0-9A-Za-z.\-]{2,16}$`)

// SearchSymbols 代码/名称搜索（公开数据，不需要隐私同意）。
//
// 先查本地字典；结果不足且配置了远端来源时，再向全市场检索补齐，
// 并把命中的代码写回字典作为缓存。远端失败只降级为本地结果，不影响页面。
func (s *Service) SearchSymbols(ctx context.Context, keyword string) ([]SymbolView, error) {
	keyword = strings.TrimSpace(keyword)
	rows, err := s.repo.SearchSymbols(ctx, keyword, maxSymbolResults)
	if err != nil {
		return nil, err
	}
	out := make([]SymbolView, 0, maxSymbolResults)
	seen := make(map[string]bool, maxSymbolResults)
	exact := false
	upper := strings.ToUpper(keyword)
	for _, row := range rows {
		seen[row.Symbol] = true
		if row.Symbol == upper {
			exact = true
		}
		out = append(out, SymbolView{
			Symbol: row.Symbol, Name: row.Name, Kind: row.Kind,
			Market: row.Market, Currency: row.Currency,
		})
	}
	// 本地已能精确命中代码时不再请求远端（缓存命中零外呼）；名称/前缀检索才补齐。
	if exact || len([]rune(keyword)) < 2 || len(out) >= maxSymbolResults || s.symbols == nil {
		return out, nil
	}

	infos, err := s.symbols.Search(ctx, keyword, maxSymbolResults)
	if err != nil {
		provider := s.symbols.Name()
		observability.LedgerSymbolSourceFallbackTotal.WithLabelValues(provider).Inc()
		if s.log != nil {
			s.log.Warn("symbol source fallback to local dictionary",
				zap.String("provider", provider), zap.String("error", err.Error()))
		}
		return out, nil
	}
	now := s.nowUTC()
	fresh := make([]domain.MarketSymbol, 0, len(infos))
	for _, info := range infos {
		if seen[info.Symbol] {
			continue
		}
		seen[info.Symbol] = true
		out = append(out, SymbolView{
			Symbol: info.Symbol, Name: info.Name, Kind: info.Kind,
			Market: info.Market, Currency: info.Currency,
		})
		fresh = append(fresh, domain.MarketSymbol{
			Symbol: info.Symbol, Name: info.Name, Kind: info.Kind,
			Market: info.Market, Currency: info.Currency, UpdatedAt: now,
		})
		if len(out) >= maxSymbolResults {
			break
		}
	}
	if len(fresh) > 0 {
		// 写缓存失败不影响本次检索结果，下次输入会再次尝试。
		if err := s.repo.UpsertSymbols(ctx, fresh); err != nil {
			if s.log != nil {
				s.log.Warn("symbol cache write failed", zap.String("provider", s.symbols.Name()), zap.String("error", err.Error()))
			}
		}
	}
	return out, nil
}

// ── 资产库 CRUD ───────────────────────────────────────────

// ListAssets 返回用户资产库（含归档条目，前端按 archived 过滤）。
func (s *Service) ListAssets(ctx context.Context, owner string) ([]AssetView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	return s.listAssets(ctx, owner, true)
}

func (s *Service) listAssets(ctx context.Context, owner string, includeArchived bool) ([]AssetView, error) {
	return s.listAssetsWithRepo(ctx, s.repo, owner, includeArchived)
}

func (s *Service) listAssetsWithRepo(ctx context.Context, repo *repository.Repository, owner string, includeArchived bool) ([]AssetView, error) {
	rows, err := repo.ListAssets(ctx, owner, includeArchived)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []AssetView{}, nil
	}
	symbols := make([]string, 0, len(rows))
	for _, row := range rows {
		symbols = append(symbols, row.Symbol)
	}
	dict, err := repo.ListSymbols(ctx, symbols)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(dict))
	for _, item := range dict {
		names[item.Symbol] = item.Name
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]AssetView, 0, len(rows))
	for i := range rows {
		view, err := s.openAsset(dek, &rows[i], names[rows[i].Symbol])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

func (s *Service) openAsset(dek []byte, row *domain.LedgerPortfolioAsset, dictName string) (*AssetView, error) {
	mac := security.AssetRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Symbol: row.Symbol, Kind: row.Kind,
		Market: row.Market, Currency: row.Currency, Archived: row.Archived,
		KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt, AliasCipher: row.AliasCipher,
	}
	if !s.keys.VerifyRowMAC(mac.Canonical(), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	alias, err := s.openText(dek, row.OwnerRef, row.RowUID, "alias", row.AliasCipher)
	if err != nil {
		return nil, err
	}
	name := dictName
	if name == "" {
		name = alias
	}
	if alias == "" {
		alias = name
	}
	return &AssetView{
		ID: row.ID, Symbol: row.Symbol, Name: name, Alias: alias,
		Kind: row.Kind, KindLabel: domain.LedgerAssetKindLabel(row.Kind),
		Market: row.Market, Currency: row.Currency, Archived: row.Archived,
		CreatedAt: row.CreatedAt,
	}, nil
}

// CreateAsset 新增资产库条目：代码优先取字典，缺失时允许自定义。
func (s *Service) CreateAsset(ctx context.Context, owner, traceID string, in AssetInput) (*AssetView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	symbol := strings.ToUpper(strings.TrimSpace(in.Symbol))
	if !symbolPattern.MatchString(symbol) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "资产代码格式不正确")
	}
	dict, err := s.repo.GetSymbol(ctx, symbol)
	if err != nil {
		return nil, err
	}

	// 用户显式选择的类别优先：LOF 等同一代码兼具场内/场外份额的基金，
	// 字典只能缓存一种类别，需允许用户按实际份额类型覆盖。
	kind := strings.TrimSpace(in.Kind)
	if kind == "" && dict != nil {
		kind = dict.Kind
	}
	if !domain.LedgerAssetKindValid(kind) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "资产类别不合法")
	}
	currency := strings.TrimSpace(in.Currency)
	if currency == "" && dict != nil {
		currency = dict.Currency
	}
	if currency == "" {
		currency = domain.LedgerCurrencyCNY
	}
	if !isCurrency(currency) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "币种不合法")
	}
	market := strings.TrimSpace(in.Market)
	if market == "" && dict != nil {
		market = dict.Market
	}

	alias := strings.TrimSpace(in.Alias)
	if alias == "" && dict != nil {
		alias = dict.Name
	}
	if alias == "" {
		alias = symbol
	}
	if len([]rune(alias)) > MaxNameLen {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "名称不超过 64 个字符")
	}
	if hit := containsDirectIdentifier(alias); hit != "" {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}

	var view *AssetView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		existing, err := tx.GetAssetBySymbol(ctx, owner, symbol)
		if err != nil {
			return err
		}
		if existing != nil {
			return bizerr.New(bizerr.CodeInvalidArgument, "该资产已在库中")
		}
		count, err := tx.CountAssets(ctx, owner)
		if err != nil {
			return err
		}
		if count >= MaxAssets {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产数量已达上限，请先归档不再持有的标的")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		aliasCipher, err := s.sealText(dek, owner, rowUID, "alias", alias)
		if err != nil {
			return err
		}
		row := &domain.LedgerPortfolioAsset{
			OwnerRef: owner, RowUID: rowUID, Symbol: symbol, AliasCipher: aliasCipher,
			Kind: kind, Market: market, Currency: currency,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.assetRow(row).Canonical())
		if err := tx.CreateAsset(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "asset.create", "asset", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		dict, err := s.repo.GetSymbol(ctx, row.Symbol)
		if err != nil {
			return err
		}
		name := aliasOf(dict)
		if name == "" {
			name = alias
		}
		view = &AssetView{
			ID: row.ID, Symbol: symbol, Name: name, Alias: alias,
			Kind: kind, KindLabel: domain.LedgerAssetKindLabel(kind),
			Market: market, Currency: currency, CreatedAt: row.CreatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func aliasOf(dict *domain.MarketSymbol) string {
	if dict == nil {
		return ""
	}
	return dict.Name
}

// UpdateAsset 修改类别、别名或归档状态。
func (s *Service) UpdateAsset(ctx context.Context, owner, traceID string, id uint64, in AssetPatchInput) (*AssetView, error) {
	var view *AssetView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetAsset(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		alias, err := s.openText(dek, row.OwnerRef, row.RowUID, "alias", row.AliasCipher)
		if err != nil {
			return err
		}
		if in.Alias != nil {
			next := strings.TrimSpace(*in.Alias)
			if next == "" || len([]rune(next)) > MaxNameLen {
				return bizerr.New(bizerr.CodeInvalidArgument, "名称需为 1~64 个字符")
			}
			if hit := containsDirectIdentifier(next); hit != "" {
				return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
			}
			alias = next
		}
		archived := row.Archived
		if in.Archived != nil {
			archived = *in.Archived
		}
		kind := row.Kind
		if in.Kind != nil {
			next := strings.TrimSpace(*in.Kind)
			if !domain.LedgerAssetKindValid(next) {
				return bizerr.New(bizerr.CodeInvalidArgument, "资产类别不合法")
			}
			if next != kind {
				if err := s.ensureKindCompatible(ctx, tx, owner, row.ID, next, dek); err != nil {
					return err
				}
				kind = next
			}
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		aliasCipher, err := s.sealText(dek, owner, rowUID, "alias", alias)
		if err != nil {
			return err
		}
		row.RowUID, row.AliasCipher, row.Archived, row.Kind = rowUID, aliasCipher, archived, kind
		row.KeyVersion, row.UpdatedAt = keyVersion, now
		row.RowMAC = s.keys.RowMAC(s.assetRow(row).Canonical())
		if err := tx.UpdateAsset(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "asset.update", "asset", strconv.FormatUint(id, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		dict, err := s.repo.GetSymbol(ctx, row.Symbol)
		if err != nil {
			return err
		}
		view, err = s.openAsset(dek, row, aliasOf(dict))
		return err
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// ensureKindCompatible 校验已有交易是否兼容目标资产类别：
// 按净值待确认的交易仅场外基金支持；数量需满足目标类别的精度步长；
// 现金类别不参与行情与持仓核算，不允许已有交易的资产改入。
func (s *Service) ensureKindCompatible(ctx context.Context, tx *repository.Repository, owner string, assetID uint64, kind string, dek []byte) error {
	rows, err := tx.ListTradesByAsset(ctx, owner, assetID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	if kind == domain.LedgerAssetCash {
		return bizerr.New(bizerr.CodeInvalidArgument, "已有交易记录的资产不能改为现金类别")
	}
	step := sharesStep(kind)
	for i := range rows {
		if kind != domain.LedgerAssetFundOTC && rows[i].Status == domain.LedgerTradePendingNAV {
			return bizerr.New(bizerr.CodeInvalidArgument, "已有待确认净值的交易，仅场外基金支持")
		}
		shares, err := s.openInt(dek, rows[i].OwnerRef, rows[i].RowUID, "shares", rows[i].SharesCipher)
		if err != nil {
			return err
		}
		if shares%step != 0 {
			return bizerr.New(bizerr.CodeInvalidArgument, "已有交易的数量精度与新类别不符，无法修改类别")
		}
	}
	return nil
}

func (s *Service) assetRow(row *domain.LedgerPortfolioAsset) security.AssetRow {
	return security.AssetRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Symbol: row.Symbol, Kind: row.Kind,
		Market: row.Market, Currency: row.Currency, Archived: row.Archived,
		KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt, AliasCipher: row.AliasCipher,
	}
}

// ── 交易流水 ──────────────────────────────────────────────

// ListTrades 返回按业务日升序的交易。
func (s *Service) ListTrades(ctx context.Context, owner string) ([]TradeView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	trades, err := s.loadTrades(ctx, owner)
	if err != nil {
		return nil, err
	}
	return s.enrichTradesCNY(ctx, s.repo, owner, trades)
}

func (s *Service) loadTrades(ctx context.Context, owner string) ([]TradeView, error) {
	return s.loadTradesWithRepo(ctx, s.repo, owner)
}

func (s *Service) loadTradesWithRepo(ctx context.Context, repo *repository.Repository, owner string) ([]TradeView, error) {
	rows, err := repo.ListTrades(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []TradeView{}, nil
	}
	assets, err := repo.ListAssets(ctx, owner, true)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(assets))
	for _, a := range assets {
		names[a.Symbol] = a.Symbol
	}
	dict, err := repo.ListSymbols(ctx, keysOf(names))
	if err != nil {
		return nil, err
	}
	for _, item := range dict {
		names[item.Symbol] = item.Name
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]TradeView, 0, len(rows))
	for i := range rows {
		view, err := s.openTrade(dek, &rows[i], names[rows[i].Symbol])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (s *Service) openTrade(dek []byte, row *domain.LedgerTrade, name string) (*TradeView, error) {
	mac := s.tradeRow(row)
	if !s.keys.VerifyTradeMAC(mac, row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	shares, err := s.openInt(dek, row.OwnerRef, row.RowUID, "shares", row.SharesCipher)
	if err != nil {
		return nil, err
	}
	price, err := s.openInt(dek, row.OwnerRef, row.RowUID, "price", row.PriceCipher)
	if err != nil {
		return nil, err
	}
	fee, err := s.openInt(dek, row.OwnerRef, row.RowUID, "fee", row.FeeCipher)
	if err != nil {
		return nil, err
	}
	amount, err := s.openInt(dek, row.OwnerRef, row.RowUID, "amount", row.AmountCipher)
	if err != nil {
		return nil, err
	}
	note, err := s.openText(dek, row.OwnerRef, row.RowUID, "note", row.NoteCipher)
	if err != nil {
		return nil, err
	}
	memberName, err := s.openMemberSnapshot(dek, row.OwnerRef, row.RowUID, row.MemberCipher)
	if err != nil {
		return nil, err
	}
	return &TradeView{
		ID: row.ID, AssetID: row.AssetID, Symbol: row.Symbol, Name: name,
		TradeDate: row.TradeDate, Direction: row.Direction, Status: row.Status,
		RiskType:     normalizedTradeRisk(row.RiskType),
		SharesScaled: shares, PriceScaled: price, FeeCents: fee, AmountCents: amount,
		Note: note, MemberID: row.MemberID, MemberName: memberName, CreatedAt: row.CreatedAt,
	}, nil
}

func (s *Service) tradeRow(row *domain.LedgerTrade) security.TradeRow {
	return security.TradeRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, AssetID: row.AssetID, Symbol: row.Symbol,
		TradeDate: row.TradeDate, Direction: row.Direction, Status: row.Status,
		RiskType:   normalizedTradeRisk(row.RiskType),
		KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt,
		SharesCipher: row.SharesCipher, PriceCipher: row.PriceCipher,
		FeeCipher: row.FeeCipher, AmountCipher: row.AmountCipher, NoteCipher: row.NoteCipher,
		MemberID: memberKey(row.MemberID), MemberCipher: row.MemberCipher,
	}
}

// normalizedTradeRisk 返回有效交易类型；历史空值按默认长期处理。
func normalizedTradeRisk(raw string) string {
	if domain.LedgerTradeRiskValid(raw) {
		return raw
	}
	return domain.LedgerTradeRiskDefault
}

// parseTradeRisk 校验输入的交易类型；空值取默认长期。
func parseTradeRisk(raw string) (string, error) {
	risk := strings.TrimSpace(raw)
	if risk == "" {
		return domain.LedgerTradeRiskDefault, nil
	}
	if !domain.LedgerTradeRiskValid(risk) {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "交易类型只能选择稳健或长期")
	}
	return risk, nil
}

// tradeAmountCents 数量 × 价格 → 分（四舍五入），使用整数运算避免浮点误差。
func tradeAmountCents(sharesScaled, priceScaled int64) int64 {
	if sharesScaled <= 0 || priceScaled <= 0 {
		return 0
	}
	return (sharesScaled*priceScaled + amountDivisor/2) / amountDivisor
}

// sharesStep 返回该类资产允许的最小数量步长（1e4 定点）。
func sharesStep(kind string) int64 {
	switch kind {
	case domain.LedgerAssetFundOTC:
		return 100 // 0.01 份
	case domain.LedgerAssetCash:
		return 1
	default:
		return sharesScale // 1 股/份/张
	}
}

// CreateTrade 新增交易：校验数量精度、价格、可卖数量与重复录入。
func (s *Service) CreateTrade(ctx context.Context, owner, traceID string, in TradeInput) (*TradeView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	riskType, err := parseTradeRisk(in.RiskType)
	if err != nil {
		return nil, err
	}
	date, err := normalizeBusinessDate(in.TradeDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	if !domain.LedgerTradeDirectionValid(in.Direction) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请选择买入或卖出")
	}
	if in.SharesScaled <= 0 || in.SharesScaled > MaxSharesScaled {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "数量需大于 0 且不超过上限")
	}
	if in.FeeCents < 0 || in.FeeCents > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "费用不能为负数且不超过 1 亿元")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > MaxReturnNoteLen {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(note); hit != "" {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}

	asset, err := s.resolveAsset(ctx, owner, in.AssetID, in.Symbol)
	if err != nil {
		return nil, err
	}
	if step := sharesStep(asset.Kind); in.SharesScaled%step != 0 {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "数量精度超出该资产类别的限制")
	}

	status := domain.LedgerTradeConfirmed
	price := in.PriceScaled
	switch {
	case in.UnknownPrice:
		if asset.Kind != domain.LedgerAssetFundOTC {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "只有场外基金支持按当日净值成交")
		}
		if in.FeeCents != 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "按净值成交的交易请在确认后补录费用")
		}
		status = domain.LedgerTradePendingNAV
		price = 0
	case price <= 0 || price > MaxPriceScaled:
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "价格需大于 0 且不超过上限")
	}
	amount := tradeAmountCents(in.SharesScaled, price)

	var view *TradeView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		count, err := tx.CountTrades(ctx, owner)
		if err != nil {
			return err
		}
		if count >= int64(s.opts.MaxReturnRecords) {
			return bizerr.New(bizerr.CodeInvalidArgument, "交易记录数量已达上限，请先清理历史记录")
		}
		if status == domain.LedgerTradeConfirmed && in.Direction == domain.LedgerTradeSell {
			held, err := s.heldShares(ctx, owner, asset.Symbol, date)
			if err != nil {
				return err
			}
			if held < in.SharesScaled {
				return bizerr.New(bizerr.CodeInvalidArgument,
					"卖出数量超过该日可卖份额（可卖 "+formatShares(held)+"）")
			}
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		memberName, err := s.resolveMemberName(ctx, tx, owner, dek, in.MemberID)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		sharesCipher, err := s.sealInt(dek, owner, rowUID, "shares", in.SharesScaled)
		if err != nil {
			return err
		}
		priceCipher, err := s.sealInt(dek, owner, rowUID, "price", price)
		if err != nil {
			return err
		}
		feeCipher, err := s.sealInt(dek, owner, rowUID, "fee", in.FeeCents)
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", amount)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", note)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", memberName)
		if err != nil {
			return err
		}
		row := &domain.LedgerTrade{
			OwnerRef: owner, RowUID: rowUID, AssetID: asset.ID, Symbol: asset.Symbol,
			TradeDate: date, Direction: in.Direction, Status: status, RiskType: riskType,
			SharesCipher: sharesCipher, PriceCipher: priceCipher,
			FeeCipher: feeCipher, AmountCipher: amountCipher, NoteCipher: noteCipher,
			MemberID: in.MemberID, MemberCipher: memberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.tradeRow(row).Canonical())
		if err := tx.CreateTrade(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "trade.create", "trade", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		view = &TradeView{
			ID: row.ID, AssetID: asset.ID, Symbol: asset.Symbol, Name: asset.Name,
			TradeDate: date, Direction: in.Direction, Status: status, RiskType: riskType,
			SharesScaled: in.SharesScaled, PriceScaled: price,
			FeeCents: in.FeeCents, AmountCents: amount, Note: note,
			MemberID: in.MemberID, MemberName: memberName, CreatedAt: now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// ConfirmTradeNAV 回填场外基金净值：仅 pending_nav 状态可确认。
func (s *Service) ConfirmTradeNAV(ctx context.Context, owner, traceID string, id uint64, priceScaled int64) (*TradeView, error) {
	if priceScaled <= 0 || priceScaled > MaxPriceScaled {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "净值需大于 0 且不超过上限")
	}
	var view *TradeView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetTrade(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if row.Status != domain.LedgerTradePendingNAV {
			return bizerr.New(bizerr.CodeInvalidArgument, "该交易不需要确认净值")
		}
		if !s.keys.VerifyTradeMAC(s.tradeRow(row), row.RowMAC) {
			return bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		shares, err := s.openInt(dek, row.OwnerRef, row.RowUID, "shares", row.SharesCipher)
		if err != nil {
			return err
		}
		amount := tradeAmountCents(shares, priceScaled)
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		priceCipher, err := s.sealInt(dek, owner, rowUID, "price", priceScaled)
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", amount)
		if err != nil {
			return err
		}
		// 其余字段的 AAD 绑定 RowUID：换行标识后必须整体重封。
		sharesCipher, err := s.sealInt(dek, owner, rowUID, "shares", shares)
		if err != nil {
			return err
		}
		fee, err := s.openInt(dek, row.OwnerRef, row.RowUID, "fee", row.FeeCipher)
		if err != nil {
			return err
		}
		feeCipher, err := s.sealInt(dek, owner, rowUID, "fee", fee)
		if err != nil {
			return err
		}
		note, err := s.openText(dek, row.OwnerRef, row.RowUID, "note", row.NoteCipher)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", note)
		if err != nil {
			return err
		}
		memberName, err := s.openMemberSnapshot(dek, row.OwnerRef, row.RowUID, row.MemberCipher)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", memberName)
		if err != nil {
			return err
		}
		row.RiskType = normalizedTradeRisk(row.RiskType)
		row.RowUID, row.Status, row.PriceCipher, row.AmountCipher = rowUID, domain.LedgerTradeConfirmed, priceCipher, amountCipher
		row.SharesCipher, row.FeeCipher, row.NoteCipher = sharesCipher, feeCipher, noteCipher
		row.MemberCipher = memberCipher
		row.KeyVersion, row.UpdatedAt = keyVersion, s.nowUTC()
		row.RowMAC = s.keys.RowMAC(s.tradeRow(row).Canonical())
		if err := tx.UpdateTrade(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "trade.confirm", "trade", strconv.FormatUint(id, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		dict, err := tx.GetSymbol(ctx, row.Symbol)
		if err != nil {
			return err
		}
		name := row.Symbol
		if dict != nil && dict.Name != "" {
			name = dict.Name
		}
		view = &TradeView{
			ID: row.ID, AssetID: row.AssetID, Symbol: row.Symbol, Name: name, TradeDate: row.TradeDate,
			Direction: row.Direction, Status: row.Status, RiskType: row.RiskType, SharesScaled: shares,
			PriceScaled: priceScaled, FeeCents: fee, AmountCents: amount, Note: note,
			MemberID: row.MemberID, MemberName: memberName, CreatedAt: row.CreatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// UpdateTrade 仅允许修改交易类型与备注；其余字段保持不变。
func (s *Service) UpdateTrade(ctx context.Context, owner, traceID string, id uint64, in TradeUpdateInput) (*TradeView, error) {
	if in.RiskType == nil && in.Note == nil {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请提供要修改的类型或备注")
	}
	var view *TradeView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetTrade(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if !s.keys.VerifyTradeMAC(s.tradeRow(row), row.RowMAC) {
			return bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		riskType := normalizedTradeRisk(row.RiskType)
		if in.RiskType != nil {
			riskType, err = parseTradeRisk(*in.RiskType)
			if err != nil {
				return err
			}
		}
		note, err := s.openText(dek, row.OwnerRef, row.RowUID, "note", row.NoteCipher)
		if err != nil {
			return err
		}
		if in.Note != nil {
			note = strings.TrimSpace(*in.Note)
			if len([]rune(note)) > MaxReturnNoteLen {
				return bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
			}
			if hit := containsDirectIdentifier(note); hit != "" {
				return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
			}
		}
		shares, err := s.openInt(dek, row.OwnerRef, row.RowUID, "shares", row.SharesCipher)
		if err != nil {
			return err
		}
		price, err := s.openInt(dek, row.OwnerRef, row.RowUID, "price", row.PriceCipher)
		if err != nil {
			return err
		}
		fee, err := s.openInt(dek, row.OwnerRef, row.RowUID, "fee", row.FeeCipher)
		if err != nil {
			return err
		}
		amount, err := s.openInt(dek, row.OwnerRef, row.RowUID, "amount", row.AmountCipher)
		if err != nil {
			return err
		}
		memberName, err := s.openMemberSnapshot(dek, row.OwnerRef, row.RowUID, row.MemberCipher)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		sharesCipher, err := s.sealInt(dek, owner, rowUID, "shares", shares)
		if err != nil {
			return err
		}
		priceCipher, err := s.sealInt(dek, owner, rowUID, "price", price)
		if err != nil {
			return err
		}
		feeCipher, err := s.sealInt(dek, owner, rowUID, "fee", fee)
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", amount)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", note)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", memberName)
		if err != nil {
			return err
		}
		row.RowUID, row.RiskType = rowUID, riskType
		row.SharesCipher, row.PriceCipher, row.FeeCipher = sharesCipher, priceCipher, feeCipher
		row.AmountCipher, row.NoteCipher, row.MemberCipher = amountCipher, noteCipher, memberCipher
		row.KeyVersion, row.UpdatedAt = keyVersion, s.nowUTC()
		row.RowMAC = s.keys.RowMAC(s.tradeRow(row).Canonical())
		if err := tx.UpdateTrade(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "trade.update", "trade", strconv.FormatUint(id, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		dict, err := tx.GetSymbol(ctx, row.Symbol)
		if err != nil {
			return err
		}
		name := row.Symbol
		if dict != nil && dict.Name != "" {
			name = dict.Name
		}
		view = &TradeView{
			ID: row.ID, AssetID: row.AssetID, Symbol: row.Symbol, Name: name,
			TradeDate: row.TradeDate, Direction: row.Direction, Status: row.Status, RiskType: riskType,
			SharesScaled: shares, PriceScaled: price, FeeCents: fee, AmountCents: amount,
			Note: note, MemberID: row.MemberID, MemberName: memberName, CreatedAt: row.CreatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DeleteTrade 删除交易（曲线与持仓在下次读取时自动重算）。
func (s *Service) DeleteTrade(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetTrade(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteTrade(ctx, owner, id); err != nil {
			return err
		}
		if err := s.refreshPortfolioSnapshot(ctx, tx, owner); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "trade.delete", "trade", strconv.FormatUint(id, 10), traceID)
	})
}

// resolveAsset 按 ID 或代码定位资产，并确认归属。
func (s *Service) resolveAsset(ctx context.Context, owner string, id uint64, symbol string) (*AssetView, error) {
	if id != 0 {
		row, err := s.repo.GetAsset(ctx, owner, id)
		if err != nil {
			return nil, err
		}
		if row == nil {
			return nil, notFound()
		}
		if row.Archived {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "该资产已归档，不能继续录入交易")
		}
		dict, err := s.repo.GetSymbol(ctx, row.Symbol)
		if err != nil {
			return nil, err
		}
		return &AssetView{ID: row.ID, Symbol: row.Symbol, Name: aliasOf(dict), Kind: row.Kind, Currency: row.Currency}, nil
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请选择资产")
	}
	row, err := s.repo.GetAssetBySymbol(ctx, owner, symbol)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "资产不在库中，请先添加")
	}
	if row.Archived {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "该资产已归档，不能继续录入交易")
	}
	dict, err := s.repo.GetSymbol(ctx, row.Symbol)
	if err != nil {
		return nil, err
	}
	return &AssetView{ID: row.ID, Symbol: row.Symbol, Name: aliasOf(dict), Kind: row.Kind, Currency: row.Currency}, nil
}

// heldShares 计算某资产在指定业务日收盘时的可卖份额（不含待确认交易）。
//
// 与估值引擎一致：同一业务日先应用份额合并/拆分，再处理当日买卖。
func (s *Service) heldShares(ctx context.Context, owner, symbol, date string) (int64, error) {
	trades, err := s.loadTrades(ctx, owner)
	if err != nil {
		return 0, err
	}
	adjusts, err := s.ListShareAdjustments(ctx, owner)
	if err != nil {
		return 0, err
	}
	var held int64
	ti, ai := 0, 0
	for {
		next := ""
		if ti < len(trades) && trades[ti].TradeDate <= date &&
			(next == "" || trades[ti].TradeDate < next) {
			next = trades[ti].TradeDate
		}
		if ai < len(adjusts) && adjusts[ai].AdjustDate <= date &&
			(next == "" || adjusts[ai].AdjustDate < next) {
			next = adjusts[ai].AdjustDate
		}
		if next == "" {
			break
		}
		for ai < len(adjusts) && adjusts[ai].AdjustDate == next {
			if adjusts[ai].Symbol == symbol {
				held = scaleByRatio(held, adjusts[ai].RatioTo, adjusts[ai].RatioFrom)
			}
			ai++
		}
		for ti < len(trades) && trades[ti].TradeDate == next {
			trade := trades[ti]
			ti++
			if trade.Symbol != symbol || trade.Status != domain.LedgerTradeConfirmed {
				continue
			}
			if trade.Direction == domain.LedgerTradeBuy {
				held += trade.SharesScaled
			} else {
				held -= trade.SharesScaled
			}
		}
	}
	if held < 0 {
		return 0, nil
	}
	return held, nil
}

// formatShares 把 1e4 定点的份额格式化为字符串（用于错误提示）。
func formatShares(scaled int64) string {
	return strconv.FormatFloat(float64(scaled)/float64(sharesScale), 'f', -1, 64)
}

// ── 期初现金与现金调整 ────────────────────────────────────

// GetCashAccount 返回期初现金；未设置时返回零值。
func (s *Service) GetCashAccount(ctx context.Context, owner string) (*CashAccountView, error) {
	return s.getCashAccountWithRepo(ctx, s.repo, owner)
}

func (s *Service) getCashAccountWithRepo(ctx context.Context, repo *repository.Repository, owner string) (*CashAccountView, error) {
	if err := s.ensureConsent(ctx, repo, owner); err != nil {
		return nil, err
	}
	row, err := repo.GetCashAccount(ctx, owner, domain.LedgerCurrencyCNY)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return &CashAccountView{Currency: domain.LedgerCurrencyCNY}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	return s.openCashAccount(dek, row)
}

func (s *Service) openCashAccount(dek []byte, row *domain.LedgerCashAccount) (*CashAccountView, error) {
	mac := security.CashAccountRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Currency: row.Currency,
		OpeningDate: row.OpeningDate, KeyVersion: row.KeyVersion,
		UpdatedAt: row.UpdatedAt, OpeningCipher: row.OpeningCipher,
	}
	if !s.keys.VerifyRowMAC(mac.Canonical(), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	opening, err := s.openInt(dek, row.OwnerRef, row.RowUID, "opening", row.OpeningCipher)
	if err != nil {
		return nil, err
	}
	return &CashAccountView{Currency: row.Currency, OpeningDate: row.OpeningDate, OpeningCents: opening}, nil
}

// loadCashAccounts 读取该用户全部币种的期初现金（导出用）。
func (s *Service) loadCashAccounts(ctx context.Context, owner string) ([]CashAccountView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListCashAccounts(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []CashAccountView{}, nil
	}
	dek, _, err := s.dekFor(ctx, s.repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]CashAccountView, 0, len(rows))
	for i := range rows {
		view, err := s.openCashAccount(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// SetCashAccount 设置/修正期初现金（每币种一条）。
func (s *Service) SetCashAccount(ctx context.Context, owner, traceID string, in CashAccountView) (*CashAccountView, error) {
	date, err := normalizeBusinessDate(in.OpeningDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	if in.OpeningCents < 0 || in.OpeningCents > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "期初金额需在 0 ~ 1 亿元之间")
	}
	currency := in.Currency
	if currency == "" {
		currency = domain.LedgerCurrencyCNY
	}
	if !isCurrency(currency) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "币种不合法")
	}
	var view *CashAccountView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		openingCipher, err := s.sealInt(dek, owner, rowUID, "opening", in.OpeningCents)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerCashAccount{
			OwnerRef: owner, RowUID: rowUID, Currency: currency,
			OpeningDate: date, OpeningCipher: openingCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		mac := security.CashAccountRow{
			OwnerRef: owner, RowUID: rowUID, Currency: currency, OpeningDate: date,
			KeyVersion: keyVersion, UpdatedAt: now, OpeningCipher: openingCipher,
		}
		row.RowMAC = s.keys.RowMAC(mac.Canonical())
		if err := tx.UpsertCashAccount(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "cash.opening", "cash_account", currency, traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		view = &CashAccountView{Currency: currency, OpeningDate: date, OpeningCents: in.OpeningCents}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// ListCashAdjustments 返回现金调整列表。
func (s *Service) ListCashAdjustments(ctx context.Context, owner string) ([]CashAdjustmentView, error) {
	rows, err := s.listCashAdjustmentsWithRepo(ctx, s.repo, owner)
	if err != nil {
		return nil, err
	}
	return s.enrichCashAdjustmentsCNY(ctx, s.repo, owner, rows)
}

func (s *Service) listCashAdjustmentsWithRepo(ctx context.Context, repo *repository.Repository, owner string) ([]CashAdjustmentView, error) {
	if err := s.ensureConsent(ctx, repo, owner); err != nil {
		return nil, err
	}
	rows, err := repo.ListCashAdjustments(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []CashAdjustmentView{}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]CashAdjustmentView, 0, len(rows))
	for i := range rows {
		view, err := s.openCashAdjustment(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

func (s *Service) openCashAdjustment(dek []byte, row *domain.LedgerCashAdjustment) (*CashAdjustmentView, error) {
	mac := s.cashAdjustRow(row)
	if !s.keys.VerifyCashAdjustMAC(mac, row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	amount, err := s.openInt(dek, row.OwnerRef, row.RowUID, "amount", row.AmountCipher)
	if err != nil {
		return nil, err
	}
	note, err := s.openText(dek, row.OwnerRef, row.RowUID, "note", row.NoteCipher)
	if err != nil {
		return nil, err
	}
	memberName, err := s.openMemberSnapshot(dek, row.OwnerRef, row.RowUID, row.MemberCipher)
	if err != nil {
		return nil, err
	}
	return &CashAdjustmentView{
		ID: row.ID, Symbol: row.Symbol, Kind: row.Kind, AdjustDate: row.AdjustDate,
		AmountCents: amount, Note: note, MemberID: row.MemberID, MemberName: memberName,
		CreatedAt: row.CreatedAt,
	}, nil
}

func (s *Service) cashAdjustRow(row *domain.LedgerCashAdjustment) security.CashAdjustRow {
	return security.CashAdjustRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Symbol: row.Symbol, Kind: row.Kind,
		AdjustDate: row.AdjustDate, KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt,
		AmountCipher: row.AmountCipher, NoteCipher: row.NoteCipher,
		MemberID: memberKey(row.MemberID), MemberCipher: row.MemberCipher,
	}
}

// CreateCashAdjustment 记录分红/票息/费用/税费。
func (s *Service) CreateCashAdjustment(ctx context.Context, owner, traceID string, in CashAdjustmentInput) (*CashAdjustmentView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	date, err := normalizeBusinessDate(in.AdjustDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	if !domain.LedgerCashAdjustKindValid(in.Kind) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "调整类型不合法")
	}
	if in.AmountCents <= 0 || in.AmountCents > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > MaxReturnNoteLen {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(note); hit != "" {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	symbol := strings.ToUpper(strings.TrimSpace(in.Symbol))
	if symbol != "" {
		asset, err := s.repo.GetAssetBySymbol(ctx, owner, symbol)
		if err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "资产不在库中，请先添加")
		}
	}

	var view *CashAdjustmentView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		memberName, err := s.resolveMemberName(ctx, tx, owner, dek, in.MemberID)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", in.AmountCents)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", note)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", memberName)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerCashAdjustment{
			OwnerRef: owner, RowUID: rowUID, Symbol: symbol, Kind: in.Kind,
			AdjustDate: date, AmountCipher: amountCipher, NoteCipher: noteCipher,
			MemberID: in.MemberID, MemberCipher: memberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.cashAdjustRow(row).Canonical())
		if err := tx.CreateCashAdjustment(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "cash.adjust", "cash_adjustment", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		view = &CashAdjustmentView{
			ID: row.ID, Symbol: symbol, Kind: in.Kind, AdjustDate: date,
			AmountCents: in.AmountCents, Note: note,
			MemberID: in.MemberID, MemberName: memberName, CreatedAt: now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// CreateDividendReinvestment 一次录入红利再投资：
// 按确认日净值把分红所得份额折算为金额，在同一事务内写入现金分红与买入交易。
func (s *Service) CreateDividendReinvestment(ctx context.Context, owner, traceID string, in DividendReinvestmentInput) (*DividendReinvestmentView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	date, err := normalizeBusinessDate(in.AdjustDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	if in.SharesScaled <= 0 || in.SharesScaled > MaxSharesScaled {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "数量需大于 0 且不超过上限")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > MaxReturnNoteLen {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(note); hit != "" {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	symbol := strings.ToUpper(strings.TrimSpace(in.Symbol))
	asset, err := s.resolveAsset(ctx, owner, 0, symbol)
	if err != nil {
		return nil, err
	}
	if asset.Kind == domain.LedgerAssetCash {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金类资产不支持红利再投资")
	}
	if step := sharesStep(asset.Kind); in.SharesScaled%step != 0 {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "数量精度超出该资产类别的限制")
	}
	price := in.PriceScaled
	priceDate := date
	if price <= 0 {
		resolved, resolvedDate, err := s.resolveInvestNAV(ctx, symbol, date)
		if err != nil {
			return nil, err
		}
		price, priceDate = resolved, resolvedDate
	}
	if price <= 0 || price > MaxPriceScaled {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "净值需大于 0 且不超过上限")
	}
	amount := tradeAmountCents(in.SharesScaled, price)
	if amount <= 0 || amount > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
	}

	var view *DividendReinvestmentView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		count, err := tx.CountTrades(ctx, owner)
		if err != nil {
			return err
		}
		if count >= int64(s.opts.MaxReturnRecords) {
			return bizerr.New(bizerr.CodeInvalidArgument, "交易记录数量已达上限，请先清理历史记录")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		memberName, err := s.resolveMemberName(ctx, tx, owner, dek, in.MemberID)
		if err != nil {
			return err
		}
		now := s.nowUTC()

		adjUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		adjAmountCipher, err := s.sealInt(dek, owner, adjUID, "amount", amount)
		if err != nil {
			return err
		}
		adjNoteCipher, err := s.sealText(dek, owner, adjUID, "note", note)
		if err != nil {
			return err
		}
		adjMemberCipher, err := s.sealText(dek, owner, adjUID, "member_name", memberName)
		if err != nil {
			return err
		}
		adj := &domain.LedgerCashAdjustment{
			OwnerRef: owner, RowUID: adjUID, Symbol: symbol, Kind: domain.LedgerCashDividend,
			AdjustDate: date, AmountCipher: adjAmountCipher, NoteCipher: adjNoteCipher,
			MemberID: in.MemberID, MemberCipher: adjMemberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		adj.RowMAC = s.keys.RowMAC(s.cashAdjustRow(adj).Canonical())
		if err := tx.CreateCashAdjustment(ctx, adj); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "cash.adjust", "cash_adjustment", strconv.FormatUint(adj.ID, 10), traceID); err != nil {
			return err
		}

		tradeUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		sharesCipher, err := s.sealInt(dek, owner, tradeUID, "shares", in.SharesScaled)
		if err != nil {
			return err
		}
		priceCipher, err := s.sealInt(dek, owner, tradeUID, "price", price)
		if err != nil {
			return err
		}
		feeCipher, err := s.sealInt(dek, owner, tradeUID, "fee", 0)
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, tradeUID, "amount", amount)
		if err != nil {
			return err
		}
		tradeNoteCipher, err := s.sealText(dek, owner, tradeUID, "note", note)
		if err != nil {
			return err
		}
		tradeMemberCipher, err := s.sealText(dek, owner, tradeUID, "member_name", memberName)
		if err != nil {
			return err
		}
		trade := &domain.LedgerTrade{
			OwnerRef: owner, RowUID: tradeUID, AssetID: asset.ID, Symbol: symbol,
			TradeDate: date, Direction: domain.LedgerTradeBuy, Status: domain.LedgerTradeConfirmed,
			RiskType:     domain.LedgerTradeRiskDefault,
			SharesCipher: sharesCipher, PriceCipher: priceCipher,
			FeeCipher: feeCipher, AmountCipher: amountCipher, NoteCipher: tradeNoteCipher,
			MemberID: in.MemberID, MemberCipher: tradeMemberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		trade.RowMAC = s.keys.RowMAC(s.tradeRow(trade).Canonical())
		if err := tx.CreateTrade(ctx, trade); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "trade.create", "trade", strconv.FormatUint(trade.ID, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}

		view = &DividendReinvestmentView{
			Adjustment: CashAdjustmentView{
				ID: adj.ID, Symbol: symbol, Kind: domain.LedgerCashDividend, AdjustDate: date,
				AmountCents: amount, Note: note, MemberID: in.MemberID, MemberName: memberName,
				CreatedAt: adj.CreatedAt,
			},
			Trade: TradeView{
				ID: trade.ID, AssetID: asset.ID, Symbol: symbol, Name: asset.Name,
				TradeDate: date, Direction: domain.LedgerTradeBuy, Status: domain.LedgerTradeConfirmed,
				RiskType:     domain.LedgerTradeRiskDefault,
				SharesScaled: in.SharesScaled, PriceScaled: price, FeeCents: 0, AmountCents: amount,
				Note: note, MemberID: in.MemberID, MemberName: memberName, CreatedAt: trade.CreatedAt,
			},
			PriceScaled: price, PriceDate: priceDate, AmountCents: amount,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// resolveInvestNAV 取确认日（或之前最近可得交易日）的单位净值：
// 优先本地行情缓存，缺失时经 EnsureQuotes 懒加载补齐；上游失败仍回落本地缓存。
func (s *Service) resolveInvestNAV(ctx context.Context, symbol, date string) (int64, string, error) {
	at, err := time.ParseInLocation(ledgerDateLayout, date, ledgerZone)
	if err != nil {
		return 0, "", bizerr.New(bizerr.CodeInvalidArgument, "日期格式应为 YYYY-MM-DD")
	}
	from := at.AddDate(0, 0, -30).Format(ledgerDateLayout)
	_ = s.EnsureQuotes(ctx, []string{symbol}, from, date)
	rows, err := s.repo.ListQuotes(ctx, []string{symbol}, from, date)
	if err != nil {
		return 0, "", err
	}
	if len(rows) == 0 {
		return 0, "", bizerr.New(bizerr.CodeInvalidArgument, "未取到该基金在确认日及之前的净值，请手动填写净值")
	}
	last := rows[len(rows)-1]
	if last.PriceScaled <= 0 || last.PriceScaled > MaxPriceScaled {
		return 0, "", bizerr.New(bizerr.CodeInvalidArgument, "未取到该基金在确认日及之前的有效净值，请手动填写净值")
	}
	return last.PriceScaled, last.TradeDate, nil
}

// DeleteCashAdjustment 删除一条现金调整。
func (s *Service) DeleteCashAdjustment(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		rows, err := tx.ListCashAdjustments(ctx, owner)
		if err != nil {
			return err
		}
		found := false
		for _, row := range rows {
			if row.ID == id {
				found = true
				break
			}
		}
		if !found {
			return notFound()
		}
		if err := tx.DeleteCashAdjustment(ctx, owner, id); err != nil {
			return err
		}
		if err := s.refreshPortfolioSnapshot(ctx, tx, owner); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "cash.adjust.delete", "cash_adjustment", strconv.FormatUint(id, 10), traceID)
	})
}

// validateShareAdjustRatio 校验份额调整类型与比例方向。
func validateShareAdjustRatio(kind string, from, to int64) error {
	if !domain.LedgerShareAdjustKindValid(kind) {
		return bizerr.New(bizerr.CodeInvalidArgument, "份额调整类型不合法")
	}
	if from <= 0 || to <= 0 || from > MaxShareAdjustRatio || to > MaxShareAdjustRatio {
		return bizerr.New(bizerr.CodeInvalidArgument, "折算比例需在 1 ~ 10000 之间")
	}
	switch kind {
	case domain.LedgerShareAdjustMerge:
		if to >= from {
			return bizerr.New(bizerr.CodeInvalidArgument, "份额合并时新份额比例需小于旧份额比例")
		}
	case domain.LedgerShareAdjustSplit:
		if to <= from {
			return bizerr.New(bizerr.CodeInvalidArgument, "份额拆分时新份额比例需大于旧份额比例")
		}
	}
	return nil
}

// normalizeShareAdjustNote 校验并归一化份额调整备注。
func normalizeShareAdjustNote(raw string) (string, error) {
	note := strings.TrimSpace(raw)
	if len([]rune(note)) > MaxReturnNoteLen {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(note); hit != "" {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	return note, nil
}

// ListShareAdjustments 返回份额调整列表（按业务日升序）。
func (s *Service) ListShareAdjustments(ctx context.Context, owner string) ([]ShareAdjustmentView, error) {
	return s.listShareAdjustmentsWithRepo(ctx, s.repo, owner)
}

func (s *Service) listShareAdjustmentsWithRepo(ctx context.Context, repo *repository.Repository, owner string) ([]ShareAdjustmentView, error) {
	if err := s.ensureConsent(ctx, repo, owner); err != nil {
		return nil, err
	}
	rows, err := repo.ListShareAdjustments(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []ShareAdjustmentView{}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]ShareAdjustmentView, 0, len(rows))
	for i := range rows {
		view, err := s.openShareAdjustment(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

func (s *Service) openShareAdjustment(dek []byte, row *domain.LedgerShareAdjustment) (*ShareAdjustmentView, error) {
	if !s.keys.VerifyRowMAC(s.shareAdjustRow(row).Canonical(), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	from, err := s.openInt(dek, row.OwnerRef, row.RowUID, "ratio_from", row.RatioFromCipher)
	if err != nil {
		return nil, err
	}
	to, err := s.openInt(dek, row.OwnerRef, row.RowUID, "ratio_to", row.RatioToCipher)
	if err != nil {
		return nil, err
	}
	note, err := s.openText(dek, row.OwnerRef, row.RowUID, "note", row.NoteCipher)
	if err != nil {
		return nil, err
	}
	return &ShareAdjustmentView{
		ID: row.ID, Symbol: row.Symbol, Kind: row.Kind, AdjustDate: row.AdjustDate,
		RatioFrom: from, RatioTo: to, Note: note, CreatedAt: row.CreatedAt,
	}, nil
}

func (s *Service) shareAdjustRow(row *domain.LedgerShareAdjustment) security.ShareAdjustRow {
	return security.ShareAdjustRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Symbol: row.Symbol, Kind: row.Kind,
		AdjustDate: row.AdjustDate, KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt,
		RatioFromCipher: row.RatioFromCipher, RatioToCipher: row.RatioToCipher,
		NoteCipher: row.NoteCipher,
	}
}

// CreateShareAdjustment 记录基金份额合并/拆分。
//
// 生效日按比例调整持有份额（含各成员归属份额），总成本、现金与净投入不变；
// 同日（除权日）的后续交易按调整后的份额与价格处理。
func (s *Service) CreateShareAdjustment(ctx context.Context, owner, traceID string, in ShareAdjustmentInput) (*ShareAdjustmentView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	date, err := normalizeBusinessDate(in.AdjustDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	kind := strings.TrimSpace(in.Kind)
	if err := validateShareAdjustRatio(kind, in.RatioFrom, in.RatioTo); err != nil {
		return nil, err
	}
	note, err := normalizeShareAdjustNote(in.Note)
	if err != nil {
		return nil, err
	}
	symbol := strings.ToUpper(strings.TrimSpace(in.Symbol))
	if symbol == "" {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请选择资产")
	}
	asset, err := s.repo.GetAssetBySymbol(ctx, owner, symbol)
	if err != nil {
		return nil, err
	}
	if asset == nil {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "资产不在库中，请先添加")
	}
	if asset.Kind == domain.LedgerAssetCash {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金类资产不支持份额调整")
	}

	var view *ShareAdjustmentView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		fromCipher, err := s.sealInt(dek, owner, rowUID, "ratio_from", in.RatioFrom)
		if err != nil {
			return err
		}
		toCipher, err := s.sealInt(dek, owner, rowUID, "ratio_to", in.RatioTo)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", note)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerShareAdjustment{
			OwnerRef: owner, RowUID: rowUID, Symbol: symbol, Kind: kind,
			AdjustDate: date, RatioFromCipher: fromCipher, RatioToCipher: toCipher,
			NoteCipher: noteCipher, KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.shareAdjustRow(row).Canonical())
		if err := tx.CreateShareAdjustment(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "share.adjust", "share_adjustment", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		view = &ShareAdjustmentView{
			ID: row.ID, Symbol: symbol, Kind: kind, AdjustDate: date,
			RatioFrom: in.RatioFrom, RatioTo: in.RatioTo, Note: note, CreatedAt: now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DeleteShareAdjustment 删除一条份额调整。
func (s *Service) DeleteShareAdjustment(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		rows, err := tx.ListShareAdjustments(ctx, owner)
		if err != nil {
			return err
		}
		found := false
		for _, row := range rows {
			if row.ID == id {
				found = true
				break
			}
		}
		if !found {
			return notFound()
		}
		if err := tx.DeleteShareAdjustment(ctx, owner, id); err != nil {
			return err
		}
		if err := s.refreshPortfolioSnapshot(ctx, tx, owner); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "share.adjust.delete", "share_adjustment", strconv.FormatUint(id, 10), traceID)
	})
}
