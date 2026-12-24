<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { KeyRound } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    /** export = 设置导出口令（双输入 + 丢失不可解密警告）；import = 输入已有口令解密。 */
    mode: 'export' | 'import'
    open: boolean
    busy?: boolean
    error?: string
  }>(),
  { busy: false, error: '' },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'confirm', passphrase: string): void
}>()

const passphrase = ref('')
const confirmPassphrase = ref('')

watch(
  () => props.open,
  (open) => {
    if (!open) return
    passphrase.value = ''
    confirmPassphrase.value = ''
  },
)

const isExport = computed(() => props.mode === 'export')
const minLen = 8
const tooShort = computed(() => passphrase.value.length > 0 && passphrase.value.length < minLen)
const mismatch = computed(() => isExport.value && confirmPassphrase.value.length > 0 && confirmPassphrase.value !== passphrase.value)
const canConfirm = computed(() => !props.busy && passphrase.value.length >= minLen && (!isExport.value || confirmPassphrase.value === passphrase.value))

function confirm(): void {
  if (!canConfirm.value) return
  emit('confirm', passphrase.value)
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-ink/40 p-4 backdrop-blur-sm"
    data-test="passphrase-dialog"
    @click.self="emit('close')"
  >
    <div
      class="w-full max-w-sm rounded-2xl border border-slate-200/80 bg-white p-6 shadow-2xl animate-fade-up outline-none"
      ref="panelRef"
      role="dialog"
      aria-modal="true"
      tabindex="-1"
    >
      <div class="flex items-center gap-2">
        <span class="flex h-9 w-9 items-center justify-center rounded-xl bg-ledger-mist text-ledger-ink">
          <KeyRound class="h-4 w-4" />
        </span>
        <h2 class="text-base font-semibold text-ink">
          {{ isExport ? '设置导出口令' : '输入导出口令' }}
        </h2>
      </div>
      <p class="mt-3 text-xs leading-relaxed text-ink-soft">
        {{
          isExport
            ? '导出文件将使用口令加密后下载，文件在电脑、网盘或备份中均为密文。口令不会上传保存：丢失后将无法解密导出文件，请务必牢记。'
            : '该导出文件已加密，请输入导出时设置的口令以解密并恢复。'
        }}
      </p>
      <label class="mt-4 block">
        <span class="text-xs text-ink-soft">口令（至少 {{ minLen }} 个字符）</span>
        <input
          v-model="passphrase"
          type="password"
          autocomplete="new-password"
          class="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm text-ink outline-none transition-colors focus:border-ledger-ink/40"
          :data-test="isExport ? 'export-passphrase-input' : 'import-passphrase-input'"
          @keyup.enter="confirm"
        />
        <span v-if="tooShort" class="mt-1 block text-[11px] text-ledger-up">口令太短，至少 {{ minLen }} 个字符</span>
      </label>
      <label v-if="isExport" class="mt-3 block">
        <span class="text-xs text-ink-soft">再次输入口令</span>
        <input
          v-model="confirmPassphrase"
          type="password"
          autocomplete="new-password"
          class="mt-1 w-full rounded-xl border border-slate-200 px-3 py-2 text-sm text-ink outline-none transition-colors focus:border-ledger-ink/40"
          data-test="export-passphrase-confirm"
          @keyup.enter="confirm"
        />
        <span v-if="mismatch" class="mt-1 block text-[11px] text-ledger-up">两次输入的口令不一致</span>
      </label>
      <p v-if="error" class="mt-3 text-xs text-ledger-up">{{ error }}</p>
      <div class="mt-5 flex justify-end gap-2">
        <button
          type="button"
          class="rounded-xl px-4 py-2 text-sm text-ink-soft transition-colors hover:bg-slate-100 cursor-pointer"
          data-test="passphrase-cancel"
          @click="emit('close')"
        >
          取消
        </button>
        <button
          type="button"
          class="rounded-xl bg-ledger-ink px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-slate-300 cursor-pointer"
          :disabled="!canConfirm"
          data-test="passphrase-confirm"
          @click="confirm"
        >
          {{ busy ? '处理中…' : isExport ? '加密并导出' : '解密并导入' }}
        </button>
      </div>
    </div>
  </div>
</template>
