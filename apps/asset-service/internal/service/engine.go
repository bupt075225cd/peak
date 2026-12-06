package service

import (
	"sort"
	"time"

	"peak/libs/domain"
)

// ReturnsPosition 期末持仓明细。
type ReturnsPosition struct {
	AssetID      uint64 `json:"asset_id"`
	Symbol       string `json:"symbol"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	SharesScaled int64  `json:"shares_scaled"`
	CostCents    int64  `json:"cost_cents"`
	PriceScaled  int64  `json:"price_scaled"`
	PriceDate    string `json:"price_date"`
	ValueCents   int64  `json:"value_cents"`
	PnLCents     int64  `json:"pnl_cents"`
	StaleDays    int    `json:"stale_days"`
}

// AssetReturnsSeries 单个资产的累计收益曲线。
//
// Series 的 ValueCents 为该资产当日持仓市值，CumulativeReturnCents 为该资产
// 自首次交易以来的累计收益（未实现 + 已实现 + 分红/费用），不包含组合层面的
// 外部出入金与手工校准。
type AssetReturnsSeries struct {
	Symbol                string         `json:"symbol"`
	Name                  string         `json:"name"`
	Kind                  string         `json:"kind"`
	CumulativeReturnCents int64          `json:"cumulative_return_cents"`
	Series                []ReturnsPoint `json:"series"`
}

// portfolioData 估值引擎的输入（全部为解密后的视图）。
type portfolioData struct {
	assets    []AssetView
	trades    []TradeView
	flows     []CashFlowView
	adjusts   []CashAdjustmentView
	opening   CashAccountView
	overrides map[string]ValuationView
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

// positionState 单标的持仓、成本与累计收益曲线。
type positionState struct {
	name      string
	kind      string
	shares    int64
	costCents int64
	lastPrice int64
	lastDate  string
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
//   - 现金 = 期初 + 入金 - 出金 - 买入金额 - 费用 + 卖出金额 - 费用 + 分红/票息 - 费用/税；
//   - 市值 = Σ(份额 × 最近交易日价格) + 现金，价格缺失时回退到最近成交价；
//   - 累计收益额 = 市值 - 外部净投入（与原有口径一致）；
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
	if data.opening.OpeningDate != "" && data.opening.OpeningDate <= dates[0] {
		cash = data.opening.OpeningCents
	}
	var netInvested int64
	var growth float64 = 1
	started := false

	tradeIdx, flowIdx, adjustIdx := 0, 0, 0
	quoteIdx := make(map[string]int, len(quotes))

	for _, date := range dates {
		if data.opening.OpeningDate == date {
			cash = data.opening.OpeningCents
		}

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
				st.lastPrice, st.lastDate = trade.PriceScaled, trade.TradeDate
				st.traded = true
				touched[trade.Symbol] = true
				continue
			}
			cash += trade.AmountCents - trade.FeeCents
			st.netCashCents += trade.AmountCents - trade.FeeCents
			if st.shares > 0 {
				reduce := st.costCents * trade.SharesScaled / st.shares
				st.costCents -= reduce
				st.shares -= trade.SharesScaled
			}
			if st.shares <= 0 {
				st.shares, st.costCents = 0, 0
			}
			st.traded = true
			touched[trade.Symbol] = true
		}

		// 推进各标的的取价指针到不晚于当日的最近报价。
		valueCents := cash
		for symbol, st := range state {
			points := quotes[symbol]
			idx := quoteIdx[symbol]
			for idx < len(points) && points[idx].date <= date {
				st.lastPrice, st.lastDate = points[idx].price, points[idx].date
				idx++
			}
			quoteIdx[symbol] = idx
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
				})
				if touched[symbol] {
					st.lastEvent = len(st.series) - 1
				}
			}
		}
		if override, ok := data.overrides[date]; ok {
			valueCents = override.ValueCents
		}

		if started && len(result.points) > 0 {
			previous := result.points[len(result.points)-1].ValueCents
			if previous > 0 {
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
	for _, asset := range data.assets {
		st := state[asset.Symbol]
		if st == nil || st.shares <= 0 || st.kind == domain.LedgerAssetCash {
			continue
		}
		value := sharesValueCents(st.shares, st.lastPrice)
		result.positions = append(result.positions, ReturnsPosition{
			AssetID: asset.ID, Symbol: asset.Symbol, Name: asset.Alias, Kind: asset.Kind,
			SharesScaled: st.shares, CostCents: st.costCents,
			PriceScaled: st.lastPrice, PriceDate: st.lastDate,
			ValueCents: value, PnLCents: value - st.costCents,
			StaleDays: staleDays(st.lastDate, result.points[len(result.points)-1].Date),
		})
		result.valueDate[asset.Symbol] = st.lastDate
	}
	sort.Slice(result.positions, func(i, j int) bool {
		return result.positions[i].ValueCents > result.positions[j].ValueCents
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
		result.assetSeries = append(result.assetSeries, AssetReturnsSeries{
			Symbol:                symbol,
			Name:                  name,
			Kind:                  st.kind,
			CumulativeReturnCents: series[len(series)-1].CumulativeReturnCents,
			Series:                series,
		})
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
