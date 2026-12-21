import { describe, it, expect, vi, beforeEach } from 'vitest'

const watermarkDataURL = vi.fn()
const downloadBlob = vi.fn()
const dataURLToBlob = vi.fn()

vi.mock('./watermark', () => ({
  watermarkDataURL: (...args: unknown[]) => watermarkDataURL(...args),
  downloadBlob: (...args: unknown[]) => downloadBlob(...args),
  dataURLToBlob: (...args: unknown[]) => dataURLToBlob(...args),
}))

import {
  CHART_EXPORT_FAILED_MESSAGE,
  CHART_NOT_READY_MESSAGE,
  saveChartImage,
} from './chartDownload'

describe('图表导出', () => {
  beforeEach(() => {
    watermarkDataURL.mockReset()
    downloadBlob.mockReset()
    dataURLToBlob.mockReset()
  })

  it('图表未就绪时返回提示且不下载', async () => {
    const message = await saveChartImage({ chart: null, filename: 'a.png', logLabel: '导出失败' })
    expect(message).toBe(CHART_NOT_READY_MESSAGE)
    expect(watermarkDataURL).not.toHaveBeenCalled()
    expect(downloadBlob).not.toHaveBeenCalled()
  })

  it('依次加工、加水印并触发下载', async () => {
    const chart = { toDataURL: () => 'data:image/png;base64,AA==' }
    const blob = new Blob(['x'], { type: 'image/png' })
    watermarkDataURL.mockResolvedValue('data:image/png;base64,MARKED')
    dataURLToBlob.mockReturnValue(blob)

    const message = await saveChartImage({
      chart,
      filename: 'ledger.png',
      logLabel: '导出失败',
      beforeWatermark: (dataUrl) => `${dataUrl}#prepared`,
    })

    expect(message).toBeNull()
    expect(watermarkDataURL).toHaveBeenCalledWith('data:image/png;base64,AA==#prepared')
    expect(dataURLToBlob).toHaveBeenCalledWith('data:image/png;base64,MARKED')
    expect(downloadBlob).toHaveBeenCalledWith(blob, 'ledger.png')
  })

  it('加水印抛错时记录日志并返回失败文案', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    watermarkDataURL.mockRejectedValue(new Error('canvas broken'))

    const message = await saveChartImage({
      chart: { toDataURL: () => 'data:image/png;base64,AA==' },
      filename: 'ledger.png',
      logLabel: '导出资产组成图失败',
    })

    expect(message).toBe(CHART_EXPORT_FAILED_MESSAGE)
    expect(errorSpy).toHaveBeenCalledWith('导出资产组成图失败', expect.any(Error))
    expect(downloadBlob).not.toHaveBeenCalled()
    errorSpy.mockRestore()
  })
})
