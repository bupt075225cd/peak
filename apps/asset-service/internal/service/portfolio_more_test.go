package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"peak/apps/asset-service/internal/marketdata"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
)

// fixedProvider 用于验证行情来源可替换（Name 与内置 mock 不同）。
type fixedProvider struct {
	name string
}

func (p fixedProvider) Name() string { return p.name }

func (p fixedProvider) FetchDaily(context.Context, []string, time.Time, time.Time) ([]marketdata.Quote, error) {
	return nil, nil
}

type quoteFetchRange struct {
	from string
	to   string
}

// quoteSourceProvider 为区间内每个工作日返回固定价格的行情，用于验证来源替换与回补。
type quoteSourceProvider struct {
	name   string
	source string
	price  int64
	from   string
	to     string
	calls  []quoteFetchRange
}

func (p *quoteSourceProvider) Name() string { return p.name }

func (p *quoteSourceProvider) FetchDaily(_ context.Context, symbols []string, from, to time.Time) ([]marketdata.Quote, error) {
	p.from, p.to = from.Format(marketdata.DateLayout), to.Format(marketdata.DateLayout)
	p.calls = append(p.calls, quoteFetchRange{from: p.from, to: p.to})
	out := make([]marketdata.Quote, 0, len(symbols)*7)
	for _, day := range marketdata.TradingDays(from, to) {
		for _, symbol := range symbols {
			out = append(out, marketdata.Quote{
				Symbol: symbol, TradeDate: day.Format(marketdata.DateLayout),
				PriceScaled: p.price, Source: p.source,
			})
		}
	}
	return out, nil
}

func TestTradesAndCashAccount(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	// 无交易时返回空切片而非 nil，便于前端直接渲染。
	if list, err := svc.ListTrades(ctx, owner); err != nil || len(list) != 0 {
		t.Fatalf("empty trades = %+v, %v", list, err)
	}

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	created, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000, FeeCents: 500, Note: "首笔",
	})
	if err != nil {
		t.Fatalf("trade: %v", err)
	}
	list, err := svc.ListTrades(ctx, owner)
	if err != nil || len(list) != 1 {
		t.Fatalf("trades = %+v, %v", list, err)
	}
	if list[0].ID != created.ID || list[0].Name != "贵州茅台" || list[0].Note != "首笔" {
		t.Fatalf("trade view = %+v", list[0])
	}

	// 未设置期初现金时返回零值，币种仍为 CNY。
	account, err := svc.GetCashAccount(ctx, owner)
	if err != nil || account == nil || account.OpeningCents != 0 || account.Currency != domain.LedgerCurrencyCNY {
		t.Fatalf("default cash account = %+v, %v", account, err)
	}

	today := svc.businessToday()
	set, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{
		Currency: domain.LedgerCurrencyCNY, OpeningDate: "2026-01-01", OpeningCents: 1_500_000,
	})
	if err != nil || set.OpeningCents != 1_500_000 || set.OpeningDate != "2026-01-01" {
		t.Fatalf("set cash = %+v, %v", set, err)
	}
	account, err = svc.GetCashAccount(ctx, owner)
	if err != nil || account == nil || account.OpeningCents != 1_500_000 || account.OpeningDate != "2026-01-01" {
		t.Fatalf("cash account after set = %+v, %v", account, err)
	}

	// 再次写入覆盖期初余额，不新增记录；空日期取今天。
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 2_000_000}); err != nil {
		t.Fatalf("overwrite cash: %v", err)
	}
	if account, _ = svc.GetCashAccount(ctx, owner); account.OpeningCents != 2_000_000 || account.OpeningDate != "2026-01-01" {
		t.Fatalf("overwritten cash = %+v", account)
	}
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{OpeningCents: 2_000_000}); err != nil {
		t.Fatalf("cash with default date: %v", err)
	}
	if account, _ = svc.GetCashAccount(ctx, owner); account.OpeningDate != today {
		t.Fatalf("default date cash = %+v", account)
	}
	// 回到交易日之前的期初，验证现金扣减。
	if _, err := svc.SetCashAccount(ctx, owner, "t", CashAccountView{OpeningDate: "2026-01-01", OpeningCents: 2_000_000}); err != nil {
		t.Fatalf("restore cash date: %v", err)
	}

	// 期初现金进入收益页现金余额（买入金额 5000 元 + 费用 5 元）。
	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns: %v", err)
	}
	if view.CashCents != 2_000_000-500_500 {
		t.Fatalf("cash in returns = %d", view.CashCents)
	}

	invalid := []CashAccountView{
		{OpeningCents: -1},
		{OpeningCents: MaxAmountCents + 1},
		{Currency: "XYZ"},
		{OpeningDate: "2999-01-01"},
		{OpeningDate: "1999-12-31"},
		{OpeningDate: "2026-13-01"},
	}
	for _, in := range invalid {
		if _, err := svc.SetCashAccount(ctx, owner, "t", in); bizerr.CodeOf(err) != bizerr.CodeInvalidArgument {
			t.Fatalf("invalid cash %+v err = %v", in, err)
		}
	}

	// 跨主体隔离：他人既看不到交易，也看不到期初现金。
	other := svc.OwnerRef(2)
	if _, err := svc.AcceptConsent(ctx, other, domain.LedgerConsentPolicyVersion, "127.0.0.1", "t"); err != nil {
		t.Fatalf("consent other: %v", err)
	}
	if list, _ := svc.ListTrades(ctx, other); len(list) != 0 {
		t.Fatalf("cross-owner trades = %d", len(list))
	}
	if account, _ := svc.GetCashAccount(ctx, other); account.OpeningCents != 0 {
		t.Fatalf("cross-owner cash = %+v", account)
	}
	if list, err := svc.ListCashAdjustments(ctx, owner); err != nil || len(list) != 0 {
		t.Fatalf("empty adjustments = %+v, %v", list, err)
	}
}

func TestQuoteSyncRefreshAndStatus(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	// 没有资产时不触发抓取。
	if n, err := svc.SyncQuotes(ctx); err != nil || n != 0 {
		t.Fatalf("sync without assets = %d, %v", n, err)
	}
	if n, err := svc.RefreshQuotes(ctx, owner); err != nil || n != 0 {
		t.Fatalf("refresh without assets = %d, %v", n, err)
	}

	// 现金类资产不需要行情，刷新应跳过。
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{
		Symbol: "MY-CASH", Kind: domain.LedgerAssetCash, Alias: "活钱",
	}); err != nil {
		t.Fatalf("cash asset: %v", err)
	}
	if n, err := svc.RefreshQuotes(ctx, owner); err != nil || n != 0 {
		t.Fatalf("refresh cash only = %d, %v", n, err)
	}
	status, err := svc.MarketStatus(ctx, owner)
	if err != nil || status.TrackedSymbols != 0 || status.CoveragePercent != 100 {
		t.Fatalf("status without quote assets = %+v, %v", status, err)
	}

	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"}); err != nil {
		t.Fatalf("stock asset: %v", err)
	}
	if n, err := svc.SyncQuotes(ctx); err != nil || n != 1 {
		t.Fatalf("sync = %d, %v", n, err)
	}
	if n, err := svc.RefreshQuotes(ctx, owner); err != nil || n != 1 {
		t.Fatalf("refresh = %d, %v", n, err)
	}

	status, err = svc.MarketStatus(ctx, owner)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Provider != "mock" || status.TrackedSymbols != 1 || status.LastQuoteDate == "" {
		t.Fatalf("status = %+v", status)
	}
	if status.CoveragePercent <= 0 || len(status.MissingDates) > 10 {
		t.Fatalf("coverage = %+v", status)
	}

	// 归档资产不参与跟踪。
	archived := true
	assets, err := svc.ListAssets(ctx, owner)
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	for _, asset := range assets {
		if asset.Symbol == "600519" {
			if _, err := svc.UpdateAsset(ctx, owner, "t", asset.ID, AssetPatchInput{Archived: &archived}); err != nil {
				t.Fatalf("archive: %v", err)
			}
		}
	}
	if status, _ = svc.MarketStatus(ctx, owner); status.TrackedSymbols != 0 {
		t.Fatalf("archived status = %+v", status)
	}
}

func TestQuoteProviderSwitchAndEnsureQuotesGuards(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()

	if name := svc.QuoteProviderName(); name != "mock" {
		t.Fatalf("default provider = %q", name)
	}
	svc.SetQuoteProvider(fixedProvider{name: "custom"})
	if name := svc.QuoteProviderName(); name != "custom" {
		t.Fatalf("switched provider = %q", name)
	}
	svc.SetQuoteProvider(nil)
	if name := svc.QuoteProviderName(); name != "mock" {
		t.Fatalf("nil provider fallback = %q", name)
	}

	// 空标的、非法日期、倒序区间都应静默跳过。
	if err := svc.EnsureQuotes(ctx, nil, "2026-01-01", "2026-01-10"); err != nil {
		t.Fatalf("ensure empty: %v", err)
	}
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "bad", "2026-01-10"); err != nil {
		t.Fatalf("ensure bad from: %v", err)
	}
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-01-10", "2026-01-01"); err != nil {
		t.Fatalf("ensure reversed: %v", err)
	}

	// 未注入来源时 EnsureQuotes 直接返回，不影响收益页。
	svc.quotes = nil
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2026-01-01", "2026-01-10"); err != nil {
		t.Fatalf("ensure without provider: %v", err)
	}
	if name := svc.QuoteProviderName(); name != "" {
		t.Fatalf("provider name without provider = %q", name)
	}

	// 超过 730 天的历史区间按批回补，不能只抓取最近两年。
	provider := &quoteSourceProvider{name: "tencent", source: "tencent", price: 1_000_000}
	svc.SetQuoteProvider(provider)
	if _, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"}); err != nil {
		t.Fatalf("asset: %v", err)
	}
	if err := svc.EnsureQuotes(ctx, []string{"600519"}, "2023-01-01", "2026-01-10"); err != nil {
		t.Fatalf("ensure full history: %v", err)
	}
	if len(provider.calls) < 2 {
		t.Fatalf("expected batched history fetch, got %d calls: %+v", len(provider.calls), provider.calls)
	}
	for _, call := range provider.calls {
		from, _ := time.Parse(marketdata.DateLayout, call.from)
		to, _ := time.Parse(marketdata.DateLayout, call.to)
		if days := int(to.Sub(from).Hours()/24) + 1; days > maxQuoteHistoryDays {
			t.Fatalf("fetch range too wide: %s..%s (%d days)", call.from, call.to, days)
		}
	}
	rows, err := svc.repo.ListQuotes(ctx, []string{"600519"}, "2023-01-01", "2026-01-10")
	if err != nil || len(rows) == 0 {
		t.Fatalf("full history quotes = %d, %v", len(rows), err)
	}
	if rows[0].TradeDate != "2023-01-03" {
		t.Fatalf("earliest quote = %s, want 2023-01-03", rows[0].TradeDate)
	}
}

// blockingQuoteProvider 阻塞抓取直到 release 关闭，用于验证收益页不被慢回补拖住。
type blockingQuoteProvider struct {
	name    string
	source  string
	price   int64
	started chan struct{}
	release chan struct{}
	mu      sync.Mutex
	calls   int
}

func (p *blockingQuoteProvider) Name() string { return p.name }

func (p *blockingQuoteProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *blockingQuoteProvider) FetchDaily(ctx context.Context, symbols []string, from, to time.Time) ([]marketdata.Quote, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	select {
	case p.started <- struct{}{}:
	default:
	}
	select {
	case <-p.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	out := make([]marketdata.Quote, 0, len(symbols)*7)
	for _, day := range marketdata.TradingDays(from, to) {
		for _, symbol := range symbols {
			out = append(out, marketdata.Quote{
				Symbol: symbol, TradeDate: day.Format(marketdata.DateLayout),
				PriceScaled: p.price, Source: p.source,
			})
		}
	}
	return out, nil
}

func TestReturnsDoesNotBlockOnSlowQuoteBackfill(t *testing.T) {
	svc, owner := seedService(t)
	ctx := t.Context()
	svc.opts.QuoteInteractiveWait = 30 * time.Millisecond
	provider := &blockingQuoteProvider{
		name: "tencent", source: "tencent", price: 600_000,
		started: make(chan struct{}, 1), release: make(chan struct{}),
	}
	svc.SetQuoteProvider(provider)

	stock, err := svc.CreateAsset(ctx, owner, "t", AssetInput{Symbol: "600519"})
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	if _, err := svc.CreateTrade(ctx, owner, "t", TradeInput{
		AssetID: stock.ID, TradeDate: "2026-01-05", Direction: domain.LedgerTradeBuy,
		SharesScaled: 1_000_000, PriceScaled: 500_000,
	}); err != nil {
		t.Fatalf("buy: %v", err)
	}

	start := time.Now()
	view, err := svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns with slow quotes: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("returns blocked for %v, want bounded wait", elapsed)
	}
	if view.MissingDateCount == 0 {
		t.Fatalf("expected missing dates before backfill completes: %+v", view)
	}
	initialMissing := view.MissingDateCount
	if view.LastQuoteDate != "" {
		t.Fatalf("unexpected quote before backfill: %q", view.LastQuoteDate)
	}
	select {
	case <-provider.started:
	case <-time.After(time.Second):
		t.Fatal("background backfill did not start")
	}

	// 后台任务进行中再次访问应直接返回且不重复抓取。
	start = time.Now()
	if _, err := svc.Returns(ctx, owner); err != nil {
		t.Fatalf("second returns: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("second returns blocked for %v", elapsed)
	}
	if calls := provider.callCount(); calls != 1 {
		t.Fatalf("provider calls while backfill running = %d, want 1", calls)
	}

	close(provider.release)
	deadline := time.Now().Add(3 * time.Second)
	for {
		rows, err := svc.repo.ListQuotes(ctx, []string{"600519"}, "2026-01-05", "2027-01-01")
		if err == nil && len(rows) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background backfill did not persist quotes: rows=%d err=%v", len(rows), err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	view, err = svc.Returns(ctx, owner)
	if err != nil {
		t.Fatalf("returns after backfill: %v", err)
	}
	if view.MissingDateCount >= initialMissing {
		t.Fatalf("missing dates after backfill = %d (initial %d)", view.MissingDateCount, initialMissing)
	}
	if view.LastQuoteDate == "" {
		t.Fatal("expected quotes after background backfill")
	}
	if calls := provider.callCount(); calls != 1 {
		t.Fatalf("provider calls after backfill = %d, want 1", calls)
	}
}
