package service

import (
	"math"
	"sort"
	"time"

	"peak/libs/domain"
)

// 收益口径中的现金流向：投入记为负现金流，转出记为正现金流，
// 期末市值作为最后一笔正现金流。求解出的 R 是整个区间上的累计
// 资金加权收益率（而非年化值），年化再按 365 天复利换算。

// cashFlowPoint 带日期的现金流（金额单位元，符号已按投入/转出处理）。
type cashFlowPoint struct {
	date   time.Time
	amount float64
}

// computeReturnsMetrics 计算资金加权收益率与年化收益率。
//
// 数据不足（少于两条市值记录、区间为 0 天）或方程无解时返回 nil，
// 由前端展示占位符，而不是给出一个误导性的 0。
func computeReturnsMetrics(valuations []ValuationView, flows []CashFlowView) (*float64, *float64) {
	if len(valuations) < 2 {
		return nil, nil
	}
	first, err := time.Parse(ledgerDateLayout, valuations[0].ValueDate)
	if err != nil {
		return nil, nil
	}
	last, err := time.Parse(ledgerDateLayout, valuations[len(valuations)-1].ValueDate)
	if err != nil || !last.After(first) {
		return nil, nil
	}
	days := int(last.Sub(first).Hours()/24) + 1

	points := make([]cashFlowPoint, 0, len(flows)+2)
	var earliest time.Time
	for _, flow := range flows {
		at, err := time.Parse(ledgerDateLayout, flow.FlowDate)
		if err != nil || at.After(last) {
			continue
		}
		amount := float64(flow.AmountCents)
		if flow.Direction == domain.LedgerFlowIn {
			amount = -amount
		}
		points = append(points, cashFlowPoint{date: at, amount: amount})
		if earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
	}

	if len(points) == 0 {
		// 没有任何流水时退化为期初/期末的简单收益率。
		if valuations[0].ValueCents <= 0 {
			return nil, nil
		}
		ratio := float64(valuations[len(valuations)-1].ValueCents)/float64(valuations[0].ValueCents) - 1
		return &ratio, annualize(ratio, days)
	}

	// 首笔流水晚于首条市值记录：首条市值即期初本金，补一笔虚拟投入，
	// 否则求解会把期初本金漏掉，收益率被显著高估。
	if earliest.After(first) {
		points = append([]cashFlowPoint{{date: first, amount: -float64(valuations[0].ValueCents)}}, points...)
	}
	points = append(points, cashFlowPoint{date: last, amount: float64(valuations[len(valuations)-1].ValueCents)})

	var hasIn, hasOut bool
	for _, point := range points {
		if point.amount < 0 {
			hasIn = true
		}
		if point.amount > 0 {
			hasOut = true
		}
	}
	if !hasIn || !hasOut {
		return nil, nil
	}

	ratio, ok := solveIRR(points)
	if !ok {
		return nil, nil
	}
	return &ratio, annualize(ratio, days)
}

// annualize 把区间累计收益率换算为年化收益率。
func annualize(ratio float64, days int) *float64 {
	if days <= 0 || 1+ratio <= 0 {
		return nil
	}
	value := math.Pow(1+ratio, 365/float64(days)) - 1
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}

// solveIRR 求解归一化时间权重下的 IRR：
//
//	Σ cf_i / (1+r)^w_i = 0,  w_i = (t_i - t_0) / (t_last - t_0)
//
// 先做 Newton-Raphson（收敛快），失败后回退扫描 + 二分（稳健）。
func solveIRR(flows []cashFlowPoint) (float64, bool) {
	if len(flows) < 2 {
		return 0, false
	}
	sort.SliceStable(flows, func(i, j int) bool { return flows[i].date.Before(flows[j].date) })
	start := flows[0].date
	span := flows[len(flows)-1].date.Sub(start).Hours() / 24
	if span <= 0 {
		return 0, false
	}
	weight := func(at time.Time) float64 {
		return at.Sub(start).Hours() / 24 / span
	}

	npv := func(rate float64) (float64, bool) {
		base := 1 + rate
		if base <= 0 {
			return 0, false
		}
		sum := 0.0
		for _, flow := range flows {
			sum += flow.amount * math.Pow(base, -weight(flow.date))
		}
		if math.IsNaN(sum) || math.IsInf(sum, 0) {
			return 0, false
		}
		return sum, true
	}
	dnpv := func(rate float64) (float64, bool) {
		base := 1 + rate
		if base <= 0 {
			return 0, false
		}
		sum := 0.0
		for _, flow := range flows {
			w := weight(flow.date)
			sum += -w * flow.amount * math.Pow(base, -w-1)
		}
		if math.IsNaN(sum) || math.IsInf(sum, 0) {
			return 0, false
		}
		return sum, true
	}

	// Newton-Raphson
	rate := 0.1
	for i := 0; i < 100; i++ {
		value, ok := npv(rate)
		if !ok {
			break
		}
		if math.Abs(value) < 1e-9 {
			return rate, true
		}
		slope, ok := dnpv(rate)
		if !ok || slope == 0 {
			break
		}
		next := rate - value/slope
		if next <= -0.999999 || next > 10 {
			break
		}
		if math.Abs(next-rate) < 1e-10 {
			return next, true
		}
		rate = next
	}

	// 扫描符号变化区间，再二分收敛。
	const low, high, step = -0.9999, 10.0, 0.01
	left, right := low, low
	leftValue, okLeft := npv(left)
	if !okLeft {
		return 0, false
	}
	prevRate, prevValue := left, leftValue
	for x := low + step; x <= high; x += step {
		value, ok := npv(x)
		if !ok {
			// 跳过无法求值的点，但保留上一个有效点作为区间左端。
			continue
		}
		if prevValue == 0 {
			return prevRate, true
		}
		if prevValue*value <= 0 {
			left, right = prevRate, x
			leftValue = prevValue
			break
		}
		prevRate, prevValue = x, value
	}
	if left == right && leftValue != 0 {
		return 0, false
	}

	for i := 0; i < 200; i++ {
		mid := (left + right) / 2
		value, ok := npv(mid)
		if !ok {
			return 0, false
		}
		if math.Abs(value) < 1e-9 {
			return mid, true
		}
		if leftValue*value <= 0 {
			right = mid
		} else {
			left, leftValue = mid, value
		}
	}
	return (left + right) / 2, true
}
