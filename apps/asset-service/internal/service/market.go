package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	"peak/apps/asset-service/internal/marketdata"
	"peak/libs/domain"
)

// maxQuoteHistoryDays 单批行情回补覆盖的最大日历天数（约两年）。
// EnsureQuotes 会按该窗口分批向上游请求，避免单次查询过长或超出
// 行情源的单页历史上限，同时保证有交易记录的标的可回补完整历史。
const maxQuoteHistoryDays = 730

// defaultQuoteInteractiveWait 交互请求等待行情回补的默认上限。
// 超过后请求先用已有缓存渲染，剩余缺口继续在后台补齐，避免网关超时。
const defaultQuoteInteractiveWait = 2 * time.Second

// defaultQuoteBackfillTimeout 单个后台回补任务的最长运行时间。
const defaultQuoteBackfillTimeout = 5 * time.Minute

// maxSeriesPoints 收益曲线最多返回的点数，超出后等距降采样。
const maxSeriesPoints = 2000

// maxAssetSeriesPoints 单资产曲线最多返回的点数；切换资产时无需全量明细。
const maxAssetSeriesPoints = 600

// defaultQuoteReadyAt 当日行情就绪时刻（东八区 21:00）：A/HK 已收盘，
// 场外基金净值大多已更新。可由 marketdata.sync_at 覆盖。
const defaultQuoteReadyAt = 21 * time.Hour

// quoteCutoff 返回 day 当天可用于抓取/统计的最后一个业务日。
//
// 未到当日行情就绪时刻时，今天还没有收盘价/净值，不算缺失，
// 避免盘中反复向上游请求当天数据；未来日期按今天处理。
func (s *Service) quoteCutoff(day time.Time) time.Time {
	now := s.now().In(ledgerZone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ledgerZone)
	if day.After(today) {
		day = today
	}
	if day.Equal(today) && now.Sub(today) < s.opts.QuoteReadyAt {
		return today.AddDate(0, 0, -1)
	}
	return day
}

// quoteCutoffDate 是 quoteCutoff 的字符串版本，用于缺失日期展示。
func (s *Service) quoteCutoffDate(date string) string {
	at, err := time.ParseInLocation(ledgerDateLayout, date, ledgerZone)
	if err != nil {
		return date
	}
	return s.quoteCutoff(at).Format(ledgerDateLayout)
}

// EnsureQuotes 懒加载：只补齐 symbols 在 [from, to] 区间缺失的行情。
//
// 行情属公开数据，可全站复用；调用方遇到错误应降级为"最近可用价"，
// 不应阻塞收益页渲染。
func (s *Service) EnsureQuotes(ctx context.Context, symbols []string, from, to string) error {
	symbols, fromAt, toAt, ok := s.quoteRequestBounds(symbols, from, to)
	if !ok {
		return nil
	}
	return s.ensureQuotesSpan(ctx, symbols, fromAt, toAt)
}

// EnsureQuotesForRequest 为交互请求补齐行情：最多等待 QuoteInteractiveWait，
// 超时后继续在后台回补剩余区间（同一范围去重），请求先使用已有缓存渲染。
func (s *Service) EnsureQuotesForRequest(ctx context.Context, symbols []string, from, to string) error {
	symbols, fromAt, toAt, ok := s.quoteRequestBounds(symbols, from, to)
	if !ok {
		return nil
	}
	done, started := s.startQuoteBackfill(ctx, symbols, fromAt, toAt)
	if !started {
		return nil
	}
	wait := s.opts.QuoteInteractiveWait
	if wait <= 0 {
		wait = defaultQuoteInteractiveWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// quoteRequestBounds 归一化标的并校验时间窗口；无效输入或未注入来源时返回 false。
func (s *Service) quoteRequestBounds(symbols []string, from, to string) ([]string, time.Time, time.Time, bool) {
	symbols = dedupeSymbols(symbols)
	if len(symbols) == 0 || s.quotes == nil {
		return nil, time.Time{}, time.Time{}, false
	}
	fromAt, err := time.ParseInLocation(ledgerDateLayout, from, ledgerZone)
	if err != nil {
		return nil, time.Time{}, time.Time{}, false
	}
	toAt, err := time.ParseInLocation(ledgerDateLayout, to, ledgerZone)
	if err != nil || toAt.Before(fromAt) {
		return nil, time.Time{}, time.Time{}, false
	}
	toAt = s.quoteCutoff(toAt)
	if toAt.Before(fromAt) {
		return nil, time.Time{}, time.Time{}, false
	}
	return symbols, fromAt, toAt, true
}

// ensureQuotesSpan 按批补齐 [fromAt, toAt] 区间内的行情缺口。
func (s *Service) ensureQuotesSpan(ctx context.Context, symbols []string, fromAt, toAt time.Time) error {
	// 离线 mock 行情不得冒充真实行情：接入真实来源后，历史 mock 点视为缺失并回补。
	ignoreOffline := s.QuoteProviderName() != marketdata.QuoteProviderMock
	now := s.nowUTC()
	var firstErr error
	for start := fromAt; !start.After(toAt); {
		end := start.AddDate(0, 0, maxQuoteHistoryDays-1)
		if end.After(toAt) {
			end = toAt
		}
		if err := s.ensureQuotesRange(ctx, symbols, start, end, now, ignoreOffline); err != nil && firstErr == nil {
			firstErr = err
		}
		if ctx.Err() != nil {
			if firstErr == nil {
				firstErr = ctx.Err()
			}
			break
		}
		start = end.AddDate(0, 0, 1)
	}
	return firstErr
}

// startQuoteBackfill 启动后台回补任务；同范围已有任务在跑时不重复启动。
func (s *Service) startQuoteBackfill(ctx context.Context, symbols []string, fromAt, toAt time.Time) (<-chan error, bool) {
	key := s.quoteBackfillKey(symbols, fromAt, toAt)
	s.quoteMu.Lock()
	if s.quoteJobs == nil {
		s.quoteJobs = map[string]chan error{}
	}
	if _, running := s.quoteJobs[key]; running {
		s.quoteMu.Unlock()
		return nil, false
	}
	done := make(chan error, 1)
	s.quoteJobs[key] = done
	s.quoteMu.Unlock()

	bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultQuoteBackfillTimeout)
	go func() {
		defer cancel()
		defer func() {
			s.quoteMu.Lock()
			delete(s.quoteJobs, key)
			s.quoteMu.Unlock()
			close(done)
		}()
		err := s.ensureQuotesSpan(bgCtx, symbols, fromAt, toAt)
		if err != nil && s.log != nil {
			s.log.Warn("quote backfill failed", zap.Error(err))
		}
		done <- err
	}()
	return done, true
}

func (s *Service) quoteBackfillKey(symbols []string, fromAt, toAt time.Time) string {
	ordered := append([]string(nil), symbols...)
	sort.Strings(ordered)
	return s.QuoteProviderName() + "|" + fromAt.Format(ledgerDateLayout) + "|" +
		toAt.Format(ledgerDateLayout) + "|" + strings.Join(ordered, ",")
}

// ensureQuotesRange 补齐单个时间窗口内的行情缺口，窗口长度不超过
// maxQuoteHistoryDays，便于上游按批返回历史数据。
func (s *Service) ensureQuotesRange(ctx context.Context, symbols []string, fromAt, toAt time.Time, now time.Time, ignoreOffline bool) error {
	fromStr, toStr := fromAt.Format(ledgerDateLayout), toAt.Format(ledgerDateLayout)
	existing, err := s.repo.ListQuotes(ctx, symbols, fromStr, toStr)
	if err != nil {
		return err
	}
	have := make(map[string]map[string]bool, len(symbols))
	for _, quote := range existing {
		if ignoreOffline && quote.Source == marketdata.QuoteProviderMock {
			continue
		}
		if have[quote.Symbol] == nil {
			have[quote.Symbol] = map[string]bool{}
		}
		have[quote.Symbol][quote.TradeDate] = true
	}

	var rows []domain.MarketQuote
	var fetchErr error
	for _, symbol := range symbols {
		if err := ctx.Err(); err != nil {
			if fetchErr == nil {
				fetchErr = err
			}
			break
		}
		missingSet := map[string]bool{}
		var first, last time.Time
		for _, day := range marketdata.TradingDays(fromAt, toAt) {
			date := day.Format(ledgerDateLayout)
			if have[symbol][date] {
				continue
			}
			missingSet[date] = true
			if first.IsZero() {
				first = day
			}
			last = day
		}
		if len(missingSet) == 0 {
			continue
		}
		quotes, err := s.quotes.FetchDaily(ctx, []string{symbol}, first, last)
		if err != nil {
			if fetchErr == nil {
				fetchErr = err
			}
			continue
		}
		for _, quote := range quotes {
			if !missingSet[quote.TradeDate] {
				continue
			}
			rows = append(rows, domain.MarketQuote{
				Symbol: quote.Symbol, TradeDate: quote.TradeDate,
				PriceScaled: quote.PriceScaled, Source: quote.Source, FetchedAt: now,
			})
		}
	}
	if len(rows) > 0 {
		if err := s.repo.UpsertQuotes(ctx, rows); err != nil {
			return err
		}
	}
	return fetchErr
}

// SyncQuotes 定时任务入口：抓取全站被跟踪标的最近一周行情。
func (s *Service) SyncQuotes(ctx context.Context) (int, error) {
	symbols, err := s.repo.ListPortfolioSymbols(ctx)
	if err != nil || len(symbols) == 0 {
		return 0, err
	}
	today := s.businessToday()
	fromAt, _ := time.ParseInLocation(ledgerDateLayout, today, ledgerZone)
	err = s.EnsureQuotes(ctx, symbols, fromAt.AddDate(0, 0, -7).Format(ledgerDateLayout), today)
	return len(symbols), err
}

// RefreshQuotes 手动刷新：补齐该用户资产最近 30 天行情并返回标的数。
func (s *Service) RefreshQuotes(ctx context.Context, owner string) (int, error) {
	assets, err := s.listAssets(ctx, owner, false)
	if err != nil {
		return 0, err
	}
	symbols := make([]string, 0, len(assets))
	for _, asset := range assets {
		if domain.LedgerAssetNeedsQuote(asset.Kind) {
			symbols = append(symbols, asset.Symbol)
		}
	}
	if len(symbols) == 0 {
		return 0, nil
	}
	today := s.businessToday()
	fromAt, _ := time.ParseInLocation(ledgerDateLayout, today, ledgerZone)
	return len(symbols), s.EnsureQuotes(ctx, symbols, fromAt.AddDate(0, 0, -30).Format(ledgerDateLayout), today)
}

// MarketStatusView 行情状态（收益页顶部状态条）。
type MarketStatusView struct {
	Provider        string   `json:"provider"`
	LastQuoteDate   string   `json:"last_quote_date"`
	TrackedSymbols  int      `json:"tracked_symbols"`
	CoveragePercent float64  `json:"coverage_percent"`
	MissingDates    []string `json:"missing_dates"`
}

// MarketStatus 汇总行情覆盖情况：最近 30 天有多少交易日取到了价格。
func (s *Service) MarketStatus(ctx context.Context, owner string) (*MarketStatusView, error) {
	assets, err := s.listAssets(ctx, owner, true)
	if err != nil {
		return nil, err
	}
	symbols := make([]string, 0, len(assets))
	for _, asset := range assets {
		if !asset.Archived && domain.LedgerAssetNeedsQuote(asset.Kind) {
			symbols = append(symbols, asset.Symbol)
		}
	}
	view := &MarketStatusView{Provider: s.QuoteProviderName(), TrackedSymbols: len(symbols), MissingDates: []string{}}
	if len(symbols) == 0 {
		view.CoveragePercent = 100
		return view, nil
	}
	latest, err := s.repo.LatestQuoteDate(ctx, symbols)
	if err != nil {
		return nil, err
	}
	view.LastQuoteDate = latest

	today := s.businessToday()
	toAt, _ := time.ParseInLocation(ledgerDateLayout, today, ledgerZone)
	toAt = s.quoteCutoff(toAt)
	fromAt := toAt.AddDate(0, 0, -30)
	rows, err := s.repo.ListQuotes(ctx, symbols, fromAt.Format(ledgerDateLayout), toAt.Format(ledgerDateLayout))
	if err != nil {
		return nil, err
	}
	present := map[string]bool{}
	for _, row := range rows {
		present[row.TradeDate] = true
	}
	expected, hit := 0, 0
	for _, day := range marketdata.TradingDays(fromAt, toAt) {
		date := day.Format(ledgerDateLayout)
		expected++
		if present[date] {
			hit++
			continue
		}
		if len(view.MissingDates) < 10 {
			view.MissingDates = append(view.MissingDates, date)
		}
	}
	if expected > 0 {
		view.CoveragePercent = float64(hit) / float64(expected) * 100
	}
	return view, nil
}

// dedupeSymbols 去空、去重并统一大写。
func dedupeSymbols(symbols []string) []string {
	seen := make(map[string]bool, len(symbols))
	out := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		symbol = strings.ToUpper(strings.TrimSpace(symbol))
		if symbol == "" || seen[symbol] {
			continue
		}
		seen[symbol] = true
		out = append(out, symbol)
	}
	return out
}
