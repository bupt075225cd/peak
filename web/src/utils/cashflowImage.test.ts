import { describe, it, expect, vi, afterEach } from 'vitest'
import { composeCashflowImage, type CashflowImageData } from './cashflowImage'

class FakeImage {
  width = 1000
  height = 460
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  set src(_value: string) {
    queueMicrotask(() => this.onload?.())
  }
}

function stubCanvas(context: unknown) {
  const original = document.createElement.bind(document)
  vi.spyOn(document, 'createElement').mockImplementation(((tag: string) => {
    if (tag !== 'canvas') return original(tag)
    return {
      width: 0,
      height: 0,
      getContext: () => context,
      toDataURL: () => 'data:image/png;base64,COMPOSED',
    }
  }) as typeof document.createElement)
}

const data: CashflowImageData = {
  year: '2026',
  incomeCents: 6_000_000,
  expenseCents: 5_500_000,
  balanceRate: 0.0833,
  financialFreedom: 0.6,
  hidden: false,
}

function newContext() {
  return {
    fillRect: vi.fn(),
    fillText: vi.fn(),
    drawImage: vi.fn(),
  }
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('composeCashflowImage', () => {
  it('在桑基图上方绘制年度标题与四项指标', async () => {
    vi.stubGlobal('Image', FakeImage)
    const ctx = newContext()
    stubCanvas(ctx)

    const result = await composeCashflowImage('data:image/png;base64,QQ==', data)

    expect(result).toBe('data:image/png;base64,COMPOSED')
    expect(ctx.drawImage).toHaveBeenCalledWith(expect.any(FakeImage), 0, expect.any(Number))
    const texts = ctx.fillText.mock.calls.map((call) => call[0])
    expect(texts).toContain('2026 年度现金流')
    expect(texts).toContain('收入')
    expect(texts).toContain('支出')
    expect(texts).not.toContain('预估收入')
    expect(texts).not.toContain('预估支出')
    expect(texts).toContain('60,000.00元')
    expect(texts).toContain('55,000.00元')
    expect(texts).toContain('8.33%')
    expect(texts).toContain('60.00%')
  })

  it('隐藏态只绘制掩码，不泄露金额与比率', async () => {
    vi.stubGlobal('Image', FakeImage)
    const ctx = newContext()
    stubCanvas(ctx)

    await composeCashflowImage('data:image/png;base64,QQ==', { ...data, hidden: true })

    const texts = ctx.fillText.mock.calls.map((call) => call[0])
    expect(texts).toContain('••••••')
    expect(texts.join(' ')).not.toContain('60,000.00元')
    expect(texts.join(' ')).not.toContain('8.33%')
  })

  it('画布不可用时退回原始图表', async () => {
    vi.stubGlobal('Image', FakeImage)
    stubCanvas(null)
    await expect(composeCashflowImage('data:image/png;base64,QQ==', data)).resolves.toBe(
      'data:image/png;base64,QQ==',
    )
  })
})
