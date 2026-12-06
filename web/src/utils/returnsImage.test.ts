import { describe, it, expect, vi, afterEach } from 'vitest'
import { composeReturnsImage, type ReturnsImageData } from './returnsImage'

class FakeImage {
  width = 1000
  height = 400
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

const data: ReturnsImageData = {
  assetCents: 782_405_131,
  cumulativeReturnCents: 273_471_618,
  mwr: 0.5566,
  twr: 0.4123,
  annualized: 0.0498,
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

describe('composeReturnsImage', () => {
  it('在图表上方绘制资产金额与四项收益指标', async () => {
    vi.stubGlobal('Image', FakeImage)
    const ctx = newContext()
    stubCanvas(ctx)

    const result = await composeReturnsImage('data:image/png;base64,QQ==', data)

    expect(result).toBe('data:image/png;base64,COMPOSED')
    expect(ctx.drawImage).toHaveBeenCalledWith(expect.any(FakeImage), 0, expect.any(Number))
    const texts = ctx.fillText.mock.calls.map((call) => call[0])
    expect(texts).toContain('投资收益')
    expect(texts).toContain('7,824,051.31')
    expect(texts).toContain('+2,734,716.18')
    expect(texts).toContain('+41.23%')
    expect(texts).toContain('+55.66%')
    expect(texts).toContain('+4.98%')
  })

  it('隐藏态只绘制掩码，不泄露金额与收益率', async () => {
    vi.stubGlobal('Image', FakeImage)
    const ctx = newContext()
    stubCanvas(ctx)

    await composeReturnsImage('data:image/png;base64,QQ==', { ...data, hidden: true })

    const texts = ctx.fillText.mock.calls.map((call) => call[0])
    expect(texts).toContain('••••••')
    expect(texts.join(' ')).not.toContain('7,824,051.31')
    expect(texts.join(' ')).not.toContain('41.23%')
  })

  it('绘制当前曲线范围标签', async () => {
    vi.stubGlobal('Image', FakeImage)
    const ctx = newContext()
    stubCanvas(ctx)

    await composeReturnsImage('data:image/png;base64,QQ==', { ...data, scopeLabel: '贵州茅台 累计收益' })

    const texts = ctx.fillText.mock.calls.map((call) => call[0])
    expect(texts).toContain('贵州茅台 累计收益')
  })

  it('画布不可用时退回原始图表', async () => {
    vi.stubGlobal('Image', FakeImage)
    stubCanvas(null)
    await expect(composeReturnsImage('data:image/png;base64,QQ==', data)).resolves.toBe(
      'data:image/png;base64,QQ==',
    )
  })
})
