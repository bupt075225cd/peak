import { describe, it, expect } from 'vitest'
import type { EChartsOption } from 'echarts'
import type { LedgerCategory, LedgerSnapshot } from '../../api/ledger'
import { MONEY_MASK } from '../../utils/money'
import {
  ASSET_TREND_CATEGORIES,
  buildAssetTrendOption,
  buildAssetTrendPoints,
  filterAssetTrendPoints,
  shiftPeriod,
} from './assetTrendChartOptions'

function snapshot(period: string, breakdown: { category: LedgerCategory; amount_cents: number }[], net = 0): LedgerSnapshot {
  const asset = breakdown.filter((row) => row.category !== 'liability').reduce((sum, row) => sum + row.amount_cents, 0)
  const liability = breakdown.find((row) => row.category === 'liability')?.amount_cents ?? 0
  return {
    period,
    payload: {
      total_asset_cents: asset,
      total_liability_cents: liability,
      net_asset_cents: net || asset - liability,
      breakdown: breakdown.map((row) => ({ label: row.category, count: 1, ...row })),
    },
    updated_at: `${period}-28T00:00:00Z`,
  }
}

interface SeriesShape {
  name: string
  data: number[]
  stack?: string
}

function seriesOf(option: EChartsOption): SeriesShape[] {
  return option.series as unknown as SeriesShape[]
}

function asShape(option: EChartsOption) {
  return option as unknown as {
    yAxis: { axisLabel: { formatter: (value: number) => string } }
    tooltip: { formatter: (params: unknown) => string }
  }
}

describe('buildAssetTrendPoints', () => {
  it('按周期升序排列，缺失分类补 0', () => {
    const points = buildAssetTrendPoints([
      snapshot('2026-02', [{ category: 'liquid', amount_cents: 1_000_000 }]),
      snapshot('2026-01', [
        { category: 'fixed', amount_cents: 2_000_000 },
        { category: 'liability', amount_cents: 500_000 },
      ]),
    ])
    expect(points.map((point) => point.period)).toEqual(['2026-01', '2026-02'])
    expect(points[0].values).toEqual({
      liquid: 0,
      investment: 0,
      fixed: 2_000_000,
      receivable: 0,
      liability: 500_000,
    })
    expect(points[0].netAssetCents).toBe(1_500_000)
    expect(points[1].values.liquid).toBe(1_000_000)
  })
})

describe('filterAssetTrendPoints', () => {
  it('月份平移跨年正确', () => {
    expect(shiftPeriod('2026-01', -1)).toBe('2025-12')
    expect(shiftPeriod('2025-12', 1)).toBe('2026-01')
    expect(shiftPeriod('2026-03', -2)).toBe('2026-01')
    expect(shiftPeriod('bad', -1)).toBe('bad')
  })

  it('按记账以来 / 近一年 / 近半年裁剪', () => {
    const points = buildAssetTrendPoints([
      snapshot('2025-07', [{ category: 'liquid', amount_cents: 100 }]),
      snapshot('2026-01', [{ category: 'liquid', amount_cents: 200 }]),
      snapshot('2026-06', [{ category: 'liquid', amount_cents: 300 }]),
    ])
    expect(filterAssetTrendPoints(points, 'all')).toHaveLength(3)
    expect(filterAssetTrendPoints(points, '1y').map((point) => point.period)).toEqual(['2025-07', '2026-01', '2026-06'])
    expect(filterAssetTrendPoints(points, '6m').map((point) => point.period)).toEqual(['2026-01', '2026-06'])
    expect(filterAssetTrendPoints([], '6m')).toEqual([])
  })
})

describe('buildAssetTrendOption', () => {
  const points = buildAssetTrendPoints([
    snapshot('2026-01', [
      { category: 'liquid', amount_cents: 1_000_000 },
      { category: 'fixed', amount_cents: 2_000_000 },
      { category: 'liability', amount_cents: 500_000 },
    ]),
    snapshot('2026-02', [
      { category: 'liquid', amount_cents: 1_200_000 },
      { category: 'fixed', amount_cents: 2_000_000 },
      { category: 'liability', amount_cents: 400_000 },
    ]),
  ])
  const allVisible = Object.fromEntries(ASSET_TREND_CATEGORIES.map((item) => [item.key, true])) as Record<
    (typeof ASSET_TREND_CATEGORIES)[number]['key'],
    boolean
  >

  it('全部口径按分类堆叠资产面积，负债为负值，且按勾选过滤', () => {
    const option = buildAssetTrendOption({ points, mode: 'all', visible: allVisible })
    const series = seriesOf(option)
    expect(series.map((item) => item.name)).toEqual(['流动资金', '投资理财', '固定资产', '应收款', '负债'])
    expect(series[0].data).toEqual([1_000_000, 1_200_000])
    expect(series[0].stack).toBe('asset')
    expect(series[2].data).toEqual([2_000_000, 2_000_000])
    const liability = series.find((item) => item.name === '负债')
    expect(liability?.data).toEqual([-500_000, -400_000])
    expect(liability?.stack).toBe('liability')

    const filtered = buildAssetTrendOption({
      points,
      mode: 'all',
      visible: { ...allVisible, liquid: false, liability: false },
    })
    expect(seriesOf(filtered).map((item) => item.name)).toEqual(['投资理财', '固定资产', '应收款'])
  })

  it('净资产口径只画一条净资产曲线', () => {
    const option = buildAssetTrendOption({ points, mode: 'net', visible: allVisible })
    const series = seriesOf(option)
    expect(series).toHaveLength(1)
    expect(series[0].name).toBe('净资产')
    expect(series[0].data).toEqual([2_500_000, 2_800_000])
  })

  it('隐藏金额时坐标轴与提示框替换为占位符', () => {
    const visibleOption = asShape(buildAssetTrendOption({ points, mode: 'all', visible: allVisible }))
    const hiddenOption = asShape(buildAssetTrendOption({ points, mode: 'all', visible: allVisible, hidden: true }))

    expect(visibleOption.yAxis.axisLabel.formatter(20_000_000)).toBe('20.0万')
    expect(hiddenOption.yAxis.axisLabel.formatter(20_000_000)).toBe(MONEY_MASK)

    const params = [
      { axisValue: '2026-01', seriesName: '流动资金', value: 1_000_000, color: '#E9A66B' },
      { axisValue: '2026-01', seriesName: '负债', value: -500_000, color: '#B9B4C7' },
    ]
    expect(visibleOption.tooltip.formatter(params)).toContain('10,000.00')
    expect(visibleOption.tooltip.formatter(params)).toContain('5,000.00')
    expect(hiddenOption.tooltip.formatter(params)).toContain(MONEY_MASK)
    expect(hiddenOption.tooltip.formatter(params)).not.toContain('10,000.00')
    expect(hiddenOption.tooltip.formatter([])).toBe('')
  })
})
