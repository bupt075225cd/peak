import { describe, it, expect } from 'vitest'
import type { EChartsOption } from 'echarts'
import type { LedgerSnapshot } from '../../api/ledger'
import { MONEY_MASK } from '../../utils/money'
import {
  ASSET_TREND_CATEGORIES,
  buildAssetTrendOption,
  buildAssetTrendPoints,
  filterAssetTrendPoints,
  shiftPeriod,
} from './assetTrendChartOptions'

type TrendCategory = 'cash' | 'stable' | 'long' | 'other' | 'liability' | 'liquid' | 'investment' | 'fixed' | 'receivable'

function snapshot(period: string, breakdown: { category: TrendCategory; amount_cents: number }[], net = 0): LedgerSnapshot {
  const asset = breakdown
    .filter((row) => row.category !== 'liability')
    .reduce((sum, row) => sum + row.amount_cents, 0)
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
      snapshot('2026-02', [
        { category: 'cash', amount_cents: 1_000_000 },
        { category: 'fixed', amount_cents: 400_000 },
      ]),
      snapshot('2026-01', [
        { category: 'stable', amount_cents: 2_000_000 },
        { category: 'liability', amount_cents: 500_000 },
      ]),
    ])
    expect(points.map((point) => point.period)).toEqual(['2026-01', '2026-02'])
    expect(points[0].values).toEqual({
      cash: 0,
      stable: 2_000_000,
      long: 0,
      fixed: 0,
      other: 0,
      liability: 500_000,
    })
    expect(points[0].netAssetCents).toBe(1_500_000)
    expect(points[1].values.cash).toBe(1_000_000)
    expect(points[1].values.fixed).toBe(400_000)
  })

  it('旧版资产分类快照兼容：固定资产归入固定，其他分类归入其他', () => {
    const points = buildAssetTrendPoints([
      snapshot('2026-01', [
        { category: 'liquid', amount_cents: 1_000_000 },
        { category: 'fixed', amount_cents: 2_000_000 },
        { category: 'investment', amount_cents: 3_000_000 },
        { category: 'receivable', amount_cents: 4_000_000 },
        { category: 'liability', amount_cents: 500_000 },
      ]),
    ])
    expect(points[0].values.fixed).toBe(2_000_000)
    expect(points[0].values.other).toBe(8_000_000)
    expect(points[0].values.liability).toBe(500_000)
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
      snapshot('2025-07', [{ category: 'cash', amount_cents: 100 }]),
      snapshot('2026-01', [{ category: 'cash', amount_cents: 200 }]),
      snapshot('2026-06', [{ category: 'cash', amount_cents: 300 }]),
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
      { category: 'cash', amount_cents: 1_000_000 },
      { category: 'stable', amount_cents: 2_000_000 },
      { category: 'fixed', amount_cents: 400_000 },
      { category: 'liability', amount_cents: 500_000 },
    ]),
    snapshot('2026-02', [
      { category: 'cash', amount_cents: 1_200_000 },
      { category: 'stable', amount_cents: 2_000_000 },
      { category: 'fixed', amount_cents: 500_000 },
      { category: 'liability', amount_cents: 400_000 },
    ]),
  ])
  const allVisible = Object.fromEntries(ASSET_TREND_CATEGORIES.map((item) => [item.key, true])) as Record<
    (typeof ASSET_TREND_CATEGORIES)[number]['key'],
    boolean
  >

  it('全部口径按资产类型堆叠面积，负债为负值，且按勾选过滤', () => {
    const option = buildAssetTrendOption({ points, mode: 'all', visible: allVisible })
    const series = seriesOf(option)
    expect(series.map((item) => item.name)).toEqual(['活钱', '稳健', '长期', '固定', '其他', '负债'])
    expect(series[0].data).toEqual([1_000_000, 1_200_000])
    expect(series[0].stack).toBe('asset')
    expect(series[1].data).toEqual([2_000_000, 2_000_000])
    const fixed = series.find((item) => item.name === '固定')
    expect(fixed?.data).toEqual([400_000, 500_000])
    expect(fixed?.stack).toBe('asset')
    const liability = series.find((item) => item.name === '负债')
    expect(liability?.data).toEqual([-500_000, -400_000])
    expect(liability?.stack).toBe('liability')

    const filtered = buildAssetTrendOption({
      points,
      mode: 'all',
      visible: { ...allVisible, cash: false, liability: false },
    })
    expect(seriesOf(filtered).map((item) => item.name)).toEqual(['稳健', '长期', '固定', '其他'])
  })

  it('净资产口径只画一条净资产曲线', () => {
    const option = buildAssetTrendOption({ points, mode: 'net', visible: allVisible })
    const series = seriesOf(option)
    expect(series).toHaveLength(1)
    expect(series[0].name).toBe('净资产')
    expect(series[0].data).toEqual([2_900_000, 3_300_000])
  })

  it('隐藏金额时坐标轴与提示框替换为占位符', () => {
    const visibleOption = asShape(buildAssetTrendOption({ points, mode: 'all', visible: allVisible }))
    const hiddenOption = asShape(buildAssetTrendOption({ points, mode: 'all', visible: allVisible, hidden: true }))

    expect(visibleOption.yAxis.axisLabel.formatter(20_000_000)).toBe('20.0万')
    expect(hiddenOption.yAxis.axisLabel.formatter(20_000_000)).toBe(MONEY_MASK)

    const params = [
      { axisValue: '2026-01', seriesName: '活钱', value: 1_000_000, color: '#E58B8B' },
      { axisValue: '2026-01', seriesName: '负债', value: -500_000, color: '#B9B4C7' },
    ]
    expect(visibleOption.tooltip.formatter(params)).toContain('10,000.00')
    expect(visibleOption.tooltip.formatter(params)).toContain('5,000.00')
    expect(hiddenOption.tooltip.formatter(params)).toContain(MONEY_MASK)
    expect(hiddenOption.tooltip.formatter(params)).not.toContain('10,000.00')
    expect(hiddenOption.tooltip.formatter([])).toBe('')
  })
})
