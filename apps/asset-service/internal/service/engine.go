package service

import (
	"sort"
	"strconv"
	"time"

	"peak/libs/domain"
)

// ReturnsPosition 期末持仓明细。
//
// 同一标的若由多位成员持有，会按成员拆成多行；MemberID 为空表示未归属成员。
type ReturnsPosition struct {
	AssetID      uint64  `json:"asset_id"`
	Symbol       string  `json:"symbol"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	RiskType     string  `json:"risk_type"`
	MemberID     *uint64 `json:"member_id"`
	MemberName   string  `json:"member_name"`
	SharesScaled int64   `json:"shares_scaled"`
	CostCents    int64   `json:"cost_cents"`
	PriceScaled  int64   `json:"price_scaled"`
	PriceDate    string  `json:"price_date"`
	ValueCents   int64   `json:"value_cents"`
	PnLCents     int64   `json:"pnl_cents"`
	StaleDays    int     `json:"stale_days"`
}

// AssetReturnsSeries 单个资产的累计收益曲线。
//
// Series 的 ValueCents 为该资产当日持仓市值，CumulativeReturnCents 为该资产
// 自首次交易以来的累计收益（未实现 + 已实现 + 分红/费用），不包含组合层面的
// 外部出入金与手工校准。
type AssetReturnsSeries struct {
	Symbol                string `json:"symbol"`
	Name                  string `json:"name"`
	Kind                  string `json:"kind"`
	CumulativeReturnCents int64  `json:"cumulative_return_cents"`
	// ValueCents 为期末持仓市值；MWR/TWR/Annualized 为该资产自身口径，
	// 数据不足时为 null。
	ValueCents int64          `json:"value_cents"`
	MWR        *float64       `json:"mwr"`
	Annualized *float64       `json:"annualized"`
	TWR        *float64       `json:"twr"`
	Days       int            `json:"days"`
	Series     []ReturnsPoint `json:"series"`
}

// portfolioData 估值引擎的输入（全部为解密后的视图）。
type portfolioData struct {
	assets       []AssetView
	trades       []TradeView
	flows        []CashFlowView
	adjusts      []CashAdjustmentView
	shareAdjusts []ShareAdjustmentView
	opening      CashAccountView
	overrides    map[string]ValuationView
}

// quotePoint 行情点（价格 1e-4 元）。
type quotePoint struct {
	date  string
	price int64
}

// valuationResult 估值引擎输出。
type valuationResult struct {
	points      []ReturnsPoint
	assetSeries []AssetReturnsSeries
	positions   []ReturnsPosition
	cashCents   int64
	twr         *float64
	valueDate   map[string]string // 各标的最后取价日（诊断用）
}

// memberHolding 单个成员在同一标的上的份额归属。
type memberHolding struct {
	id     *uint64
	name   string
	shares int64
	// riskShares 记录按交易类型（长期/稳健）统计的剩余份额，用于资产组成分桶。
	riskShares map[string]int64
}

// positionState 单标的持仓、成本与累计收益曲线。
type positionState struct {
	name      string
	kind      string
	shares    int64
	costCents int64
	lastPrice int64
	lastDate  string
	// priced 表示 lastPrice 来自真实行情；false 表示仍沿用成交价回退。
	priced bool
	// tradePriceDate 记录最近一次买入成交价回退的日期，用于区分当日买入
	// 与历史持仓首次接入行情，避免把买入当日正常收盘变动当成基准切换。
	tradePriceDate string
	// members 按成员拆分当前份额，用于持仓明细的归属展示；键由 memberBucketKey 生成。
	members map[string]*memberHolding
	// netCashCents 该标的买卖与分红/费用的累计净现金流：
	// 买入为负（含费用），卖出为正（扣费用），分红为正、费用/税为负。
	netCashCents int64
	traded       bool
	series       []ReturnsPoint
	// lastEvent series 中最后一次交易/调整的下标，用于裁剪已清仓曲线。
	lastEvent int
}

// computePortfolio 按日期单遍推进，产出每日市值、期末持仓与 TWR。
//
// 口径：
//   - 现金 = 期初现金 + 入金 - 出金 - 买入金额 - 费用 + 卖出金额 - 费用 + 分红/票息 - 费用/税；
//   - 市值 = Σ(份额 × 最近交易日价格) + 现金，价格缺失时回退到最近成交价；
//   - 累计收益额 = 市值 - 本金基数（期初现金 + 外部净投入）；
//   - TWR 用当日外部净流入修正，隔离出入金对收益率的影响。
func computePortfolio(data portfolioData, quotes map[string][]quotePoint, dates []string) valuationResult {
	result := valuationResult{valueDate: map[string]string{}}
	if len(dates) == 0 {
		return result
	}

	state := make(map[string]*positionState, len(data.assets))
	for _, asset := range data.assets {
		state[asset.Symbol] = &positionState{name: asset.Alias, kind: asset.Kind, lastEvent: -1}
	}

	cash := int64(0)
	var netInvested int64
	var growth float64 = 1
	started := false
	// 期初现金是开账时的存量本金：既作为曲线起点的现金基数，
	// 也计入累计收益的本金；不随期初日期做二次注入。
	if data.opening.OpeningDate != "" {
		cash = data.opening.OpeningCents
		netInvested = data.opening.OpeningCents
	}

	tradeIdx, flowIdx, adjustIdx, shareAdjustIdx := 0, 0, 0, 0
	quoteIdx := make(map[string]int, len(quotes))

	for _, date := range dates {
		var dailyFlow int64
		// 当日是否有该标的的交易/分红，用于标记资产曲线的最后一个事件点。
		touched := map[string]bool{}
		// 外部资金进出：计入净投入，同时作为 TWR 的现金流（买入卖出属于内部转移，不进这里）。
		for flowIdx < len(data.flows) && data.flows[flowIdx].FlowDate == date {
			flow := data.flows[flowIdx]
			delta := signedFlow(flow)
			cash += delta
			netInvested += delta
			dailyFlow += delta
			flowIdx++
		}
		// 分红/票息/费用/税：改变现金但不改变净投入，因此体现为收益。
		for adjustIdx < len(data.adjusts) && data.adjusts[adjustIdx].AdjustDate == date {
			adjust := data.adjusts[adjustIdx]
			delta := signedAdjust(adjust)
			cash += delta
			if adjust.Symbol != "" {
				st := state[adjust.Symbol]
				if st == nil {
					st = &positionState{lastEvent: -1}
					state[adjust.Symbol] = st
				}
				st.netCashCents += delta
				if st.traded {
					touched[adjust.Symbol] = true
				}
			}
			adjustIdx++
		}
		// 份额合并/拆分：除权日先于当日交易调整份额，成本与现金不变。
		for shareAdjustIdx < len(data.shareAdjusts) && data.shareAdjusts[shareAdjustIdx].AdjustDate == date {
			adjust := data.shareAdjusts[shareAdjustIdx]
			shareAdjustIdx++
			st := state[adjust.Symbol]
			if st == nil {
				st = &positionState{lastEvent: -1}
				state[adjust.Symbol] = st
			}
			applyShareAdjustment(st, adjust)
			if st.traded && st.shares > 0 {
				touched[adjust.Symbol] = true
			}
		}
		for tradeIdx < len(data.trades) && data.trades[tradeIdx].TradeDate == date {
			trade := data.trades[tradeIdx]
			tradeIdx++
			if trade.Status != domain.LedgerTradeConfirmed {
				continue
			}
			st := state[trade.Symbol]
			if st == nil {
				st = &positionState{lastEvent: -1}
				state[trade.Symbol] = st
			}
			if trade.Direction == domain.LedgerTradeBuy {
				cash -= trade.AmountCents + trade.FeeCents
				st.netCashCents -= trade.AmountCents + trade.FeeCents
				st.shares += trade.SharesScaled
				st.costCents += trade.AmountCents + trade.FeeCents
				addMemberShares(st, trade.MemberID, trade.MemberName, trade.SharesScaled, normalizedTradeRisk(trade.RiskType))
				st.lastPrice, st.lastDate = trade.PriceScaled, trade.TradeDate
				st.priced = false
				st.tradePriceDate = date
				st.traded = true
				touched[trade.Symbol] = true
				continue
			}
			cash += trade.AmountCents - trade.FeeCents
			st.netCashCents += trade.AmountCents - trade.FeeCents
			sold := trade.SharesScaled
			if sold > st.shares {
				sold = st.shares
			}
			if st.shares > 0 {
				reduce := st.costCents * trade.SharesScaled / st.shares
				st.costCents -= reduce
				st.shares -= trade.SharesScaled
			}
			reduceMemberShares(st, trade.MemberID, sold, normalizedTradeRisk(trade.RiskType))
			if st.shares <= 0 {
				st.shares, st.costCents = 0, 0
			}
			st.traded = true
			touched[trade.Symbol] = true
		}

		// 推进各标的的取价指针到不晚于当日的最近报价。
		valueCents := cash
		basisSwitch := false
		for symbol, st := range state {
			points := quotes[symbol]
			idx := quoteIdx[symbol]
			wasPriced := st.priced
			applied := false
			for idx < len(points) && points[idx].date <= date {
				st.lastPrice, st.lastDate = points[idx].price, points[idx].date
				idx++
				applied = true
			}
			quoteIdx[symbol] = idx
			if applied {
				st.priced = true
			}
			symbolSwitch := applied && !wasPriced && st.shares > 0 &&
				st.kind != domain.LedgerAssetCash && st.tradePriceDate != date
			if symbolSwitch {
				basisSwitch = true
			}
			assetValue := int64(0)
			if st.shares > 0 && st.kind != domain.LedgerAssetCash {
				assetValue = sharesValueCents(st.shares, st.lastPrice)
				valueCents += assetValue
			}
			if st.traded && st.kind != domain.LedgerAssetCash {
				st.series = append(st.series, ReturnsPoint{
					Date:                  date,
					ValueCents:            assetValue,
					CumulativeReturnCents: assetValue + st.netCashCents,
					priceBasisSwitch:      symbolSwitch,
				})
				if touched[symbol] {
					st.lastEvent = len(st.series) - 1
				}
			}
		}
		hasOverride := false
		if override, ok := data.overrides[date]; ok {
			valueCents = override.ValueCents
			hasOverride = true
		}

		if started && len(result.points) > 0 {
			previous := result.points[len(result.points)-1].ValueCents
			if previous > 0 && (!basisSwitch || hasOverride) {
				ratio := float64(valueCents-dailyFlow)/float64(previous) - 1
				if ratio > -1 && ratio < 100 {
					growth *= 1 + ratio
				}
			}
		}
		started = true

		result.points = append(result.points, ReturnsPoint{
			Date:                  date,
			ValueCents:            valueCents,
			CumulativeReturnCents: valueCents - netInvested,
		})
	}

	result.cashCents = cash
	lastDate := result.points[len(result.points)-1].Date
	for _, asset := range data.assets {
		st := state[asset.Symbol]
		if st == nil || st.shares <= 0 || st.kind == domain.LedgerAssetCash {
			continue
		}
		base := ReturnsPosition{
			AssetID: asset.ID, Symbol: asset.Symbol, Name: asset.Alias, Kind: asset.Kind,
			RiskType: domain.LedgerTradeRiskDefault,
			PriceScaled: st.lastPrice, PriceDate: st.lastDate,
			StaleDays: staleDays(st.lastDate, lastDate),
		}
		result.valueDate[asset.Symbol] = st.lastDate
		if len(st.members) == 0 {
			value := sharesValueCents(st.shares, st.lastPrice)
			base.SharesScaled, base.CostCents = st.shares, st.costCents
			base.ValueCents, base.PnLCents = value, value-st.costCents
			result.positions = append(result.positions, base)
			continue
		}
		// 成本按各成员份额占比分摊，余数留给最后一位，保证合计与聚合成本一致。
		keys := make([]string, 0, len(st.members))
		for key := range st.members {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		remainingShares, remainingCost := st.shares, st.costCents
		for _, key := range keys {
			holding := st.members[key]
			if holding.shares <= 0 {
				continue
			}
			cost := remainingCost
			if remainingShares > 0 && holding.shares < remainingShares {
				cost = remainingCost * holding.shares / remainingShares
			}
			remainingCost -= cost
			remainingShares -= holding.shares
			value := sharesValueCents(holding.shares, st.lastPrice)
			row := base
			row.MemberID, row.MemberName = holding.id, holding.name
			row.RiskType = holdingRiskType(holding)
			row.SharesScaled, row.CostCents = holding.shares, cost
			row.ValueCents, row.PnLCents = value, value-cost
			result.positions = append(result.positions, row)
		}
	}
	sort.Slice(result.positions, func(i, j int) bool {
		a, b := result.positions[i], result.positions[j]
		if a.ValueCents != b.ValueCents {
			return a.ValueCents > b.ValueCents
		}
		if a.Symbol != b.Symbol {
			return a.Symbol < b.Symbol
		}
		return a.MemberName < b.MemberName
	})

	for symbol, st := range state {
		if !st.traded || st.kind == domain.LedgerAssetCash || len(st.series) == 0 {
			continue
		}
		series := st.series
		// 已清仓的资产把曲线截到最后一个事件日，避免后面拖一条无意义的平线。
		if st.shares <= 0 && st.lastEvent >= 0 && st.lastEvent+1 < len(series) {
			series = series[:st.lastEvent+1]
		}
		name := st.name
		if name == "" {
			name = symbol
		}
		last := series[len(series)-1]
		item := AssetReturnsSeries{
			Symbol:                symbol,
			Name:                  name,
			Kind:                  st.kind,
			CumulativeReturnCents: last.CumulativeReturnCents,
			ValueCents:            last.ValueCents,
			TWR:                   assetTWR(series),
			Days:                  daysBetween(series[0].Date, last.Date) + 1,
			Series:                series,
		}
		item.MWR, item.Annualized = assetReturnsMetrics(series)
		result.assetSeries = append(result.assetSeries, item)
	}
	sort.Slice(result.assetSeries, func(i, j int) bool {
		return result.assetSeries[i].Symbol < result.assetSeries[j].Symbol
	})

	if len(result.points) >= 2 {
		twr := growth - 1
		result.twr = &twr
	}
	return result
}

// applyShareAdjustment 按比例调整持仓份额与成员归属，成本与现金不变；
// 最近可用价按反比换算，保证当日行情缺失时市值不因合并/拆分跳变。
func applyShareAdjustment(st *positionState, adjust ShareAdjustmentView) {
	if adjust.RatioFrom <= 0 || adjust.RatioTo <= 0 {
		return
	}
	if st.shares > 0 {
		st.shares = scaleByRatio(st.shares, adjust.RatioTo, adjust.RatioFrom)
	}
	if st.lastPrice > 0 {
		st.lastPrice = scaleByRatio(st.lastPrice, adjust.RatioFrom, adjust.RatioTo)
	}
	scaleMemberShares(st, adjust.RatioTo, adjust.RatioFrom)
	if st.shares <= 0 {
		st.shares, st.costCents = 0, 0
	}
}

// scaleByRatio 计算 value × numerator / denominator（正整数，四舍五入）。
func scaleByRatio(value, numerator, denominator int64) int64 {
	if value <= 0 || numerator <= 0 || denominator <= 0 {
		return 0
	}
	return (value*numerator + denominator/2) / denominator
}

// scaleMemberShares 按比例折算各成员份额，并把舍入尾差并入份额最大者，
// 保证各成员份额之和与聚合持仓一致。
func scaleMemberShares(st *positionState, numerator, denominator int64) {
	if len(st.members) == 0 || numerator <= 0 || denominator <= 0 {
		return
	}
	keys := make([]string, 0, len(st.members))
	for key := range st.members {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var sum, anchorOld int64
	anchor := ""
	for _, key := range keys {
		holding := st.members[key]
		if holding.shares <= 0 {
			continue
		}
		if holding.shares > anchorOld {
			anchorOld, anchor = holding.shares, key
		}
		holding.shares = scaleByRatio(holding.shares, numerator, denominator)
		scaleHoldingRiskShares(holding, numerator, denominator)
		sum += holding.shares
	}
	if diff := st.shares - sum; diff != 0 && anchor != "" {
		holding := st.members[anchor]
		holding.shares += diff
		if holding.shares < 0 {
			holding.shares = 0
		}
	}
	for _, holding := range st.members {
		reconcileHoldingRiskShares(holding)
	}
	for key, holding := range st.members {
		if holding.shares <= 0 {
			delete(st.members, key)
		}
	}
}

// signedFlow 外部流水的净投入方向：投入为正、转出为负。
func signedFlow(flow CashFlowView) int64 {
	if flow.Direction == domain.LedgerFlowIn {
		return flow.AmountCents
	}
	return -flow.AmountCents
}

// signedAdjust 现金调整方向：分红/票息/其他为流入，费用/税为流出。
func signedAdjust(adjust CashAdjustmentView) int64 {
	switch adjust.Kind {
	case domain.LedgerCashFee, domain.LedgerCashTax:
		return -adjust.AmountCents
	default:
		return adjust.AmountCents
	}
}

// memberBucketKey 把可空的成员 ID 映射为稳定的持仓归属键。
func memberBucketKey(id *uint64) string {
	if id == nil {
		return "none"
	}
	return "m:" + strconv.FormatUint(*id, 10)
}

// addMemberShares 记录买入带来的成员份额归属；成员 ID 为空时归入未归属。
func addMemberShares(st *positionState, memberID *uint64, memberName string, shares int64, risk string) {
	if shares <= 0 {
		return
	}
	if st.members == nil {
		st.members = make(map[string]*memberHolding)
	}
	key := memberBucketKey(memberID)
	holding := st.members[key]
	if holding == nil {
		var idCopy *uint64
		if memberID != nil {
			id := *memberID
			idCopy = &id
		}
		holding = &memberHolding{id: idCopy, riskShares: map[string]int64{}}
		st.members[key] = holding
	}
	holding.shares += shares
	if holding.riskShares == nil {
		holding.riskShares = map[string]int64{}
	}
	if !domain.LedgerTradeRiskValid(risk) {
		risk = domain.LedgerTradeRiskDefault
	}
	holding.riskShares[risk] += shares
	if memberName != "" {
		holding.name = memberName
	}
}

// reduceMemberShares 卖出时优先扣减卖出成员自己的份额，不足部分按成员键顺序补齐，
// 保证各成员份额之和始终等于聚合持仓。
func reduceMemberShares(st *positionState, memberID *uint64, shares int64, risk string) {
	if shares <= 0 || len(st.members) == 0 {
		return
	}
	remaining := shares
	if holding := st.members[memberBucketKey(memberID)]; holding != nil {
		take := holding.shares
		if take > remaining {
			take = remaining
		}
		holding.shares -= take
		reduceHoldingRiskShares(holding, take, risk)
		remaining -= take
	}
	if remaining > 0 {
		keys := make([]string, 0, len(st.members))
		for key := range st.members {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if remaining <= 0 {
				break
			}
			holding := st.members[key]
			take := holding.shares
			if take > remaining {
				take = remaining
			}
			holding.shares -= take
			reduceHoldingRiskShares(holding, take, risk)
			remaining -= take
		}
	}
	for key, holding := range st.members {
		if holding.shares <= 0 {
			delete(st.members, key)
		}
	}
}

// reduceHoldingRiskShares 按卖出交易类型优先扣减，保持各类型份额之和等于剩余份额。
func reduceHoldingRiskShares(holding *memberHolding, shares int64, risk string) {
	if shares <= 0 {
		return
	}
	if holding.riskShares == nil {
		holding.riskShares = map[string]int64{}
	}
	if !domain.LedgerTradeRiskValid(risk) {
		risk = domain.LedgerTradeRiskDefault
	}
	remaining := shares
	order := []string{risk, domain.LedgerTradeRiskLong, domain.LedgerTradeRiskStable}
	seen := map[string]bool{}
	for _, key := range order {
		if seen[key] || remaining <= 0 {
			continue
		}
		seen[key] = true
		take := holding.riskShares[key]
		if take > remaining {
			take = remaining
		}
		if take < 0 {
			take = 0
		}
		holding.riskShares[key] -= take
		remaining -= take
	}
	// 极端历史数据下若仍不足，从剩余类型里兜底扣减。
	for key, value := range holding.riskShares {
		if remaining <= 0 {
			break
		}
		if value <= 0 {
			continue
		}
		take := value
		if take > remaining {
			take = remaining
		}
		holding.riskShares[key] -= take
		remaining -= take
	}
}

// holdingRiskType 取该成员持仓中剩余份额更多的交易类型；相同取长期。
func holdingRiskType(holding *memberHolding) string {
	if holding == nil || holding.riskShares == nil {
		return domain.LedgerTradeRiskDefault
	}
	if holding.riskShares[domain.LedgerTradeRiskStable] > holding.riskShares[domain.LedgerTradeRiskLong] {
		return domain.LedgerRiskStable
	}
	return domain.LedgerTradeRiskLong
}

// scaleHoldingRiskShares 在份额合并/拆分时按同一比例折算交易类型份额。
func scaleHoldingRiskShares(holding *memberHolding, numerator, denominator int64) {
	if holding == nil || len(holding.riskShares) == 0 {
		return
	}
	for key, value := range holding.riskShares {
		holding.riskShares[key] = scaleByRatio(value, numerator, denominator)
	}
}

// reconcileHoldingRiskShares 把交易类型份额合计对齐到成员最新份额（尾差并入最大桶）。
func reconcileHoldingRiskShares(holding *memberHolding) {
	if holding == nil || holding.shares <= 0 {
		return
	}
	if holding.riskShares == nil {
		holding.riskShares = map[string]int64{}
	}
	var sum int64
	anchor := domain.LedgerTradeRiskDefault
	var anchorValue int64
	for key, value := range holding.riskShares {
		if value < 0 {
			value = 0
			holding.riskShares[key] = 0
		}
		sum += value
		if value > anchorValue || (value == anchorValue && key == domain.LedgerTradeRiskDefault) {
			anchor, anchorValue = key, value
		}
	}
	if anchorValue == 0 && sum == 0 {
		holding.riskShares[domain.LedgerTradeRiskDefault] = holding.shares
		return
	}
	if diff := holding.shares - sum; diff != 0 {
		holding.riskShares[anchor] += diff
		if holding.riskShares[anchor] < 0 {
			holding.riskShares[anchor] = 0
		}
	}
}

// assetTWR 按资产累计收益曲线的逐日盈亏计算时间加权收益率：
// 日收益 = (累计收益_t - 累计收益_{t-1}) / 市值_{t-1}，买卖与分红已体现在
// 累计收益中，不会因为资金进出抬高收益率。
func assetTWR(series []ReturnsPoint) *float64 {
	if len(series) < 2 {
		return nil
	}
	growth := 1.0
	for i := 1; i < len(series); i++ {
		prev := series[i-1].ValueCents
		if prev <= 0 || series[i].priceBasisSwitch {
			continue
		}
		pnl := series[i].CumulativeReturnCents - series[i-1].CumulativeReturnCents
		ratio := float64(pnl) / float64(prev)
		if ratio > -1 && ratio < 100 {
			growth *= 1 + ratio
		}
	}
	value := growth - 1
	return &value
}

// assetCashFlows 从累计收益曲线还原该资产的逐日净现金流：
// 资产净现金增加（卖出/分红）视为资金转出，减少（买入/费用）视为投入。
func assetCashFlows(series []ReturnsPoint) []CashFlowView {
	flows := make([]CashFlowView, 0, len(series))
	prevNet := int64(0)
	for _, point := range series {
		net := point.CumulativeReturnCents - point.ValueCents
		delta := net - prevNet
		prevNet = net
		switch {
		case delta < 0:
			flows = append(flows, CashFlowView{FlowDate: point.Date, Direction: domain.LedgerFlowIn, AmountCents: -delta})
		case delta > 0:
			flows = append(flows, CashFlowView{FlowDate: point.Date, Direction: domain.LedgerFlowOut, AmountCents: delta})
		}
	}
	return flows
}

// assetReturnsMetrics 用资产自身现金流求解 MWR 与年化收益率。
func assetReturnsMetrics(series []ReturnsPoint) (*float64, *float64) {
	if len(series) < 2 {
		return nil, nil
	}
	valuations := make([]ValuationView, 0, len(series))
	for _, point := range series {
		valuations = append(valuations, ValuationView{ValueDate: point.Date, ValueCents: point.ValueCents})
	}
	return computeReturnsMetrics(valuations, assetCashFlows(series))
}

// sharesValueCents 份额 × 价格 → 分（整数运算，四舍五入）。
func sharesValueCents(sharesScaled, priceScaled int64) int64 {
	if sharesScaled <= 0 || priceScaled <= 0 {
		return 0
	}
	return (sharesScaled*priceScaled + amountDivisor/2) / amountDivisor
}

// staleDays 行情日期距序列末日的工作日数（仅用于展示"数据截至"）。
func staleDays(quoteDate, lastDate string) int {
	if quoteDate == "" || lastDate == "" {
		return 0
	}
	from, err := time.Parse(ledgerDateLayout, quoteDate)
	if err != nil {
		return 0
	}
	to, err := time.Parse(ledgerDateLayout, lastDate)
	if err != nil {
		return 0
	}
	if !to.After(from) {
		return 0
	}
	days := 0
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		switch d.Weekday() {
		case time.Saturday, time.Sunday:
		default:
			days++
		}
	}
	return days
}
