// 年度现金流图导出：把顶部四项指标摘要与桑基图合成一张图片，
// 使下载结果包含页面上的预估收入、预估支出、结余率与财务自由度。
import { formatCashflowAmount, formatPercent, MONEY_MASK } from './money'
import { loadImage } from './watermark'

export interface CashflowImageData {
  year: string
  incomeCents: number
  expenseCents: number
  balanceRate: number | null
  financialFreedom: number | null
  hidden: boolean
}

interface Metric {
  label: string
  value: string
  color: string
}

const FONT_FAMILY = '"PingFang SC", "Microsoft YaHei", system-ui, sans-serif'

const font = (weight: number, size: number) => `${weight} ${size}px ${FONT_FAMILY}`

function rateText(value: number | null): string {
  return value === null ? '—' : formatPercent(value)
}

function metricsOf(data: CashflowImageData): Metric[] {
  return [
    {
      label: '预估收入',
      value: data.hidden ? MONEY_MASK : formatCashflowAmount(data.incomeCents),
      color: '#3E9E7E',
    },
    {
      label: '预估支出',
      value: data.hidden ? MONEY_MASK : formatCashflowAmount(data.expenseCents),
      color: '#D95C4A',
    },
    {
      label: '结余率',
      value: data.hidden ? '••' : rateText(data.balanceRate),
      color: '#1E2A44',
    },
    {
      label: '财务自由度',
      value: data.hidden ? '••' : rateText(data.financialFreedom),
      color: '#1E2A44',
    },
  ]
}

/**
 * 把桑基图 dataURL 与年度指标摘要合成为一张 PNG dataURL。
 *
 * 顶部绘制年度标题与四张指标卡片，下方拼接桑基图；
 * 画布不可用时退回原始图表，避免下载整体失败。
 */
export async function composeCashflowImage(chartDataURL: string, data: CashflowImageData): Promise<string> {
  const image = await loadImage(chartDataURL)
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d')
  if (!ctx) return chartDataURL

  const scale = image.width / 1000
  const pad = Math.round(32 * scale)
  const gap = Math.round(14 * scale)
  const titleSize = Math.round(20 * scale)
  const labelSize = Math.round(12 * scale)
  const valueSize = Math.round(21 * scale)
  const boxHeight = Math.round(76 * scale)
  const headerHeight = pad + titleSize + Math.round(18 * scale) + boxHeight + pad

  canvas.width = image.width
  canvas.height = headerHeight + image.height
  ctx.fillStyle = '#F7F8FA'
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  ctx.fillStyle = '#FFFFFF'
  ctx.fillRect(0, headerHeight, canvas.width, image.height)
  ctx.textAlign = 'left'
  ctx.textBaseline = 'alphabetic'

  let y = pad + titleSize
  ctx.fillStyle = '#1E2A44'
  ctx.font = font(600, titleSize)
  ctx.fillText(`${data.year} 年度现金流`, pad, y)

  y += Math.round(18 * scale)
  const boxWidth = Math.floor((image.width - pad * 2 - gap * 3) / 4)
  const inner = Math.round(14 * scale)
  for (const [index, item] of metricsOf(data).entries()) {
    const x = pad + index * (boxWidth + gap)
    ctx.fillStyle = '#FFFFFF'
    ctx.fillRect(x, y, boxWidth, boxHeight)
    ctx.fillStyle = '#64748B'
    ctx.font = font(400, labelSize)
    ctx.fillText(item.label, x + inner, y + Math.round(24 * scale), boxWidth - inner * 2)
    ctx.fillStyle = item.color
    ctx.font = font(600, valueSize)
    ctx.fillText(item.value, x + inner, y + Math.round(56 * scale), boxWidth - inner * 2)
  }

  ctx.drawImage(image, 0, headerHeight)
  return canvas.toDataURL('image/png')
}
