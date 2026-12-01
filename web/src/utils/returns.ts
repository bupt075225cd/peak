// 收益页展示格式化（纯函数，便于单测）。
//
// 收益沿用中文财务习惯：正收益红、负收益绿；金额单位仍为「分」，
// 展示时统一走 money.ts，避免浮点误差。

import { formatCents } from './money'

/** 收益曲线 Y 轴：≥1 万元用「万」，否则用元（整数），避免轴标签过长。 */
export function formatWanAxis(cents: number): string {
  const value = Number.isFinite(cents) ? cents : 0
  if (Math.abs(value) >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}万`
  return String(Math.round(value / 100))
}

/** 带符号金额：+12,345.67 / -12,345.67。 */
export function formatSignedCents(cents: number): string {
  const value = Number.isFinite(cents) ? cents : 0
  if (value === 0) return formatCents(0)
  return `${value > 0 ? '+' : '-'}${formatCents(Math.abs(value))}`
}

/** 带符号百分比：0.5566 → +55.66%；null → —。 */
export function formatSignedPercent(ratio: number | null): string {
  if (ratio == null || !Number.isFinite(ratio)) return '—'
  const text = `${(Math.abs(ratio) * 100).toFixed(2)}%`
  if (ratio > 0) return `+${text}`
  if (ratio < 0) return `-${text}`
  return text
}

/** 涨跌色调：正数 up（红）、负数 down（绿）、0/空 flat。 */
export function toneOf(value: number | null): 'up' | 'down' | 'flat' {
  if (value == null || !Number.isFinite(value) || value === 0) return 'flat'
  return value > 0 ? 'up' : 'down'
}

/** 「2026-11-22」→「2026.11.22」。 */
export function formatDateDot(date: string): string {
  return date.split('-').join('.')
}

/** 业务日今天（本地时区，仅用于表单默认值）。 */
export function todayISODate(now: Date = new Date()): string {
  const year = now.getFullYear()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

// ── 数量与价格（1e4 定点）──────────────────────────────────
//
// 全链路数量/价格以 1e4 定点整数传输，避免浮点误差：
// 数量 1000000 = 100 股；价格 500000 = 50.0000 元。

/** 1e4 定点整数 → 展示字符串（去掉末尾 0）。 */
export function formatScaled(scaled: number): string {
  const value = Math.round(Number.isFinite(scaled) ? scaled : 0)
  const sign = value < 0 ? '-' : ''
  const abs = Math.abs(value)
  const whole = Math.floor(abs / 10000)
  const frac = String(abs % 10000).padStart(4, '0').replace(/0+$/, '')
  return `${sign}${whole}${frac ? `.${frac}` : ''}`
}

/** 解析最多 4 位小数的数量/价格；非法或负数返回 null。 */
export function parseScaled(raw: string): number | null {
  const text = raw.trim().replace(/,/g, '').replace(/，/g, '')
  if (!text) return null
  if (!/^\d+(\.\d{0,4})?$/.test(text)) return null
  const [wholePart, fracPart = ''] = text.split('.')
  const whole = Number(wholePart)
  if (!Number.isFinite(whole)) return null
  const scaled = whole * 10000 + Number(fracPart.padEnd(4, '0'))
  if (!Number.isSafeInteger(scaled) || scaled <= 0) return null
  return scaled
}

/** 该资产类别的最小数量步长（1e4 定点）：场外基金 0.01 份，其余 1 单位。 */
export function shareStep(kind: string): number {
  return kind === 'fund_otc' ? 100 : 10000
}

/** 数量单位文案。 */
export function shareUnit(kind: string): string {
  switch (kind) {
    case 'bond':
      return '张'
    case 'stock':
      return '股'
    case 'cash':
      return '元'
    default:
      return '份'
  }
}

/** 数量是否满足该类资产的精度要求。 */
export function sharesAligned(scaled: number, kind: string): boolean {
  return scaled > 0 && scaled % shareStep(kind) === 0
}
