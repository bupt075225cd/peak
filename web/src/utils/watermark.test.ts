import { describe, it, expect, vi, afterEach } from 'vitest'
import { dataURLToBlob, downloadBlob, watermarkDataURL } from './watermark'

afterEach(() => {
  vi.restoreAllMocks()
})

describe('downloadBlob', () => {
  it('创建临时链接并触发点击后清理', () => {
    vi.useFakeTimers()
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const createObjectURL = vi.fn(() => 'blob:mock')
    const revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, configurable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, configurable: true })

    downloadBlob(new Blob(['x'], { type: 'image/png' }), '组成.png')

    expect(createObjectURL).toHaveBeenCalled()
    expect(click).toHaveBeenCalled()
    expect(document.querySelectorAll('a[download="组成.png"]')).toHaveLength(0)

    vi.advanceTimersByTime(1000)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:mock')
    vi.useRealTimers()
  })
})

describe('watermarkDataURL', () => {
  class FakeImage {
    width = 800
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
        toDataURL: () => 'data:image/png;base64,MARKED',
      }
    }) as typeof document.createElement)
  }

  it('在右下角绘制固定水印并返回新的 dataURL', async () => {
    vi.stubGlobal('Image', FakeImage)
    const ctx = {
      drawImage: vi.fn(),
      measureText: () => ({ width: 120 }),
      fillRect: vi.fn(),
      fillText: vi.fn(),
    }
    stubCanvas(ctx)

    const result = await watermarkDataURL('data:image/png;base64,QQ==')

    expect(result).toBe('data:image/png;base64,MARKED')
    expect(ctx.drawImage).toHaveBeenCalled()
    expect(ctx.fillText).toHaveBeenCalledWith('家庭记帐本', expect.any(Number), expect.any(Number))
    vi.unstubAllGlobals()
  })

  it('画布不可用时原样返回', async () => {
    vi.stubGlobal('Image', FakeImage)
    stubCanvas(null)
    await expect(watermarkDataURL('data:image/png;base64,QQ==')).resolves.toBe('data:image/png;base64,QQ==')
    vi.unstubAllGlobals()
  })
})

describe('dataURLToBlob', () => {
  it('解析 base64 载荷与 MIME', () => {
    const blob = dataURLToBlob('data:image/png;base64,QQ==')
    expect(blob.type).toBe('image/png')
    expect(blob.size).toBe(1)
  })

  it('缺少 MIME 时回退 image/png', () => {
    expect(dataURLToBlob('data:,QQ==').type).toBe('image/png')
  })
})
