import { describe, it, expect } from 'vitest'
import {
  buildHoldingComposition,
  classifyHolding,
  HOLDING_CATEGORIES,
  type HoldingCompositionInput,
} from './holdingsComposition'

describe('classifyHolding', () => {
  it('按资产类别直接映射股票、债券与现金', () => {
    expect(classifyHolding('stock', '易方达蓝筹精选混合')).toBe('stock')
    expect(classifyHolding('bond', '21 国债')).toBe('bond_fund')
    expect(classifyHolding('cash', '朝朝宝')).toBe('money_fund')
  })

  it('场外基金按全称关键词识别为货币、债券、混合与指数型', () => {
    expect(classifyHolding('fund_otc', '兴全天添益货币B')).toBe('money_fund')
    expect(classifyHolding('fund_otc', '易方达现金增利')).toBe('money_fund')
    expect(classifyHolding('fund_otc', '兴全稳泰债券A')).toBe('bond_fund')
    expect(classifyHolding('fund_otc', '天弘同利债券(LOF)E')).toBe('bond_fund')
    expect(classifyHolding('fund_otc', '易方达中债1-3年国开行债券指数A')).toBe('bond_fund')
    expect(classifyHolding('fund_otc', '易方达蓝筹精选混合')).toBe('mixed_fund')
    expect(classifyHolding('fund_otc', '兴全趋势投资灵活配置混合')).toBe('mixed_fund')
    expect(classifyHolding('fund_otc', '易方达沪深300ETF联接A')).toBe('index_fund')
    expect(classifyHolding('fund_otc', '大成中证红利指数A')).toBe('index_fund')
    expect(classifyHolding('fund_otc', '500ETF联接LOF')).toBe('index_fund')
  })

  it('未识别关键词时场内 ETF 归指数型，其余场外基金归混合型', () => {
    expect(classifyHolding('etf', '')).toBe('index_fund')
    expect(classifyHolding('etf', '沪深300')).toBe('index_fund')
    expect(classifyHolding('fund_otc', '')).toBe('mixed_fund')
    expect(classifyHolding('fund_otc', '某某成长')).toBe('mixed_fund')
  })
})

describe('buildHoldingComposition', () => {
  it('返回固定顺序的五类并按正市值聚合占比与持仓数', () => {
    const items: HoldingCompositionInput[] = [
      { kind: 'stock', name: '贵州茅台', valueCents: 500_000 },
      { kind: 'stock', name: '平安银行', valueCents: 0 },
      { kind: 'fund_otc', name: '易方达沪深300ETF联接A', valueCents: 300_000 },
      { kind: 'fund_otc', name: '兴全稳泰债券A', valueCents: 100_000 },
      { kind: 'fund_otc', name: '兴全天添益货币B', valueCents: 50_000 },
      { kind: 'fund_otc', name: '易方达蓝筹精选混合', valueCents: 50_000 },
    ]
    const slices = buildHoldingComposition(items)

    expect(slices.map((item) => item.key)).toEqual(HOLDING_CATEGORIES.map((item) => item.key))
    expect(slices.map((item) => item.label)).toEqual([
      '指数型基金',
      '债券型基金',
      '货币型基金',
      '混合型基金',
      '股票',
    ])
    expect(slices.map((item) => item.valueCents)).toEqual([300_000, 100_000, 50_000, 50_000, 500_000])
    expect(slices.map((item) => item.count)).toEqual([1, 1, 1, 1, 1])
    expect(slices.map((item) => item.ratio)).toEqual([0.3, 0.1, 0.05, 0.05, 0.5])
    expect(slices.reduce((sum, item) => sum + item.ratio, 0)).toBeCloseTo(1)
  })

  it('忽略负市值与非法数值，且仅统计正市值持仓数', () => {
    const slices = buildHoldingComposition([
      { kind: 'stock', name: '贵州茅台', valueCents: 200_000 },
      { kind: 'stock', name: '贵州茅台', valueCents: 100_000 },
      { kind: 'stock', name: '贵州茅台', valueCents: -50_000 },
      { kind: 'fund_otc', name: '兴全稳泰债券A', valueCents: Number.NaN },
    ])

    const stock = slices.find((item) => item.key === 'stock')
    const bond = slices.find((item) => item.key === 'bond_fund')
    expect(stock).toMatchObject({ valueCents: 300_000, ratio: 1, count: 2 })
    expect(bond).toMatchObject({ valueCents: 0, ratio: 0, count: 0 })
  })

  it('无持仓时五类均为零且比率为 0', () => {
    const slices = buildHoldingComposition([])
    expect(slices).toHaveLength(5)
    expect(slices.every((item) => item.valueCents === 0 && item.ratio === 0 && item.count === 0)).toBe(true)
  })
})
