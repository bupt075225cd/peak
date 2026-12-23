import { describe, it, expect } from 'vitest'
import { buildReturnsChartOption, RETURNS_COLORS } from './returnsChartOptions'
import type { ReturnsFlowMark, ReturnsPoint } from '../../api/ledger'

const series: ReturnsPoint[] = [
  { date: '2020-01-01', value_cents: 100_00, cumulative_return_cents: 100_00 },
  { date: '2021-01-01', value_cents: 200_00, cumulative_return_cents: 300_00 },
]
const flows: ReturnsFlowMark[] = [
  { date: '2020-07-01', direction: 'in', cumulative_return_cents: 150_00 },
  { date: '2021-01-01', direction: 'out', cumulative_return_cents: 300_00 },
]

describe('buildReturnsChartOption', () => {
  it('按估值日与流水日的并集构建类别轴，折线在流水日留空并由 connectNulls 连接', () => {
    const option = buildReturnsChartOption(series, flows, false) as any
    const axis = option.xAxis
    expect(axis.data).toEqual(['2020-01-01', '2020-07-01', '2021-01-01'])
    expect(axis.axisLabel.interval(0, '')).toBe(true)
    expect(axis.axisLabel.interval(1, '')).toBe(false)
    expect(axis.axisLabel.interval(2, '')).toBe(true)
    expect(axis.axisLabel.alignMinLabel).toBe('left')
    expect(axis.axisLabel.alignMaxLabel).toBe('right')
    expect(axis.axisLabel.formatter('2020-01-01')).toBe('2020.01.01')

    const [line, inflow, outflow] = option.series
    expect(line.type).toBe('line')
    expect(line.data).toEqual([100_00, null, 300_00])
    expect(line.connectNulls).toBe(true)
    expect(line.lineStyle.color).toBe(RETURNS_COLORS.line)

    expect(inflow.data).toEqual([[1, 150_00]])
    expect(outflow.data).toEqual([[2, 300_00]])
  })

  it('隐藏金额时保留曲线形状，只脱敏坐标轴与提示框数字', () => {
    const option = buildReturnsChartOption(series, flows, true) as any
    expect(option.series[0].data).toEqual([100_00, null, 300_00])
    expect(option.yAxis.axisLabel.formatter(300_00)).toBe('••••••')

    const tip = option.tooltip.formatter([{ dataIndex: 2 }])
    expect(tip).toContain('2021-01-01')
    expect(tip).toContain('••••••')
    expect(tip).toContain('资金转出')
  })

  it('提示框展示日期、累计收益与当日资金方向', () => {
    const option = buildReturnsChartOption(series, flows, false) as any
    const tip = option.tooltip.formatter([{ dataIndex: 0 }])
    expect(tip).toContain('2020-01-01')
    expect(tip).toContain('累计收益 +100.00')
    // 无流水的日期不显示方向行；有流水的日期显示对应标签。
    expect(tip).not.toContain('资金投入')
    expect(option.tooltip.formatter([{ dataIndex: 1 }])).toContain('资金投入')
    // 散点 series 的 dataIndex 不可靠，axisValue 必须能正确反查。
    expect(option.tooltip.formatter([{ axisValue: '2020-07-01', dataIndex: 0 }])).toBe(
      option.tooltip.formatter([{ dataIndex: 1 }]),
    )
    expect(option.tooltip.formatter([])).toBe('')
  })

  it('空数据不产生 NaN 轴范围', () => {
    const option = buildReturnsChartOption([], [], false) as any
    expect(option.xAxis.data).toEqual([])
    expect(Number.isFinite(option.yAxis.min)).toBe(true)
    expect(Number.isFinite(option.yAxis.max)).toBe(true)
    expect(option.series[0].data).toEqual([])
  })
})
