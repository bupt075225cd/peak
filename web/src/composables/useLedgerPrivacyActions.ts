import { ref } from 'vue'
import {
  cancelDeletion,
  errorMessage,
  exportLedger,
  getDeletion,
  importLedger,
  isReauthRequired,
  purgeNow,
  requestDeletion,
  type LedgerDeletion,
  type LedgerImportMode,
} from '../api/ledger'
import { downloadBlob } from '../utils/watermark'

interface PrivacyActionOptions {
  /** 导入成功后刷新页面数据（条目、成员与汇总）。 */
  onImported?: () => Promise<void> | void
  /** 强制立即注销成功后关闭设置并刷新当前账本页面。 */
  onPurged?: () => Promise<void> | void
}

/**
 * 账本高风险动作编排：导出（可携带权）、导入恢复、注销申请/撤销，以及重认证后的自动重试。
 *
 * 导出、导入与注销都要求 5 分钟内的新鲜令牌；服务端返回 428 时抛出，这里统一弹出
 * 重认证弹层，验证成功后重放原动作，避免每个页面各写一套。
 */
export function useLedgerPrivacyActions(options: PrivacyActionOptions = {}) {
  const exporting = ref(false)
  const importing = ref(false)
  const importError = ref('')
  const importNotice = ref('')
  const deletion = ref<LedgerDeletion | null>(null)
  const deletionOpen = ref(false)
  const deletionBusy = ref(false)
  const deletionError = ref('')
  const error = ref('')

  const reauthOpen = ref(false)
  const reauthAction = ref('')
  const pendingAction = ref<(() => Promise<void>) | null>(null)

  async function loadDeletion(): Promise<void> {
    try {
      deletion.value = await getDeletion()
    } catch (err) {
      // 注销状态属辅助信息，失败不阻塞明细页。
      console.error('加载注销状态失败', err)
    }
  }

  function requireReauth(action: string, retry: () => Promise<void>): void {
    reauthAction.value = action
    pendingAction.value = retry
    reauthOpen.value = true
  }

  async function onReauthSuccess(): Promise<void> {
    reauthOpen.value = false
    const retry = pendingAction.value
    pendingAction.value = null
    if (retry) await retry()
  }

  async function handleExport(passphrase: string): Promise<void> {
    if (exporting.value) return
    exporting.value = true
    error.value = ''
    try {
      const { blob, filename } = await exportLedger(passphrase)
      downloadBlob(blob, filename)
    } catch (err) {
      if (isReauthRequired(err)) {
        requireReauth('导出全部数据', () => handleExport(passphrase))
        return
      }
      console.error('导出账本失败', err)
      error.value = errorMessage(err, '导出失败，请稍后重试')
    } finally {
      exporting.value = false
    }
  }

  async function handleImport(raw: string, passphrase: string, mode: LedgerImportMode = 'replace'): Promise<void> {
    if (importing.value) return
    importing.value = true
    importError.value = ''
    importNotice.value = ''
    try {
      const result = await importLedger(raw, passphrase, mode)
      importNotice.value =
        `已恢复 ${result.items} 条资产记录、${result.members} 位成员、${result.snapshots} 条快照、` +
        `${result.portfolio_assets ?? 0} 只投资资产、${result.trades ?? 0} 笔交易、` +
        `${result.cash_adjustments ?? 0} 条现金调整与 ${result.cashflow_items} 个现金流预算项`
      await options.onImported?.()
    } catch (err) {
      if (isReauthRequired(err)) {
        requireReauth('导入恢复账本', () => handleImport(raw, passphrase, mode))
        return
      }
      console.error('导入账本失败', err)
      importError.value = errorMessage(err, '导入失败，请确认文件为账本导出 JSON')
    } finally {
      importing.value = false
    }
  }

  async function handleDeletion(): Promise<void> {
    deletionBusy.value = true
    deletionError.value = ''
    try {
      deletion.value = await requestDeletion()
      deletionOpen.value = false
    } catch (err) {
      if (isReauthRequired(err)) {
        deletionOpen.value = false
        requireReauth('注销账本', handleDeletion)
        return
      }
      deletionError.value = errorMessage(err, '提交注销申请失败')
    } finally {
      deletionBusy.value = false
    }
  }

  async function handlePurgeNow(): Promise<void> {
    if (deletionBusy.value) return
    deletionBusy.value = true
    deletionError.value = ''
    try {
      await purgeNow()
      deletion.value = { status: 'none', requested_at: null, execute_after: null, days_left: 0 }
      deletionOpen.value = false
      await options.onPurged?.()
    } catch (err) {
      if (isReauthRequired(err)) {
        deletionOpen.value = false
        requireReauth('强制立即注销账本', handlePurgeNow)
        return
      }
      console.error('立即注销账本失败', err)
      deletionError.value = errorMessage(err, '立即注销失败，请稍后重试')
    } finally {
      deletionBusy.value = false
    }
  }

  async function handleCancelDeletion(): Promise<void> {
    deletionBusy.value = true
    deletionError.value = ''
    try {
      deletion.value = await cancelDeletion()
      deletionOpen.value = false
    } catch (err) {
      deletionError.value = errorMessage(err, '撤销失败，请稍后重试')
    } finally {
      deletionBusy.value = false
    }
  }

  return {
    exporting,
    importing,
    importError,
    importNotice,
    deletion,
    deletionOpen,
    deletionBusy,
    deletionError,
    error,
    reauthOpen,
    reauthAction,
    loadDeletion,
    handleExport,
    handleImport,
    handleDeletion,
    handleCancelDeletion,
    handlePurgeNow,
    onReauthSuccess,
  }
}
