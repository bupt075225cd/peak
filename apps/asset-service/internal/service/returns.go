package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"peak/apps/asset-service/internal/marketdata"
	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

const (
	// ReturnsScopeInvestment 收益页固定口径：只统计投资理财组合。
	ReturnsScopeInvestment = "investment"
	// MaxReturnNoteLen 资金流水备注长度上限。
	MaxReturnNoteLen = 200
	// ledgerDateLayout 业务日格式（账本统一按东八区判定「今天」）。
	ledgerDateLayout = "2006-01-02"
)

// ledgerZone 固定东八区：容器镜像通常不带 tzdata，用 FixedZone 避免时区加载失败。
var ledgerZone = time.FixedZone("CST", 8*3600)

// 收益页最小业务日，用于挡住明显的误输入（如把 2026 输成 0262）。
const ledgerMinDate = "2000-01-01"

// ValuationInput 手工校准某日组合市值（行情缺失/特殊资产兜底）。
type ValuationInput struct {
	ValueDate  string `json:"value_date"`
	ValueCents int64  `json:"value_cents"`
	Reason     string `json:"reason"`
}

// CashFlowInput 新增一笔资金投入或转出。
type CashFlowInput struct {
	FlowDate    string `json:"flow_date"`
	Direction   string `json:"direction"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
	// MemberID 归属成员（nil = 本人）。
	MemberID *uint64 `json:"member_id"`
}

// ValuationView 解密后的组合市值校准视图。
type ValuationView struct {
	ID         uint64    `json:"id"`
	ValueDate  string    `json:"value_date"`
	ValueCents int64     `json:"value_cents"`
	Reason     string    `json:"reason"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// CashFlowView 解密后的资金流水视图。
type CashFlowView struct {
	ID          uint64    `json:"id"`
	FlowDate    string    `json:"flow_date"`
	Direction   string    `json:"direction"`
	AmountCents int64     `json:"amount_cents"`
	Note        string    `json:"note"`
	MemberID    *uint64   `json:"member_id"`
	MemberName  string    `json:"member_name"`
	CreatedAt   time.Time `json:"created_at"`
}

// ReturnsPoint 累计收益曲线上的一个点。
type ReturnsPoint struct {
	Date                  string `json:"date"`
	ValueCents            int64  `json:"value_cents"`
	CumulativeReturnCents int64  `json:"cumulative_return_cents"`
	// priceBasisSwitch 标记当日由成交价回退切换为真实行情价，仅用于跳过
	// TWR 的估值基准跳变日，不参与接口序列化。
	priceBasisSwitch bool
}

// MissingRange 连续缺失行情的交易日区间。
type MissingRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Count int    `json:"count"`
}

// ReturnsFlowMark 曲线上的资金进出标记（只带方向与当日累计收益，不带金额）。
type ReturnsFlowMark struct {
	Date                  string `json:"date"`
	Direction             string `json:"direction"`
	CumulativeReturnCents int64  `json:"cumulative_return_cents"`
}

// ReturnsView 收益页聚合结果。
type ReturnsView struct {
	Scope                 string   `json:"scope"`
	AssetCents            int64    `json:"asset_cents"`
	CashCents             int64    `json:"cash_cents"`
	CumulativeReturnCents int64    `json:"cumulative_return_cents"`
	MWR                   *float64 `json:"mwr"`
	Annualized            *float64 `json:"annualized"`
	TWR                   *float64 `json:"twr"`
	FirstDate             string   `json:"first_date"`
	LastDate              string   `json:"last_date"`
	Days                  int      `json:"days"`
	RecordCount           int      `json:"record_count"`
	FlowCount             int      `json:"flow_count"`
	PendingTrades         int      `json:"pending_trades"`
	HasForeign            bool     `json:"has_foreign"`
	// FxRateDate 本次历史折算使用的最新汇率日期（含外币资产时返回）。
	FxRateDate string            `json:"fx_rate_date,omitempty"`
	Series     []ReturnsPoint    `json:"series"`
	Flows      []ReturnsFlowMark `json:"flows"`
	Positions  []ReturnsPosition `json:"positions"`
	// AssetSeries 每个有交易资产的累计收益曲线，供前端切换单资产展示。
	AssetSeries      []AssetReturnsSeries `json:"asset_series"`
	LastQuoteDate    string               `json:"last_quote_date"`
	MissingDates     []string             `json:"missing_dates"`
	MissingRanges    []MissingRange       `json:"missing_ranges"`
	MissingDateCount int                  `json:"missing_date_count"`
	OverrideDates    []string             `json:"override_dates"`
	QuoteProvider    string               `json:"quote_provider"`
}

// ── 校验 ──────────────────────────────────────────────────

// businessToday 返回业务时区下的今天（YYYY-MM-DD）。
func (s *Service) businessToday() string {
	return s.now().In(ledgerZone).Format(ledgerDateLayout)
}

// normalizeBusinessDate 归一化并校验业务日：空值取今天，不允许未来与过早日期。
func normalizeBusinessDate(raw, today string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return today, nil
	}
	at, err := time.ParseInLocation(ledgerDateLayout, raw, ledgerZone)
	if err != nil || at.Format(ledgerDateLayout) != raw {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "日期格式应为 YYYY-MM-DD")
	}
	if raw > today {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "日期不能晚于今天")
	}
	if raw < ledgerMinDate {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "日期不能早于 2000-01-01")
	}
	return raw, nil
}

// ── 组合市值（手工校准）───────────────────────────────────

// UpsertValuation 记录/覆盖某日组合市值校准值：同日重复提交覆盖。
func (s *Service) UpsertValuation(ctx context.Context, owner, traceID string, in ValuationInput) (*ValuationView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	date, err := normalizeBusinessDate(in.ValueDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	if in.ValueCents <= 0 || in.ValueCents > MaxAmountCents {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "组合市值需大于 0 且不超过 1 亿元")
	}
	reason := in.Reason
	if reason == "" {
		reason = domain.LedgerAdjustOtherReason
	}
	if !domain.LedgerAdjustReasonValid(reason) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "校准原因不合法")
	}

	var view *ValuationView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		existing, err := tx.GetValuationByDate(ctx, owner, date)
		if err != nil {
			return err
		}
		if existing == nil {
			count, err := tx.CountValuations(ctx, owner)
			if err != nil {
				return err
			}
			if count >= int64(s.opts.MaxReturnRecords) {
				return bizerr.New(bizerr.CodeInvalidArgument, "校准记录数量已达上限，请先清理历史记录")
			}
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
		sealed, err := s.keys.Seal(dek, []byte(strconv.FormatInt(in.ValueCents, 10)),
			security.BuildAAD(owner, rowUID, "value"))
		if err != nil {
			return err
		}
		row := &domain.LedgerValuation{
			OwnerRef: owner, RowUID: rowUID, ValueDate: date, Reason: reason,
			ValueCipher: sealed, KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.valuationRow(row).Canonical())
		if err := tx.UpsertValuation(ctx, row); err != nil {
			return err
		}
		saved, err := tx.GetValuationByDate(ctx, owner, date)
		if err != nil {
			return err
		}
		if saved == nil {
			return bizerr.New(bizerr.CodeInternal, "校准记录保存失败")
		}
		if err := tx.AppendAudit(ctx, owner, "valuation.upsert", "valuation", date, traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		view = &ValuationView{
			ID: saved.ID, ValueDate: saved.ValueDate, ValueCents: in.ValueCents,
			Reason: reason, UpdatedAt: saved.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// ListValuations 返回按业务日升序的校准记录。
func (s *Service) ListValuations(ctx context.Context, owner string) ([]ValuationView, error) {
	return s.listValuationsWithRepo(ctx, s.repo, owner)
}

func (s *Service) listValuationsWithRepo(ctx context.Context, repo *repository.Repository, owner string) ([]ValuationView, error) {
	if err := s.ensureConsent(ctx, repo, owner); err != nil {
		return nil, err
	}
	rows, err := repo.ListValuations(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []ValuationView{}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]ValuationView, 0, len(rows))
	for i := range rows {
		view, err := s.openValuation(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// DeleteValuation 删除一条市值校准记录。
func (s *Service) DeleteValuation(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetValuation(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteValuation(ctx, owner, id); err != nil {
			return err
		}
		if err := s.refreshPortfolioSnapshot(ctx, tx, owner); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "valuation.delete", "valuation", row.ValueDate, traceID)
	})
}

func (s *Service) openValuation(dek []byte, row *domain.LedgerValuation) (*ValuationView, error) {
	if !s.keys.VerifyValuationMAC(s.valuationRow(row), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	plain, err := s.keys.Open(dek, row.ValueCipher, security.BuildAAD(row.OwnerRef, row.RowUID, "value"))
	if err != nil {
		return nil, bizerr.New(bizerr.CodeInternal, "数据解密失败")
	}
	amount, err := strconv.ParseInt(string(plain), 10, 64)
	if err != nil {
		return nil, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
	}
	return &ValuationView{
		ID: row.ID, ValueDate: row.ValueDate, ValueCents: amount,
		Reason: row.Reason, UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *Service) valuationRow(row *domain.LedgerValuation) security.ValuationRow {
	return security.ValuationRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, ValueDate: row.ValueDate,
		KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt, ValueCipher: row.ValueCipher,
	}
}

// ── 资金流水 ──────────────────────────────────────────────

// CreateCashFlow 记录一笔资金投入或转出。
func (s *Service) CreateCashFlow(ctx context.Context, owner, traceID string, in CashFlowInput) (*CashFlowView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	date, err := normalizeBusinessDate(in.FlowDate, s.businessToday())
	if err != nil {
		return nil, err
	}
	if !domain.LedgerIsFlowDirection(in.Direction) {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "请选择资金投入或资金转出")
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

	var view *CashFlowView
	err = s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		count, err := tx.CountCashFlows(ctx, owner)
		if err != nil {
			return err
		}
		if count >= int64(s.opts.MaxReturnRecords) {
			return bizerr.New(bizerr.CodeInvalidArgument, "资金流水数量已达上限，请先清理历史记录")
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
		row := &domain.LedgerCashFlow{
			OwnerRef: owner, RowUID: rowUID, FlowDate: date, Direction: in.Direction,
			AmountCipher: amountCipher, NoteCipher: noteCipher,
			MemberID: in.MemberID, MemberCipher: memberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.cashFlowRow(row).Canonical())
		if err := tx.CreateCashFlow(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "cashflow.create", "cashflow", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
			return err
		}
		view = &CashFlowView{
			ID: row.ID, FlowDate: row.FlowDate, Direction: row.Direction,
			AmountCents: in.AmountCents, Note: note,
			MemberID: in.MemberID, MemberName: memberName, CreatedAt: row.CreatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// ListCashFlows 返回按业务日升序的资金流水。
func (s *Service) ListCashFlows(ctx context.Context, owner string) ([]CashFlowView, error) {
	return s.listCashFlowsWithRepo(ctx, s.repo, owner)
}

func (s *Service) listCashFlowsWithRepo(ctx context.Context, repo *repository.Repository, owner string) ([]CashFlowView, error) {
	if err := s.ensureConsent(ctx, repo, owner); err != nil {
		return nil, err
	}
	rows, err := repo.ListCashFlows(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []CashFlowView{}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]CashFlowView, 0, len(rows))
	for i := range rows {
		view, err := s.openCashFlow(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// DeleteCashFlow 删除一条资金流水。
func (s *Service) DeleteCashFlow(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetCashFlow(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteCashFlow(ctx, owner, id); err != nil {
			return err
		}
		if err := s.refreshPortfolioSnapshot(ctx, tx, owner); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "cashflow.delete", "cashflow", strconv.FormatUint(id, 10), traceID)
	})
}

func (s *Service) openCashFlow(dek []byte, row *domain.LedgerCashFlow) (*CashFlowView, error) {
	if !s.keys.VerifyCashFlowMAC(s.cashFlowRow(row), row.RowMAC) {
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
	return &CashFlowView{
		ID: row.ID, FlowDate: row.FlowDate, Direction: row.Direction,
		AmountCents: amount, Note: note, MemberID: row.MemberID, MemberName: memberName,
		CreatedAt: row.CreatedAt,
	}, nil
}

func (s *Service) cashFlowRow(row *domain.LedgerCashFlow) security.CashFlowRow {
	return security.CashFlowRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, FlowDate: row.FlowDate,
		Direction: row.Direction, KeyVersion: row.KeyVersion, UpdatedAt: row.UpdatedAt,
		AmountCipher: row.AmountCipher, NoteCipher: row.NoteCipher,
		MemberID: memberKey(row.MemberID), MemberCipher: row.MemberCipher,
	}
}

// ── 收益聚合（自动口径）───────────────────────────────────

// Returns 返回全部区间收益。
func (s *Service) Returns(ctx context.Context, owner string) (*ReturnsView, error) {
	return s.ReturnsRange(ctx, owner, "", "")
}

// ReturnsRange 按 [from, to] 计算收益；空值表示从首笔记录到今天。
func (s *Service) ReturnsRange(ctx context.Context, owner, from, to string) (*ReturnsView, error) {
	return s.ReturnsRangeForMember(ctx, owner, from, to, nil)
}

// ReturnsRangeForMember 在 ReturnsRange 基础上按成员过滤。
//
// memberID 为 nil 表示组合全部记录；指向 0 表示未归属成员，其余为成员 ID。
// 成员口径下期初现金与组合级手工校准不属于任何成员，因此不参与计算。
func (s *Service) ReturnsRangeForMember(ctx context.Context, owner, from, to string, memberID *uint64) (*ReturnsView, error) {
	return s.returnsRangeForMemberWithRepo(ctx, s.repo, owner, from, to, memberID, true)
}

// returnsRangeForMemberWithRepo 使用指定仓储计算收益；fetchQuotes=false 时
// 不等待/触发行情回补（资产组成汇总与快照在事务内复用，避免阻塞写请求）。
func (s *Service) returnsRangeForMemberWithRepo(ctx context.Context, repo *repository.Repository, owner, from, to string, memberID *uint64, fetchQuotes bool) (*ReturnsView, error) {
	if err := s.ensureConsent(ctx, repo, owner); err != nil {
		return nil, err
	}
	assets, err := s.listAssetsWithRepo(ctx, repo, owner, true)
	if err != nil {
		return nil, err
	}
	trades, err := s.loadTradesWithRepo(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	flows, err := s.listCashFlowsWithRepo(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	adjusts, err := s.listCashAdjustmentsWithRepo(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	shareAdjusts, err := s.listShareAdjustmentsWithRepo(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	opening, err := s.getCashAccountWithRepo(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	overrides, err := s.listValuationsWithRepo(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	if memberID != nil {
		trades = filterTradesByMember(trades, memberID)
		flows = filterFlowsByMember(flows, memberID)
		adjusts = filterAdjustsByMember(adjusts, memberID)
		opening = &CashAccountView{}
		overrides = nil
	}

	view := &ReturnsView{
		Scope: ReturnsScopeInvestment, Series: []ReturnsPoint{}, Flows: []ReturnsFlowMark{},
		Positions: []ReturnsPosition{}, AssetSeries: []AssetReturnsSeries{},
		MissingDates: []string{}, MissingRanges: []MissingRange{}, OverrideDates: []string{},
		QuoteProvider: s.QuoteProviderName(),
	}
	for _, asset := range assets {
		if asset.Currency != "" && asset.Currency != domain.LedgerCurrencyCNY {
			view.HasForeign = true
		}
	}
	for _, trade := range trades {
		if trade.Status == domain.LedgerTradePendingNAV {
			view.PendingTrades++
		}
	}
	view.FlowCount = len(flows)

	first := earliestDate(trades, flows, adjusts, shareAdjusts, *opening, overrides)
	if first == "" {
		return view, nil
	}
	today := s.businessToday()
	if first > today {
		first = today
	}
	displayFrom, displayTo := first, today
	if from != "" {
		if parsed, err := normalizeBusinessDate(from, today); err == nil {
			displayFrom = parsed
		}
	}
	if to != "" {
		if parsed, err := normalizeBusinessDate(to, today); err == nil {
			displayTo = parsed
		}
	}
	if displayFrom > displayTo {
		return view, nil
	}

	// 计算区间从最早事件开始（保证现金与持仓状态正确）。
	// 行情按完整区间分批回补；抓取失败的日期回退到最近成交价，并在缺失提示中体现。
	computeFrom := first

	overrideMap := make(map[string]ValuationView, len(overrides))
	for _, item := range overrides {
		if item.ValueDate >= computeFrom && item.ValueDate <= displayTo {
			overrideMap[item.ValueDate] = item
		}
	}

	symbols := tradeSymbols(trades, shareAdjusts)
	// 行情失败或回补较慢不阻塞：先短暂等待，超时后剩余历史回补转后台，
	// 本次用已有缓存渲染；MissingDates / MissingRanges 会提示缺口。
	if fetchQuotes {
		_ = s.EnsureQuotesForRequest(ctx, symbols, computeFrom, displayTo)
	}
	quoteRows, err := repo.ListQuotes(ctx, symbols, computeFrom, displayTo)
	if err != nil {
		return nil, err
	}
	quotes := make(map[string][]quotePoint, len(symbols))
	for _, row := range quoteRows {
		quotes[row.Symbol] = append(quotes[row.Symbol], quotePoint{date: row.TradeDate, price: row.PriceScaled})
		if row.TradeDate > view.LastQuoteDate {
			view.LastQuoteDate = row.TradeDate
		}
	}
	for symbol := range quotes {
		points := quotes[symbol]
		sort.Slice(points, func(i, j int) bool { return points[i].date < points[j].date })
		quotes[symbol] = points
	}
	// 外币资产：交易金额/费用/价格、分红调整与行情均按发生日汇率折算为人民币后再进入引擎。
	// 这样收益曲线、持仓市值与成本统一为人民币口径，不再依赖前端拼接币种。
	currencies := make([]string, 0, len(assets))
	currencyBySymbol := make(map[string]string, len(assets))
	for _, asset := range assets {
		currencies = append(currencies, asset.Currency)
		currencyBySymbol[asset.Symbol] = normalizeCurrency(asset.Currency)
	}
	fxHist, err := s.loadFxHistory(ctx, repo, computeFrom, displayTo, currencies)
	if err != nil {
		return nil, err
	}
	if len(uniqueFxQuotes(currencies)) > 0 {
		for i := range trades {
			trade := &trades[i]
			currency := currencyBySymbol[trade.Symbol]
			if currency == "" {
				currency = domain.LedgerCurrencyCNY
			}
			if currency == domain.LedgerCurrencyCNY {
				continue
			}
			amount, err := fxHist.convertCents(trade.AmountCents, currency, trade.TradeDate)
			if err != nil {
				return nil, err
			}
			fee, err := fxHist.convertCents(trade.FeeCents, currency, trade.TradeDate)
			if err != nil {
				return nil, err
			}
			price, err := fxHist.convertCents(trade.PriceScaled, currency, trade.TradeDate)
			if err != nil {
				return nil, err
			}
			trade.AmountCents, trade.FeeCents, trade.PriceScaled = amount, fee, price
		}
		for i := range adjusts {
			adjust := &adjusts[i]
			currency := currencyBySymbol[adjust.Symbol]
			if currency == "" {
				currency = domain.LedgerCurrencyCNY
			}
			if currency == domain.LedgerCurrencyCNY {
				continue
			}
			amount, err := fxHist.convertCents(adjust.AmountCents, currency, adjust.AdjustDate)
			if err != nil {
				return nil, err
			}
			adjust.AmountCents = amount
		}
		if opening.Currency != "" && normalizeCurrency(opening.Currency) != domain.LedgerCurrencyCNY {
			date := opening.OpeningDate
			if date == "" {
				date = displayFrom
			}
			amount, err := fxHist.convertCents(opening.OpeningCents, opening.Currency, date)
			if err != nil {
				return nil, err
			}
			opening.OpeningCents = amount
		}
		for symbol, points := range quotes {
			currency := currencyBySymbol[symbol]
			if currency == "" || currency == domain.LedgerCurrencyCNY {
				continue
			}
			for i := range points {
				date := points[i].date
				if date > displayTo {
					// 区间外的行情不参与当前展示，但仍按截至日的汇率折算，避免后续截断时口径不一致。
					date = displayTo
				}
				if date < computeFrom {
					date = computeFrom
				}
				price, err := fxHist.convertCents(points[i].price, currency, date)
				if err != nil {
					return nil, err
				}
				points[i].price = price
			}
			quotes[symbol] = points
		}
	}
	if view.HasForeign {
		rateDate := ""
		for _, asset := range assets {
			currency := normalizeCurrency(asset.Currency)
			if currency == domain.LedgerCurrencyCNY {
				continue
			}
			date := fxHist.dateAt(currency, displayTo)
			if date == "" {
				continue
			}
			if rateDate == "" || date < rateDate {
				rateDate = date
			}
		}
		view.FxRateDate = rateDate
	}

	dates := collectSeriesDates(computeFrom, displayTo, quoteRows, trades, flows, adjusts, shareAdjusts, *opening, overrides)
	data := portfolioData{
		assets: assets, trades: trades, flows: flows, adjusts: adjusts,
		shareAdjusts: shareAdjusts, opening: *opening, overrides: overrideMap,
	}
	res := computePortfolio(data, quotes, dates)
	if len(res.points) == 0 {
		return view, nil
	}

	points := trimPoints(res.points, displayFrom)
	if len(points) == 0 {
		return view, nil
	}
	view.Series = downsample(points, maxSeriesPoints)
	view.AssetSeries = trimAssetSeries(res.assetSeries, displayFrom, maxAssetSeriesPoints)
	view.FirstDate = view.Series[0].Date
	view.LastDate = view.Series[len(view.Series)-1].Date
	view.Days = daysBetween(view.FirstDate, view.LastDate) + 1
	view.AssetCents = view.Series[len(view.Series)-1].ValueCents
	view.CumulativeReturnCents = view.Series[len(view.Series)-1].CumulativeReturnCents
	view.CashCents = res.cashCents
	view.Positions = res.positions
	view.TWR = res.twr
	view.RecordCount = confirmedTradeCount(trades)
	view.MissingDates, view.MissingRanges, view.MissingDateCount = missingDateSummary(displayFrom, s.quoteCutoffDate(displayTo), quoteRows)
	for date := range overrideMap {
		if date >= displayFrom {
			view.OverrideDates = append(view.OverrideDates, date)
		}
	}
	sort.Strings(view.OverrideDates)

	// 资金进出标记：落在最近一条不晚于流水日的曲线上。
	for _, flow := range flows {
		if flow.FlowDate < view.FirstDate || flow.FlowDate > view.LastDate {
			continue
		}
		idx := sort.Search(len(view.Series), func(i int) bool { return view.Series[i].Date > flow.FlowDate }) - 1
		if idx < 0 {
			continue
		}
		view.Flows = append(view.Flows, ReturnsFlowMark{
			Date: flow.FlowDate, Direction: flow.Direction,
			CumulativeReturnCents: view.Series[idx].CumulativeReturnCents,
		})
	}

	// MWR/年化复用现有 XIRR 求解：终值取最后一期市值，现金流只含外部出入金。
	pseudo := make([]ValuationView, 0, len(points))
	for _, point := range points {
		pseudo = append(pseudo, ValuationView{ValueDate: point.Date, ValueCents: point.ValueCents})
	}
	view.MWR, view.Annualized = computeReturnsMetrics(pseudo, flows)
	return view, nil
}

// memberFilterMatches 判断记录归属是否命中筛选：filter 为 nil 表示不筛选，
// 指向 0 表示只看未归属记录，其余按成员 ID 精确匹配。
func memberFilterMatches(id, filter *uint64) bool {
	if filter == nil {
		return true
	}
	if *filter == 0 {
		return id == nil
	}
	return id != nil && *id == *filter
}

func filterTradesByMember(items []TradeView, filter *uint64) []TradeView {
	out := make([]TradeView, 0, len(items))
	for _, item := range items {
		if memberFilterMatches(item.MemberID, filter) {
			out = append(out, item)
		}
	}
	return out
}

func filterFlowsByMember(items []CashFlowView, filter *uint64) []CashFlowView {
	out := make([]CashFlowView, 0, len(items))
	for _, item := range items {
		if memberFilterMatches(item.MemberID, filter) {
			out = append(out, item)
		}
	}
	return out
}

func filterAdjustsByMember(items []CashAdjustmentView, filter *uint64) []CashAdjustmentView {
	out := make([]CashAdjustmentView, 0, len(items))
	for _, item := range items {
		if memberFilterMatches(item.MemberID, filter) {
			out = append(out, item)
		}
	}
	return out
}

// earliestDate 返回所有事件的首次发生日；无事件返回空串。
func earliestDate(trades []TradeView, flows []CashFlowView, adjusts []CashAdjustmentView, shareAdjusts []ShareAdjustmentView, opening CashAccountView, overrides []ValuationView) string {
	first := ""
	consider := func(date string) {
		if date == "" {
			return
		}
		if first == "" || date < first {
			first = date
		}
	}
	for _, trade := range trades {
		consider(trade.TradeDate)
	}
	for _, flow := range flows {
		consider(flow.FlowDate)
	}
	for _, adjust := range adjusts {
		consider(adjust.AdjustDate)
	}
	for _, adjust := range shareAdjusts {
		consider(adjust.AdjustDate)
	}
	for _, item := range overrides {
		consider(item.ValueDate)
	}
	consider(opening.OpeningDate)
	return first
}

// tradeSymbols 返回有交易或份额调整的标的代码（行情只需覆盖这些标的）。
func tradeSymbols(trades []TradeView, shareAdjusts []ShareAdjustmentView) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(trades)+len(shareAdjusts))
	for _, trade := range trades {
		if trade.Symbol == "" || seen[trade.Symbol] {
			continue
		}
		seen[trade.Symbol] = true
		out = append(out, trade.Symbol)
	}
	for _, adjust := range shareAdjusts {
		if adjust.Symbol == "" || seen[adjust.Symbol] {
			continue
		}
		seen[adjust.Symbol] = true
		out = append(out, adjust.Symbol)
	}
	return out
}

// collectSeriesDates 汇总曲线需要的日期：行情日 + 事件日 + 结尾日。
func collectSeriesDates(from, to string, quotes []domain.MarketQuote, trades []TradeView, flows []CashFlowView, adjusts []CashAdjustmentView, shareAdjusts []ShareAdjustmentView, opening CashAccountView, overrides []ValuationView) []string {
	set := map[string]bool{}
	add := func(date string) {
		if date >= from && date <= to {
			set[date] = true
		}
	}
	for _, quote := range quotes {
		add(quote.TradeDate)
	}
	for _, trade := range trades {
		add(trade.TradeDate)
	}
	for _, flow := range flows {
		add(flow.FlowDate)
	}
	for _, adjust := range adjusts {
		add(adjust.AdjustDate)
	}
	for _, adjust := range shareAdjusts {
		add(adjust.AdjustDate)
	}
	for _, item := range overrides {
		add(item.ValueDate)
	}
	add(opening.OpeningDate)
	add(to)

	dates := make([]string, 0, len(set))
	for date := range set {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	return dates
}

// trimPoints 只保留展示区间内的点（计算仍基于完整历史）。
func trimPoints(points []ReturnsPoint, from string) []ReturnsPoint {
	idx := sort.Search(len(points), func(i int) bool { return points[i].Date >= from })
	if idx >= len(points) {
		return nil
	}
	return points[idx:]
}

// trimAssetSeries 把单资产曲线裁剪到展示区间并降采样；区间内没有点的资产不返回。
func trimAssetSeries(items []AssetReturnsSeries, from string, limit int) []AssetReturnsSeries {
	out := make([]AssetReturnsSeries, 0, len(items))
	for _, item := range items {
		points := trimPoints(item.Series, from)
		if len(points) == 0 {
			continue
		}
		item.Series = downsample(points, limit)
		item.CumulativeReturnCents = item.Series[len(item.Series)-1].CumulativeReturnCents
		out = append(out, item)
	}
	return out
}

// downsample 等距降采样，保证首尾点保留。
func downsample(points []ReturnsPoint, limit int) []ReturnsPoint {
	if limit <= 2 || len(points) <= limit {
		return points
	}
	step := (len(points) + limit - 1) / limit
	out := make([]ReturnsPoint, 0, limit)
	for i := 0; i < len(points); i += step {
		out = append(out, points[i])
	}
	if last := points[len(points)-1]; out[len(out)-1].Date != last.Date {
		out = append(out, last)
	}
	return out
}

// missingDateSummary 统计区间内缺失行情的交易日：
// 返回最多 10 条的兼容明细、连续缺失区间以及缺失交易日总数。
func missingDateSummary(from, to string, quotes []domain.MarketQuote) ([]string, []MissingRange, int) {
	present := map[string]bool{}
	for _, quote := range quotes {
		present[quote.TradeDate] = true
	}
	start, err := time.ParseInLocation(ledgerDateLayout, from, ledgerZone)
	if err != nil {
		return []string{}, []MissingRange{}, 0
	}
	end, err := time.ParseInLocation(ledgerDateLayout, to, ledgerZone)
	if err != nil {
		return []string{}, []MissingRange{}, 0
	}
	dates := make([]string, 0, 10)
	ranges := make([]MissingRange, 0)
	total := 0
	open := -1
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		// 只统计真实交易日：周末、内置 A 股休市日与追加配置的休市日不算缺失。
		if !marketdata.IsTradingDay(day) {
			continue
		}
		date := day.Format(ledgerDateLayout)
		if present[date] {
			open = -1
			continue
		}
		total++
		if len(dates) < 10 {
			dates = append(dates, date)
		}
		if open < 0 {
			ranges = append(ranges, MissingRange{Start: date, End: date, Count: 1})
			open = len(ranges) - 1
		} else {
			ranges[open].End = date
			ranges[open].Count++
		}
	}
	return dates, ranges, total
}

// confirmedTradeCount 统计已确认交易笔数。
func confirmedTradeCount(trades []TradeView) int {
	n := 0
	for _, trade := range trades {
		if trade.Status == domain.LedgerTradeConfirmed {
			n++
		}
	}
	return n
}

// daysBetween 返回两个 YYYY-MM-DD 之间相差的天数（不含首日）。
func daysBetween(from, to string) int {
	start, err := time.Parse(ledgerDateLayout, from)
	if err != nil {
		return 0
	}
	end, err := time.Parse(ledgerDateLayout, to)
	if err != nil {
		return 0
	}
	return int(end.Sub(start).Hours() / 24)
}
