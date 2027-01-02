import { afterEach, describe, expect, it, vi } from 'vitest'

describe('账本图表按需注册', () => {
  afterEach(() => {
    vi.doUnmock('echarts/core')
    vi.doUnmock('echarts/features')
    vi.resetModules()
  })

  it('显式注册 LabelLayout，避免生产构建摇树后桑基指标方框偏移失效', async () => {
    const use = vi.fn()
    const labelLayout = (): void => {}
    vi.resetModules()
    vi.doMock('echarts/core', () => ({ use }))
    vi.doMock('echarts/features', () => ({ LabelLayout: labelLayout }))
    const { ensureLedgerECharts } = await import('./ledgerChartOptions')
    ensureLedgerECharts()
    expect(use).toHaveBeenCalledTimes(1)
    const registered = use.mock.calls[0][0] as unknown[]
    expect(registered).toContain(labelLayout)
  })
})
