import { dataURLToBlob, downloadBlob, watermarkDataURL } from './watermark'

export interface SaveChartImageOptions {
  chart: { toDataURL: () => string } | null
  filename: string
  /** 水印前的二次加工（例如收益图拼接摘要）。 */
  beforeWatermark?: (dataUrl: string) => Promise<string> | string
  /** 失败日志标签，例如「导出资产组成图失败」。 */
  logLabel: string
}

export const CHART_NOT_READY_MESSAGE = '图表尚未绘制完成，请稍后再试'
export const CHART_EXPORT_FAILED_MESSAGE = '导出图片失败，请稍后重试'

/**
 * 账本图表统一导出：取画布图 → 可选二次加工 → 叠加会话水印 → 触发下载。
 * 返回 null 表示成功；否则返回可直接展示给用户的中文错误文案。
 */
export async function saveChartImage({
  chart,
  filename,
  beforeWatermark,
  logLabel,
}: SaveChartImageOptions): Promise<string | null> {
  try {
    const dataUrl = chart?.toDataURL()
    if (!dataUrl) return CHART_NOT_READY_MESSAGE
    const prepared = beforeWatermark ? await beforeWatermark(dataUrl) : dataUrl
    const marked = await watermarkDataURL(prepared)
    downloadBlob(dataURLToBlob(marked), filename)
    return null
  } catch (err) {
    console.error(logLabel, err)
    return CHART_EXPORT_FAILED_MESSAGE
  }
}
