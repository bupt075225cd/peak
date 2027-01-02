package service

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	"peak/apps/asset-service/internal/marketdata"
	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

// 汇率换算相关常量。
const (
	// fxRateScale 汇率定点倍数：1e-6，1 外币 = RateMicros / 1e6 CNY。
	fxRateScale int64 = 1_000_000
	// fxMaxStaleDays 最新汇率允许的最大滞后天数；超过视为不可用，不按面值降级。
	fxMaxStaleDays = 7
	// fxCoverageSlackDays 判断区间汇率是否已覆盖时的容差（周末/节假日无报价）。
	fxCoverageSlackDays = 7
	// fxHistoryLookbackDays 历史折算向前多取的天数，保证区间起点前也能取到最近汇率。
	fxHistoryLookbackDays = 14
	// fxSyncLookbackDays 定时任务每次回补的最近天数，同时用于当前汇率的兜底刷新。
	fxSyncLookbackDays = 14
	// fxMaxFetchDays 单次向上游请求的最大日历天数。
	fxMaxFetchDays = 730
)

// fxConverter 当前汇率换算器（1 外币兑人民币）。
type fxConverter struct {
	rates    map[string]int64
	rateDate string
}

// fxHistory 按日的历史汇率序列，供收益与持仓按发生日折算。
type fxHistory struct {
	dates map[string][]string
	rates map[string][]int64
}

// normalizeCurrency 归一化币种，空串按 CNY 处理。
func normalizeCurrency(currency string) string {
	q := strings.ToUpper(strings.TrimSpace(currency))
	if q == "" {
		return domain.LedgerCurrencyCNY
	}
	return q
}

// uniqueFxQuotes 提取去重后的外币币种列表（排除 CNY，按字典序稳定输出）。
func uniqueFxQuotes(currencies []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(currencies))
	for _, c := range currencies {
		q := normalizeCurrency(c)
		if q == domain.LedgerCurrencyCNY || seen[q] {
			continue
		}
		seen[q] = true
		out = append(out, q)
	}
	sort.Strings(out)
	return out
}

// fxItemQuotes 汇总条目中出现的所有外币币种。
func fxItemQuotes(views []ItemView) []string {
	currencies := make([]string, 0, len(views))
	for _, v := range views {
		currencies = append(currencies, v.Currency)
	}
	return uniqueFxQuotes(currencies)
}

// fxCents 把原币金额（分）按汇率（1e-6）折算为人民币分，四舍五入（正负对称）。
func fxCents(cents, rateMicros int64) int64 {
	if cents == 0 || rateMicros <= 0 {
		return 0
	}
	neg := cents < 0
	if neg {
		cents = -cents
	}
	if cents > (math.MaxInt64-fxRateScale/2)/rateMicros {
		return math.MaxInt64
	}
	out := (cents*rateMicros + fxRateScale/2) / fxRateScale
	if neg {
		return -out
	}
	return out
}

// convertCents 把金额折算为人民币。
func (c *fxConverter) convertCents(cents int64, currency string) (int64, error) {
	quote := normalizeCurrency(currency)
	if quote == domain.LedgerCurrencyCNY {
		return cents, nil
	}
	if c == nil {
		return 0, bizerr.New(bizerr.CodeUpstream, "汇率暂不可用，请稍后重试")
	}
	rate, ok := c.rates[quote]
	if !ok || rate <= 0 {
		return 0, bizerr.New(bizerr.CodeUpstream, "缺少"+quote+"汇率，请稍后重试")
	}
	return fxCents(cents, rate), nil
}

// convertCents 按指定日期（不晚于该日的最近汇率）把金额折算为人民币。
func (h *fxHistory) convertCents(cents int64, currency, date string) (int64, error) {
	quote := normalizeCurrency(currency)
	if quote == domain.LedgerCurrencyCNY {
		return cents, nil
	}
	rate, ok := h.rateAt(quote, date)
	if !ok {
		return 0, bizerr.New(bizerr.CodeUpstream, "缺少"+quote+"在"+date+"前的汇率，请稍后重试")
	}
	return fxCents(cents, rate), nil
}

// dateAt 返回不晚于 date 的最近汇率报价日；无数据时返回空串。
func (h *fxHistory) dateAt(quote, date string) string {
	if h == nil {
		return ""
	}
	dates := h.dates[quote]
	idx := sort.Search(len(dates), func(i int) bool { return dates[i] > date })
	if idx == 0 {
		return ""
	}
	return dates[idx-1]
}

// rateAt 返回不晚于 date 的最近汇率（1e-6）。
func (h *fxHistory) rateAt(quote, date string) (int64, bool) {
	if h == nil {
		return 0, false
	}
	dates := h.dates[quote]
	rates := h.rates[quote]
	if len(dates) == 0 {
		return 0, false
	}
	idx := sort.Search(len(dates), func(i int) bool { return dates[i] > date })
	if idx == 0 {
		return 0, false
	}
	return rates[idx-1], true
}

// shiftLedgerDate 在 YYYY-MM-DD 上加减天数。
func shiftLedgerDate(date string, delta int) string {
	at, err := time.ParseInLocation(ledgerDateLayout, date, ledgerZone)
	if err != nil {
		return date
	}
	return at.AddDate(0, 0, delta).Format(ledgerDateLayout)
}

// fxNeedsRefresh 判断最新汇率是否需要向上游刷新（缺失或接近过期）。
func fxNeedsRefresh(rows []domain.LedgerFxRate, quotes []string, today string) bool {
	have := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.RateMicros <= 0 {
			continue
		}
		have[row.Quote] = row.RateDate
	}
	for _, q := range quotes {
		date, ok := have[q]
		if !ok || daysBetween(date, today) > fxMaxStaleDays {
			return true
		}
	}
	return false
}

// fetchFxRates 向上游抓取 [from, to] 区间的汇率并幂等写入。
func (s *Service) fetchFxRates(ctx context.Context, repo *repository.Repository, quotes []string, from, to string) error {
	if len(quotes) == 0 {
		return nil
	}
	if s.fx == nil {
		return bizerr.New(bizerr.CodeUpstream, "汇率来源未配置")
	}
	fromAt, err := time.ParseInLocation(ledgerDateLayout, from, ledgerZone)
	if err != nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "汇率起始日期格式应为 YYYY-MM-DD")
	}
	toAt, err := time.ParseInLocation(ledgerDateLayout, to, ledgerZone)
	if err != nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "汇率截止日期格式应为 YYYY-MM-DD")
	}
	if toAt.Before(fromAt) {
		return nil
	}
	now := s.nowUTC()
	var firstErr error
	for start := fromAt; !start.After(toAt); {
		end := start.AddDate(0, 0, fxMaxFetchDays-1)
		if end.After(toAt) {
			end = toAt
		}
		rates, err := s.fx.FetchDaily(ctx, quotes, start, end)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		rows := make([]domain.LedgerFxRate, 0, len(rates))
		for _, r := range rates {
			if !domain.LedgerFxQuoteValid(r.Quote) || r.RateMicros <= 0 || r.RateDate == "" {
				continue
			}
			rows = append(rows, domain.LedgerFxRate{
				Quote: r.Quote, RateDate: r.RateDate, RateMicros: r.RateMicros,
				Source: r.Source, FetchedAt: now,
			})
		}
		if len(rows) > 0 {
			if err := repo.UpsertFxRates(ctx, rows); err != nil {
				return err
			}
		}
		start = end.AddDate(0, 0, 1)
	}
	return firstErr
}

// loadFxConverter 读取指定外币币种的最新汇率；缺失或过期时尝试刷新一次。
// 无外币币种时返回恒等换算器。刷新后仍缺失/过期则返回错误，绝不按面值静默降级。
func (s *Service) loadFxConverter(ctx context.Context, repo *repository.Repository, currencies []string) (*fxConverter, error) {
	quotes := uniqueFxQuotes(currencies)
	if len(quotes) == 0 {
		return &fxConverter{}, nil
	}
	today := s.businessToday()
	rows, err := repo.LatestFxRates(ctx, quotes)
	if err != nil {
		return nil, err
	}
	if fxNeedsRefresh(rows, quotes, today) {
		from := shiftLedgerDate(today, -fxSyncLookbackDays)
		if err := s.fetchFxRates(ctx, repo, quotes, from, today); err != nil && s.log != nil {
			s.log.Warn("fx rate refresh failed", zap.Error(err))
		}
		if rows, err = repo.LatestFxRates(ctx, quotes); err != nil {
			return nil, err
		}
	}
	conv := &fxConverter{rates: make(map[string]int64, len(quotes))}
	latestDate := make(map[string]string, len(quotes))
	for _, row := range rows {
		if row.RateMicros <= 0 || latestDate[row.Quote] != "" {
			continue
		}
		conv.rates[row.Quote] = row.RateMicros
		latestDate[row.Quote] = row.RateDate
	}
	rateDate := ""
	for _, q := range quotes {
		date, ok := latestDate[q]
		if !ok {
			return nil, bizerr.New(bizerr.CodeUpstream, "缺少"+q+"汇率，请稍后重试")
		}
		if daysBetween(date, today) > fxMaxStaleDays {
			return nil, bizerr.New(bizerr.CodeUpstream, "汇率数据已过期（最近 "+date+"），请稍后重试")
		}
		if rateDate == "" || date < rateDate {
			rateDate = date
		}
	}
	conv.rateDate = rateDate
	return conv, nil
}

// SyncFxRates 定时任务入口：回补最近两周各外币兑人民币汇率。
func (s *Service) SyncFxRates(ctx context.Context) error {
	today := s.businessToday()
	from := shiftLedgerDate(today, -fxSyncLookbackDays)
	return s.fetchFxRates(ctx, s.repo, domain.LedgerFxQuotes(), from, today)
}

// EnsureFxRates 确保 [from, to] 区间各外币汇率已缓存（区间首尾在容差内则跳过上游）。
func (s *Service) EnsureFxRates(ctx context.Context, from, to string) error {
	return s.ensureFxRatesWithRepo(ctx, s.repo, from, to)
}

// ensureFxRatesWithRepo 与 EnsureFxRates 相同，但使用指定仓储（事务内读取/写入）。
// 供收益与历史持仓按发生日取用；区间起点前额外多取一段，保证起点当日也能向前取值。
func (s *Service) ensureFxRatesWithRepo(ctx context.Context, repo *repository.Repository, from, to string) error {
	quotes := domain.LedgerFxQuotes()
	if len(quotes) == 0 {
		return nil
	}
	if _, err := time.ParseInLocation(ledgerDateLayout, from, ledgerZone); err != nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "日期格式应为 YYYY-MM-DD")
	}
	if _, err := time.ParseInLocation(ledgerDateLayout, to, ledgerZone); err != nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "日期格式应为 YYYY-MM-DD")
	}
	today := s.businessToday()
	if to > today {
		to = today
	}
	if from > to {
		return nil
	}
	rows, err := repo.ListFxRates(ctx, quotes, from, to)
	if err != nil {
		return err
	}
	earliest := map[string]string{}
	latest := map[string]string{}
	for _, row := range rows {
		if earliest[row.Quote] == "" {
			earliest[row.Quote] = row.RateDate
		}
		latest[row.Quote] = row.RateDate
	}
	var missing []string
	for _, q := range quotes {
		first, last := earliest[q], latest[q]
		if first == "" || daysBetween(from, first) > fxCoverageSlackDays || daysBetween(last, to) > fxCoverageSlackDays {
			missing = append(missing, q)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	start := shiftLedgerDate(from, -fxHistoryLookbackDays)
	return s.fetchFxRates(ctx, repo, missing, start, to)
}

// loadFxHistory 读取 [from, to] 区间的按日汇率历史（缺失时自动回补）。
func (s *Service) loadFxHistory(ctx context.Context, repo *repository.Repository, from, to string, currencies []string) (*fxHistory, error) {
	quotes := uniqueFxQuotes(currencies)
	if len(quotes) == 0 {
		return &fxHistory{}, nil
	}
	if err := s.ensureFxRatesWithRepo(ctx, repo, from, to); err != nil && s.log != nil {
		s.log.Warn("fx history backfill failed", zap.Error(err))
	}
	start := shiftLedgerDate(from, -fxHistoryLookbackDays)
	rows, err := repo.ListFxRates(ctx, quotes, start, to)
	if err != nil {
		return nil, err
	}
	h := &fxHistory{dates: map[string][]string{}, rates: map[string][]int64{}}
	for _, row := range rows {
		if row.RateMicros <= 0 {
			continue
		}
		h.dates[row.Quote] = append(h.dates[row.Quote], row.RateDate)
		h.rates[row.Quote] = append(h.rates[row.Quote], row.RateMicros)
	}
	return h, nil
}

// SetFxProvider 替换汇率来源（由 main 按配置注入）。
func (s *Service) SetFxProvider(p marketdata.FxProvider) {
	if p == nil {
		s.fx = marketdata.NewMockFx()
		return
	}
	s.fx = p
}

// assetCurrencyMap 读取用户全部资产（含归档）的标的 → 币种映射。
func (s *Service) assetCurrencyMap(ctx context.Context, repo *repository.Repository, owner string) (map[string]string, []string, error) {
	assets, err := repo.ListAssets(ctx, owner, true)
	if err != nil {
		return nil, nil, err
	}
	bySymbol := make(map[string]string, len(assets))
	currencies := make([]string, 0, len(assets))
	for _, asset := range assets {
		currency := normalizeCurrency(asset.Currency)
		bySymbol[asset.Symbol] = currency
		currencies = append(currencies, currency)
	}
	return bySymbol, currencies, nil
}

// enrichTradesCNY 为列表展示的交易补充人民币折算字段（不修改原始记录）。
func (s *Service) enrichTradesCNY(ctx context.Context, repo *repository.Repository, owner string, trades []TradeView) ([]TradeView, error) {
	if len(trades) == 0 {
		return trades, nil
	}
	bySymbol, currencies, err := s.assetCurrencyMap(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	minDate, maxDate := "", ""
	for _, trade := range trades {
		if normalizeCurrency(bySymbol[trade.Symbol]) == domain.LedgerCurrencyCNY {
			continue
		}
		if minDate == "" || trade.TradeDate < minDate {
			minDate = trade.TradeDate
		}
		if trade.TradeDate > maxDate {
			maxDate = trade.TradeDate
		}
	}
	if minDate == "" {
		return trades, nil
	}
	hist, err := s.loadFxHistory(ctx, repo, minDate, maxDate, currencies)
	if err != nil {
		return nil, err
	}
	out := make([]TradeView, len(trades))
	copy(out, trades)
	for i := range out {
		currency := normalizeCurrency(bySymbol[out[i].Symbol])
		if currency == domain.LedgerCurrencyCNY {
			continue
		}
		amount, err := hist.convertCents(out[i].AmountCents, currency, out[i].TradeDate)
		if err != nil {
			return nil, err
		}
		fee, err := hist.convertCents(out[i].FeeCents, currency, out[i].TradeDate)
		if err != nil {
			return nil, err
		}
		price, err := hist.convertCents(out[i].PriceScaled, currency, out[i].TradeDate)
		if err != nil {
			return nil, err
		}
		out[i].AmountCNYCents, out[i].FeeCNYCents, out[i].PriceCNYScaled = &amount, &fee, &price
	}
	return out, nil
}

// enrichCashAdjustmentsCNY 为列表展示的现金调整补充人民币折算字段（不修改原始记录）。
func (s *Service) enrichCashAdjustmentsCNY(ctx context.Context, repo *repository.Repository, owner string, rows []CashAdjustmentView) ([]CashAdjustmentView, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	bySymbol, currencies, err := s.assetCurrencyMap(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	minDate, maxDate := "", ""
	for _, row := range rows {
		if normalizeCurrency(bySymbol[row.Symbol]) == domain.LedgerCurrencyCNY {
			continue
		}
		if minDate == "" || row.AdjustDate < minDate {
			minDate = row.AdjustDate
		}
		if row.AdjustDate > maxDate {
			maxDate = row.AdjustDate
		}
	}
	if minDate == "" {
		return rows, nil
	}
	hist, err := s.loadFxHistory(ctx, repo, minDate, maxDate, currencies)
	if err != nil {
		return nil, err
	}
	out := make([]CashAdjustmentView, len(rows))
	copy(out, rows)
	for i := range out {
		currency := normalizeCurrency(bySymbol[out[i].Symbol])
		if currency == domain.LedgerCurrencyCNY {
			continue
		}
		amount, err := hist.convertCents(out[i].AmountCents, currency, out[i].AdjustDate)
		if err != nil {
			return nil, err
		}
		out[i].AmountCNYCents = &amount
	}
	return out, nil
}
