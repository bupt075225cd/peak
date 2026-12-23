import { use } from 'echarts/core'
import { LineChart, ScatterChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { EChartsOption } from 'echarts'
import type { FlowDirection, ReturnsFlowMark, ReturnsPoint } from '../../api/ledger'
import { formatWanAxis, formatSignedCents } from '../../utils/returns'
import { MONEY_MASK } from '../../utils/money'

// 收益图按需注册，避免把整包 echarts 带进其它页面。
let registered = false

export function ensureReturnsECharts(): void {
  if (registered) return
  use([LineChart, ScatterChart, GridComponent, TooltipComponent, CanvasRenderer])
  registered = true
}

/** 与参考稿一致的配色：累计收益蓝线、投入红点、转出绿点。 */
export const RETURNS_COLORS = {
  line: '#2E7BE6',
  inflow: '#D95C4A',
  outflow: '#3E9E7E',
} as const

interface TooltipItem {
  axisValue?: string
  dataIndex?: number
}

/**
 * 构建收益曲线：
 * - 蓝色折线为累计收益（市值 - 净投入）；
 * - 红/绿散点落在资金投入/转出的日期上，纵坐标取当日累计收益；
 * - 隐藏金额时保留曲线形状，只把坐标轴与提示框数字替换为占位符。
 */
export function buildReturnsChartOption(
  series: ReturnsPoint[],
  flows: ReturnsFlowMark[],
  hidden = false,
): EChartsOption {
  // 类别轴用「估值日 ∪ 流水日」，保证流水点也能落在轴上。
  const dates: string[] = []
  const seen = new Set<string>()
  const pushDate = (date: string) => {
    if (seen.has(date)) return
    seen.add(date)
    dates.push(date)
  }
  for (const point of series) pushDate(point.date)
  for (const flow of flows) pushDate(flow.date)
  dates.sort()

  const indexOf = new Map(dates.map((date, index) => [date, index] as const))
  const lineValues: (number | null)[] = new Array(dates.length).fill(null)
  for (const point of series) {
    const index = indexOf.get(point.date)
    if (index !== undefined) lineValues[index] = point.cumulative_return_cents
  }

  const inflowMarks: [number, number][] = []
  const outflowMarks: [number, number][] = []
  const marksByIndex = new Map<number, FlowDirection[]>()
  for (const flow of flows) {
    const index = indexOf.get(flow.date)
    if (index === undefined) continue
    if (flow.direction === 'in') inflowMarks.push([index, flow.cumulative_return_cents])
    else outflowMarks.push([index, flow.cumulative_return_cents])
    const list = marksByIndex.get(index) ?? []
    list.push(flow.direction)
    marksByIndex.set(index, list)
  }

  const values = series.map((point) => point.cumulative_return_cents)
  let min = Math.min(...values)
  let max = Math.max(...values)
  if (!Number.isFinite(min) || !Number.isFinite(max)) {
    min = 0
    max = 0
  }
  if (min === max) {
    min -= 1
    max += 1
  }
  const padding = (max - min) * 0.08
  const mask = (text: string) => (hidden ? MONEY_MASK : text)

  return {
    backgroundColor: 'transparent',
    animationDuration: 400,
    grid: { left: 14, right: 18, top: 18, bottom: 10, containLabel: true },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'line', lineStyle: { color: '#CBD5E1' } },
      backgroundColor: 'rgba(255,255,255,0.96)',
      borderColor: '#E2E8F0',
      textStyle: { color: '#0F172A', fontSize: 12 },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? (params as TooltipItem[]) : [params as TooltipItem]
        const first = list[0]
        // 散点 series 的 dataIndex 是自身点序号而非轴序号，优先用 axisValue 反查。
        let index = typeof first?.axisValue === 'string' ? dates.indexOf(first.axisValue) : -1
        if (index < 0 && first?.dataIndex != null) index = first.dataIndex
        if (index < 0 || index >= dates.length) return ''
        const rows = [`<div style="font-weight:600;margin-bottom:4px">${dates[index] ?? ''}</div>`]
        const value = lineValues[index]
        if (value != null) rows.push(`<div>累计收益 ${mask(formatSignedCents(value))}</div>`)
        for (const direction of marksByIndex.get(index) ?? []) {
          const label = direction === 'in' ? '资金投入' : '资金转出'
          const color = direction === 'in' ? RETURNS_COLORS.inflow : RETURNS_COLORS.outflow
          rows.push(`<div style="color:${color}">${label}</div>`)
        }
        return rows.join('')
      },
    },
    xAxis: {
      type: 'category',
      data: dates,
      boundaryGap: false,
      axisLine: { lineStyle: { color: '#E2E8F0' } },
      axisTick: { show: false },
      axisLabel: {
        color: '#94A3B8',
        fontSize: 11,
        interval: (index: number) => index === 0 || index === dates.length - 1,
        // 首尾日期贴边对齐，避免末端标签居中时被图表右边界裁剪。
        alignMinLabel: 'left',
        alignMaxLabel: 'right',
        formatter: (value: string) => value.replace(/-/g, '.'),
      },
    },
    yAxis: {
      type: 'value',
      min: min - padding,
      max: max + padding,
      splitNumber: 4,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        color: '#94A3B8',
        fontSize: 11,
        formatter: (value: number) => mask(formatWanAxis(value)),
      },
      splitLine: { lineStyle: { color: '#EFF2F6' } },
    },
    series: [
      {
        name: '累计收益',
        type: 'line',
        data: lineValues,
        // 只有一条估值时折线无法成线，用圆点保证可见。
        showSymbol: series.length <= 1,
        symbolSize: 6,
        smooth: false,
        connectNulls: true,
        lineStyle: { width: 2, color: RETURNS_COLORS.line },
        itemStyle: { color: RETURNS_COLORS.line },
        emphasis: { disabled: true },
        z: 3,
      },
      {
        name: '资金投入',
        type: 'scatter',
        data: inflowMarks,
        symbolSize: 7,
        itemStyle: { color: RETURNS_COLORS.inflow },
        z: 4,
      },
      {
        name: '资金转出',
        type: 'scatter',
        data: outflowMarks,
        symbolSize: 7,
        itemStyle: { color: RETURNS_COLORS.outflow },
        z: 4,
      },
    ],
  }
}
