import { describe, it, expect } from 'vitest'
import {
  formatDateDot,
  formatSignedCents,
  formatSignedPercent,
  formatWanAxis,
  todayISODate,
  toneOf,
} from './returns'

describe('收益格式化', () => {
  it('坐标轴金额：≥1 万元用万，否则用元', () => {
    expect(formatWanAxis(0)).toBe('0')
    expect(formatWanAxis(9_999_00)).toBe('9999')
    expect(formatWanAxis(19_000_00)).toBe('1.9万')
    expect(formatWanAxis(-1_633_000_00)).toBe('-163.3万')
    expect(formatWanAxis(Number.NaN)).toBe('0')
  })

  it('带符号金额与百分比', () => {
    expect(formatSignedCents(0)).toBe('0.00')
    expect(formatSignedCents(2_734_716_18)).toBe('+2,734,716.18')
    expect(formatSignedCents(-100_00)).toBe('-100.00')
    expect(formatSignedPercent(0.5566)).toBe('+55.66%')
    expect(formatSignedPercent(-0.0123)).toBe('-1.23%')
    expect(formatSignedPercent(0)).toBe('0.00%')
    expect(formatSignedPercent(null)).toBe('—')
    expect(formatSignedPercent(Number.NaN)).toBe('—')
  })

  it('涨跌色调与日期格式', () => {
    expect(toneOf(1)).toBe('up')
    expect(toneOf(-1)).toBe('down')
    expect(toneOf(0)).toBe('flat')
    expect(toneOf(null)).toBe('flat')
    expect(formatDateDot('2026-11-22')).toBe('2026.11.22')
  })

  it('业务日默认值按本地时区补零', () => {
    expect(todayISODate(new Date(2026, 0, 5))).toBe('2026-01-05')
  })
})
