<template>
  <div
    v-if="open"
    class="fixed inset-0 z-[60] flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="expense-record-dialog"
    @click.self="emit('close')"
  >
    <div class="w-full max-w-md rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          data-test="expense-record-close"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="max-w-[70%] truncate text-base font-semibold text-ink">
          {{ itemName }}（{{ year }}）
        </h2>
      </div>

      <div class="mt-6 grid grid-cols-2 gap-4">
        <label class="block">
          <span class="text-xs text-ink-soft">支出月份</span>
          <select
            v-model.number="month"
            class="ledger-input mt-2 w-full text-base cursor-pointer"
            data-test="expense-record-month"
          >
            <option v-for="m in 12" :key="m" :value="m" :disabled="isFuture(m)">{{ m }} 月</option>
          </select>
        </label>
        <label class="block">
          <span class="text-xs text-ink-soft">支出金额</span>
          <span class="ledger-field mt-2 flex items-center">
            <input
              v-model="amountInput"
              inputmode="decimal"
              placeholder="点击输入"
              class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
              data-test="expense-record-amount"
            />
            <span class="ml-1 text-sm text-ink-faint">元</span>
          </span>
        </label>
      </div>

      <label class="mt-5 block">
        <span class="text-xs text-ink-soft">备注</span>
        <textarea
          v-model="note"
          rows="3"
          placeholder="点击输入"
          class="ledger-input mt-2 w-full resize-none text-base"
          data-test="expense-record-note"
        />
      </label>

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="expense-record-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="saving"
        data-test="expense-record-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存' }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import { formatCents, parseNonNegativeAmountToCents } from '../../utils/money'
import type { CashflowEntry } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  year: string
  itemName: string
  /** 预选月份 YYYY-MM；缺省用当前月。 */
  defaultMonth: string
  /** 传入时为修改已有记录，否则为新增记录。 */
  record?: CashflowEntry | null
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', payload: { month: string; amount_cents: number; note: string }): void
}>()

const now = new Date()
const currentMonthKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
// 自动生成备注仅用于标识系统补齐记录；手动修改后不再沿用该标记。
const AUTO_NOTE = '自动生成'
const month = ref(now.getMonth() + 1)
const amountInput = ref('')
const note = ref('')
const localError = ref('')

const message = computed(() => localError.value || props.error)

function isFuture(m: number): boolean {
  return `${props.year}-${String(m).padStart(2, '0')}` > currentMonthKey
}

watch(
  () => [props.open, props.record?.id] as const,
  ([open]) => {
    if (!open) return
    const fallback = props.year === String(now.getFullYear()) ? now.getMonth() + 1 : 12
    if (props.record) {
      const pick = Number(props.record.month.slice(5, 7))
      month.value = pick >= 1 && pick <= 12 ? pick : fallback
      amountInput.value = formatCents(props.record.amount_cents)
      note.value = props.record.note === AUTO_NOTE ? '' : props.record.note
      localError.value = ''
      return
    }
    const pick = props.defaultMonth ? Number(props.defaultMonth.slice(5, 7)) : fallback
    month.value = pick >= 1 && pick <= 12 ? pick : fallback
    amountInput.value = ''
    note.value = ''
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  const cents = parseNonNegativeAmountToCents(amountInput.value)
  if (cents === null) {
    localError.value = '请输入不小于 0 且最多两位小数的金额'
    return
  }
  if (note.value.length > 200) {
    localError.value = '备注不超过 200 个字符'
    return
  }
  localError.value = ''
  emit('submit', {
    month: `${props.year}-${String(month.value).padStart(2, '0')}`,
    amount_cents: cents,
    note: note.value.trim(),
  })
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>
