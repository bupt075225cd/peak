import { use } from 'echarts/core'
import { PieChart } from 'echarts/charts'
import { TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { EChartsOption } from 'echarts'
import { formatCents, formatPercent, share, MONEY_MASK } from '../../utils/money'
import type { HoldingCompositionSlice } from '../../utils/holdingsComposition'

// 持仓构成饼图按需注册，避免把整包 echarts 带进其它页面。
let registered = false

export function ensureHoldingsECharts(): void {
  if (registered) return
  use([PieChart, TooltipComponent, CanvasRenderer])
  registered = true
}

interface TooltipParams {
  name?: string
  value?: number
}

/**
 * 构建持仓构成环形图：
 * - 只画市值大于 0 的分类；
 * - 悬停提示展示分类、金额与占比；隐藏金额时只保留分类名；
 * - 扇区颜色由分类固定色决定，与图例一致。
 */
export function buildHoldingsPieOption(slices: HoldingCompositionSlice[], hidden = false): EChartsOption {
  const byLabel = new Map(slices.map((item) => [item.label, item] as const))
  const totalCents = slices.reduce((sum, item) => sum + Math.max(item.valueCents, 0), 0)
  const data = slices
    .filter((item) => item.valueCents > 0)
    .map((item) => ({
      name: item.label,
      value: item.valueCents,
      itemStyle: { color: item.color },
    }))

  return {
    backgroundColor: 'transparent',
    animationDuration: 400,
    tooltip: {
      trigger: 'item',
      backgroundColor: 'rgba(255,255,255,0.96)',
      borderColor: '#E2E8F0',
      textStyle: { color: '#0F172A', fontSize: 12 },
      formatter: (params: unknown) => {
        const item = (Array.isArray(params) ? params[0] : params) as TooltipParams | undefined
        const name = item?.name ?? ''
        if (hidden) return `<div style="font-weight:600">${name}</div>`
        const slice = byLabel.get(name)
        const value = typeof item?.value === 'number' ? item.value : (slice?.valueCents ?? 0)
        const ratio = slice ? share(slice.valueCents, totalCents) : share(value, totalCents)
        const amount = formatCents(value)
        const percent = formatPercent(ratio)
        return `<div style="font-weight:600;margin-bottom:4px">${name}</div>` +
          `<div>金额 ${amount} 元</div><div>占比 ${percent}</div>`
      },
    },
    series: [
      {
        type: 'pie',
        radius: ['62%', '86%'],
        center: ['50%', '50%'],
        avoidLabelOverlap: true,
        itemStyle: { borderColor: '#FFFFFF', borderWidth: 2, borderRadius: 4 },
        label: { show: false },
        labelLine: { show: false },
        emphasis: {
          scaleSize: 4,
          itemStyle: { shadowBlur: 10, shadowColor: 'rgba(15,23,42,0.18)' },
        },
        data,
      },
    ],
  }
}

/** 隐藏金额时用于中心总值等展示。 */
export function maskHoldingAmount(text: string, hidden: boolean): string {
  return hidden ? MONEY_MASK : text
}
