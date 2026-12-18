import type { EChartsOption } from 'echarts'
import type { LedgerSnapshot } from '../../api/ledger'
import { formatCents, MONEY_MASK } from '../../utils/money'
import { formatWanAxis } from '../../utils/returns'

export type AssetTrendCategory = 'cash' | 'stable' | 'long' | 'fixed' | 'other' | 'liability'
export type AssetTrendMode = 'all' | 'net'
export type AssetTrendRange = 'all' | '1y' | '6m'

export interface AssetTrendCategoryMeta {
  key: AssetTrendCategory
  label: string
  color: string
}

/** 按标记的资产类型分桶：活钱 / 稳健 / 长期 / 固定 / 其他（未标记）与负债。 */
export const ASSET_TREND_CATEGORIES: AssetTrendCategoryMeta[] = [
  { key: 'cash', label: '活钱', color: '#E58B8B' },
  { key: 'stable', label: '稳健', color: '#55B4D0' },
  { key: 'long', label: '长期', color: '#5B61AC' },
  { key: 'fixed', label: '固定', color: '#D6A35C' },
  { key: 'other', label: '其他', color: '#9DBCC4' },
  { key: 'liability', label: '负债', color: '#B9B4C7' },
]

const NET_COLOR = '#3E9E7E'
const ZERO_CATEGORIES: AssetTrendCategory[] = ['cash', 'stable', 'long', 'fixed', 'other', 'liability']
/** 旧版快照明细按资产分类记录，无法还原资产类型的分类归入「其他」保持总额口径一致。 */
const LEGACY_CATEGORIES = new Set(['liquid', 'investment', 'receivable'])

export interface AssetTrendPoint {
  /** 快照周期 YYYY-MM。 */
  period: string
  values: Record<AssetTrendCategory, number>
  totalAssetCents: number
  totalLiabilityCents: number
  netAssetCents: number
}

/** 把月度快照转成趋势点：按周期升序，缺失分类补 0。 */
export function buildAssetTrendPoints(snapshots: LedgerSnapshot[]): AssetTrendPoint[] {
  return [...snapshots]
    .sort((a, b) => a.period.localeCompare(b.period))
    .map((snapshot) => {
      const values = Object.fromEntries(ZERO_CATEGORIES.map((key) => [key, 0])) as Record<AssetTrendCategory, number>
      for (const row of snapshot.payload.breakdown ?? []) {
        if ((ZERO_CATEGORIES as string[]).includes(row.category)) {
          values[row.category as AssetTrendCategory] += row.amount_cents
        } else if (LEGACY_CATEGORIES.has(row.category)) {
          values.other += row.amount_cents
        }
      }
      return {
        period: snapshot.period,
        values,
        totalAssetCents: snapshot.payload.total_asset_cents,
        totalLiabilityCents: snapshot.payload.total_liability_cents,
        netAssetCents: snapshot.payload.net_asset_cents,
      }
    })
}

/** 月份平移：YYYY-MM + delta 月。 */
export function shiftPeriod(period: string, deltaMonths: number): string {
  const [yearText, monthText] = period.split('-')
  const year = Number(yearText)
  const month = Number(monthText)
  if (!Number.isFinite(year) || !Number.isFinite(month)) return period
  const total = year * 12 + (month - 1) + deltaMonths
  const shiftedYear = Math.floor(total / 12)
  const shiftedMonth = total - shiftedYear * 12 + 1
  return `${String(shiftedYear).padStart(4, '0')}-${String(shiftedMonth).padStart(2, '0')}`
}

/** 时间范围筛选：记账以来 / 近一年 / 近半年（以最新快照月为终点）。 */
export function filterAssetTrendPoints(points: AssetTrendPoint[], range: AssetTrendRange): AssetTrendPoint[] {
  if (range === 'all' || points.length === 0) return points
  const months = range === '1y' ? 12 : 6
  const latest = points[points.length - 1].period
  const start = shiftPeriod(latest, -(months - 1))
  return points.filter((point) => point.period >= start)
}

export interface AssetTrendOptionParams {
  points: AssetTrendPoint[]
  mode: AssetTrendMode
  /** 分类图例勾选状态；缺省视为显示。 */
  visible: Partial<Record<AssetTrendCategory, boolean>>
  hidden?: boolean
}

interface TooltipParam {
  axisValue?: string
  seriesName?: string
  value?: number | number[]
  color?: string
}

/**
 * 资产趋势图配置：
 * - 全部：按分类上方堆叠资产面积，负债以负值画在零轴下方；
 * - 净资产：单条净资产面积折线；
 * - 隐藏金额时保留曲线形状，只把坐标轴与提示框数字换成占位符。
 */
export function buildAssetTrendOption(params: AssetTrendOptionParams): EChartsOption {
  const { points, mode, visible, hidden = false } = params
  const periods = points.map((point) => point.period)
  const mask = (text: string) => (hidden ? MONEY_MASK : text)

  const series: Record<string, unknown>[] = []
  if (mode === 'net') {
    series.push({
      name: '净资产',
      type: 'line',
      smooth: false,
      symbol: 'none',
      showSymbol: points.length <= 1,
      symbolSize: 6,
      data: points.map((point) => point.netAssetCents),
      itemStyle: { color: NET_COLOR },
      lineStyle: { width: 2, color: NET_COLOR },
      areaStyle: { color: NET_COLOR, opacity: 0.18 },
    })
  } else {
    for (const meta of ASSET_TREND_CATEGORIES) {
      if (visible[meta.key] === false) continue
      const isLiability = meta.key === 'liability'
      series.push({
        name: meta.label,
        type: 'line',
        stack: isLiability ? 'liability' : 'asset',
        smooth: false,
        symbol: 'none',
        showSymbol: points.length <= 1,
        symbolSize: 6,
        data: points.map((point) => (isLiability ? -point.values.liability : point.values[meta.key])),
        itemStyle: { color: meta.color },
        lineStyle: isLiability
          ? { width: 1, color: '#94A3B8', type: 'dashed' }
          : { width: 0, color: meta.color },
        areaStyle: { color: meta.color, opacity: isLiability ? 0.4 : 0.62 },
      })
    }
  }

  return {
    backgroundColor: 'transparent',
    animation: false,
    grid: { left: 8, right: 16, top: 16, bottom: 8, containLabel: true },
    tooltip: {
      trigger: 'axis',
      backgroundColor: 'rgba(255,255,255,0.96)',
      borderColor: '#E2E8F0',
      textStyle: { color: '#0F172A', fontSize: 12 },
      formatter: (params: unknown) => {
        const list = (Array.isArray(params) ? params : [params]) as TooltipParam[]
        if (!list.length) return ''
        const period = list[0]?.axisValue ?? ''
        const rows = [`<div style="font-weight:600;margin-bottom:4px">${period}</div>`]
        for (const item of list) {
          const raw = Array.isArray(item.value) ? Number(item.value[1]) : Number(item.value)
          const value = Number.isFinite(raw) ? Math.abs(raw) : 0
          const color = item.color ?? '#64748B'
          const text = hidden ? MONEY_MASK : formatCents(value)
          rows.push(
            `<div><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${color};margin-right:6px"></span>${item.seriesName ?? ''} ${text}</div>`,
          )
        }
        return rows.join('')
      },
    },
    xAxis: {
      type: 'category',
      data: periods,
      boundaryGap: points.length <= 1,
      axisLine: { lineStyle: { color: '#E2E8F0' } },
      axisTick: { show: false },
      axisLabel: {
        color: '#94A3B8',
        fontSize: 11,
        interval: (index: number) => index === 0 || index === periods.length - 1,
      },
    },
    yAxis: {
      type: 'value',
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
    series,
  } as EChartsOption
}
