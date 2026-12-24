<script setup lang="ts">
import { ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { Settings, X } from 'lucide-vue-next'
import DeletionDialog from './DeletionDialog.vue'
import LedgerConfirmDialog from './LedgerConfirmDialog.vue'
import LedgerPassphraseDialog from './LedgerPassphraseDialog.vue'
import LedgerPrivacyPanel from './LedgerPrivacyPanel.vue'
import ReauthDialog from './ReauthDialog.vue'
import { errorMessage, isEncryptedExportFile } from '../../api/ledger'
import { useLedgerPrivacyActions } from '../../composables/useLedgerPrivacyActions'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'imported'): void
  (e: 'purged'): void
}>()

const {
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
} = useLedgerPrivacyActions({
  onImported: () => emit('imported'),
  onPurged: () => {
    emit('close')
    emit('purged')
  },
})

const importFile = ref<File | null>(null)
// 导出入口令弹层：导出前设置口令；导入加密信封文件时输入口令。
const exportPassOpen = ref(false)
const importPassOpen = ref(false)
const pendingImportRaw = ref('')

watch(
  () => props.open,
  (open) => {
    importFile.value = null
    if (!open) return
    error.value = ''
    importError.value = ''
    importNotice.value = ''
    deletionError.value = ''
    deletionOpen.value = false
    reauthOpen.value = false
    exportPassOpen.value = false
    importPassOpen.value = false
    pendingImportRaw.value = ''
    void loadDeletion()
  },
  { immediate: true },
)

function readFileText(file: File): Promise<string> {
  if (typeof file.text === 'function') return file.text()
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result ?? ''))
    reader.onerror = () => reject(reader.error)
    reader.readAsText(file)
  })
}

function onImportFile(file: File): void {
  importError.value = ''
  importNotice.value = ''
  importFile.value = file
}

async function confirmImport(): Promise<void> {
  const file = importFile.value
  if (!file || importing.value) return
  importFile.value = null
  try {
    const raw = await readFileText(file)
    if (isEncryptedExportFile(raw)) {
      pendingImportRaw.value = raw
      importPassOpen.value = true
      return
    }
    // 历史明文导出文件直接恢复。
    await handleImport(raw, '', 'replace')
  } catch (err) {
    console.error('读取导入文件失败', err)
    importError.value = errorMessage(err, '读取导入文件失败')
  }
}

async function onImportPassphrase(passphrase: string): Promise<void> {
  importPassOpen.value = false
  const raw = pendingImportRaw.value
  pendingImportRaw.value = ''
  await handleImport(raw, passphrase, 'replace')
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <template v-if="open">
    <div
      class="fixed inset-0 z-50 flex items-center justify-center bg-ink/40 p-4 backdrop-blur-sm"
      data-test="settings-dialog"
      @click.self="emit('close')"
    >
      <div
        class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-slate-200/80 bg-white p-6 shadow-2xl animate-fade-up outline-none"
      ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
        <div class="flex items-start justify-between gap-3">
          <div class="flex items-center gap-2">
            <span class="flex h-9 w-9 items-center justify-center rounded-xl bg-ledger-mist text-ledger-ink">
              <Settings class="h-4 w-4" />
            </span>
            <div>
              <h2 class="text-base font-semibold text-ink">设置</h2>
              <p class="text-[11px] text-ink-faint">数据备份、恢复与账本注销</p>
            </div>
          </div>
          <button
            type="button"
            class="rounded-lg p-1.5 text-ink-faint transition-colors hover:bg-slate-100 cursor-pointer"
            aria-label="关闭设置"
            data-test="settings-close"
            @click="emit('close')"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <p
          v-if="error || importError"
          class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up"
          data-test="settings-error"
        >
          {{ error || importError }}
        </p>
        <p
          v-if="importNotice"
          class="mt-4 rounded-xl border border-emerald-100 bg-emerald-50 px-4 py-3 text-sm text-emerald-700"
          data-test="import-notice"
        >
          {{ importNotice }}
        </p>

        <LedgerPrivacyPanel
          class="mt-4"
          :deletion="deletion"
          :exporting="exporting"
          :importing="importing"
          @export="exportPassOpen = true"
          @import-file="onImportFile"
          @open-deletion="deletionOpen = true"
          @cancel-deletion="handleCancelDeletion"
        />
      </div>
    </div>

    <LedgerPassphraseDialog
      mode="export"
      :open="exportPassOpen"
      :busy="exporting"
      :error="error"
      @close="exportPassOpen = false"
      @confirm="(passphrase) => handleExport(passphrase)"
    />
    <LedgerPassphraseDialog
      mode="import"
      :open="importPassOpen"
      :busy="importing"
      :error="importError"
      @close="importPassOpen = false"
      @confirm="onImportPassphrase"
    />

    <LedgerConfirmDialog
      v-if="importFile"
      title="导入并恢复账本？"
      :message="`将使用「${importFile.name}」完整覆盖当前账本中的资产条目、成员、市值校准、资金流水、年度现金流（含自动生成标记）、家庭保单、投资组合资产、交易、期初现金、现金调整与全部历史快照。该操作不可撤销。`"
      confirm-text="确认导入"
      danger
      :busy="importing"
      :error="importError"
      @close="importFile = null"
      @confirm="confirmImport"
    />
    <DeletionDialog
      :open="deletionOpen"
      :deletion="deletion"
      :busy="deletionBusy"
      :error="deletionError"
      @close="deletionOpen = false"
      @request="handleDeletion"
      @cancel="handleCancelDeletion"
      @purge="handlePurgeNow"
    />
    <ReauthDialog :open="reauthOpen" :action="reauthAction" @close="reauthOpen = false" @success="onReauthSuccess" />
  </template>
</template>
