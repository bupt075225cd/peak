// 收益图导出：把顶部指标摘要与收益曲线合成一张图片，
// 使下载结果包含页面上的资产金额与收益指标，而不只是曲线本身。
import { formatCents, MONEY_MASK } from './money'
import { formatSignedCents, formatSignedPercent, toneOf } from './returns'
import { loadImage } from './watermark'

export interface ReturnsImageData {
  assetCents: number
  cumulativeReturnCents: number
  mwr: number | null
  twr: number | null
  annualized: number | null
  hidden: boolean
  /** 当前曲线范围，例如「全部资产累计收益」或「贵州茅台 累计收益」。 */
  scopeLabel?: string
}

type Tone = 'up' | 'down' | 'flat'

const TONE_COLOR: Record<Tone, string> = {
  up: '#D95C4A',
  down: '#3E9E7E',
  flat: '#1E2A44',
}

const FONT_FAMILY = '"PingFang SC", "Microsoft YaHei", system-ui, sans-serif'

const font = (weight: number, size: number) => `${weight} ${size}px ${FONT_FAMILY}`

interface Metric {
  label: string
  value: string
  tone: Tone
}

function metricsOf(data: ReturnsImageData): Metric[] {
  const mask = data.hidden
  return [
    {
      label: '累计收益',
      value: mask ? MONEY_MASK : formatSignedCents(data.cumulativeReturnCents),
      tone: mask ? 'flat' : toneOf(data.cumulativeReturnCents),
    },
    {
      label: '时间加权收益率',
      value: mask && data.twr != null ? MONEY_MASK : formatSignedPercent(data.twr ?? null),
      tone: mask ? 'flat' : toneOf(data.twr ?? null),
    },
    {
      label: '资金加权收益率',
      value: mask && data.mwr != null ? MONEY_MASK : formatSignedPercent(data.mwr),
      tone: mask ? 'flat' : toneOf(data.mwr),
    },
    {
      label: '年化收益率',
      value: mask && data.annualized != null ? MONEY_MASK : formatSignedPercent(data.annualized),
      tone: mask ? 'flat' : toneOf(data.annualized),
    },
  ]
}

/**
 * 把图表 dataURL 与指标摘要合成为一张 PNG dataURL。
 *
 * 顶部按页面比例绘制标题、资产金额与四个指标卡片，下方拼接收益曲线；
 * 画布不可用或图片加载失败时退回原始图表，避免下载整体失败。
 */
export async function composeReturnsImage(chartDataURL: string, data: ReturnsImageData): Promise<string> {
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
  const assetSize = Math.round(44 * scale)
  const boxHeight = Math.round(76 * scale)
  const headerHeight =
    pad + titleSize + Math.round(18 * scale) + labelSize + Math.round(8 * scale) +
    assetSize + Math.round(24 * scale) + boxHeight + pad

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
  ctx.fillText('投资收益', pad, y)

  // 曲线范围放在标题右侧，导出图也能看出当前是全部资产还是单资产。
  if (data.scopeLabel) {
    ctx.textAlign = 'right'
    ctx.fillStyle = '#64748B'
    ctx.font = font(400, labelSize)
    ctx.fillText(data.scopeLabel, canvas.width - pad, y, image.width / 2)
    ctx.textAlign = 'left'
  }

  y += Math.round(18 * scale) + labelSize
  ctx.fillStyle = '#64748B'
  ctx.font = font(400, labelSize)
  ctx.fillText('资产金额（元）', pad, y)

  y += Math.round(8 * scale) + assetSize
  ctx.fillStyle = '#1E2A44'
  ctx.font = font(600, assetSize)
  ctx.fillText(data.hidden ? MONEY_MASK : formatCents(data.assetCents), pad, y, image.width - pad * 2)

  y += Math.round(24 * scale)
  const boxWidth = Math.floor((image.width - pad * 2 - gap * 3) / 4)
  const inner = Math.round(14 * scale)
  for (const [index, item] of metricsOf(data).entries()) {
    const x = pad + index * (boxWidth + gap)
    ctx.fillStyle = 'rgba(255,255,255,0.78)'
    ctx.fillRect(x, y, boxWidth, boxHeight)
    ctx.fillStyle = '#64748B'
    ctx.font = font(400, labelSize)
    ctx.fillText(item.label, x + inner, y + Math.round(24 * scale), boxWidth - inner * 2)
    ctx.fillStyle = TONE_COLOR[item.tone]
    ctx.font = font(600, valueSize)
    ctx.fillText(item.value, x + inner, y + Math.round(56 * scale), boxWidth - inner * 2)
  }

  ctx.drawImage(image, 0, headerHeight)
  return canvas.toDataURL('image/png')
}
