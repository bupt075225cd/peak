import { describe, it, expect } from 'vitest'
import { buildHoldingsPieOption, maskHoldingAmount } from './holdingsChartOptions'
import {
  buildHoldingComposition,
  HOLDING_CATEGORIES,
  type HoldingCompositionSlice,
} from '../../utils/holdingsComposition'

const slices: HoldingCompositionSlice[] = buildHoldingComposition([
  { kind: 'stock', name: '贵州茅台', valueCents: 500_000 },
  { kind: 'fund_otc', name: '易方达沪深300ETF联接A', valueCents: 300_000 },
  { kind: 'fund_otc', name: '兴全稳泰债券A', valueCents: 200_000 },
])

describe('buildHoldingsPieOption', () => {
  it('只绘制正市值分类，颜色与固定分类配色一致', () => {
    const option = buildHoldingsPieOption(slices) as any
    const series = option.series[0]
    expect(series.type).toBe('pie')
    expect(series.radius).toEqual(['62%', '86%'])
    expect(series.data).toEqual([
      { name: '指数型基金', value: 300_000, itemStyle: { color: HOLDING_CATEGORIES[0].color } },
      { name: '债券型基金', value: 200_000, itemStyle: { color: HOLDING_CATEGORIES[1].color } },
      { name: '股票', value: 500_000, itemStyle: { color: HOLDING_CATEGORIES[4].color } },
    ])
    expect(series.label.show).toBe(false)
    expect(series.labelLine.show).toBe(false)
  })

  it('提示框展示分类、金额与占比', () => {
    const option = buildHoldingsPieOption(slices) as any
    const tip = option.tooltip.formatter({ name: '股票', value: 500_000 })
    expect(tip).toContain('股票')
    expect(tip).toContain('金额 5,000.00 元')
    expect(tip).toContain('占比 50.00%')
  })

  it('隐藏金额时提示框只保留分类名称', () => {
    const option = buildHoldingsPieOption(slices, true) as any
    const tip = option.tooltip.formatter([{ name: '指数型基金', value: 300_000 }])
    expect(tip).toContain('指数型基金')
    expect(tip).not.toContain('金额')
    expect(tip).not.toContain('占比')
    expect(tip).not.toContain('3,000.00')
  })

  it('空数据时系列数据为空数组', () => {
    const option = buildHoldingsPieOption(buildHoldingComposition([])) as any
    expect(option.series[0].data).toEqual([])
  })
})

describe('maskHoldingAmount', () => {
  it('按隐私开关返回原文或占位符', () => {
    expect(maskHoldingAmount('5,000.00', false)).toBe('5,000.00')
    expect(maskHoldingAmount('5,000.00', true)).toBe('••••••')
  })
})
