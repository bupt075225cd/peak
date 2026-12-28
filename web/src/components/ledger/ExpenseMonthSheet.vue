<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="expense-month-sheet"
    @click.self="emit('close')"
  >
    <div class="flex max-h-[92vh] w-full max-w-md flex-col rounded-t-3xl bg-white px-6 pb-6 pt-6 shadow-2xl sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex shrink-0 items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          data-test="expense-month-close"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-base font-semibold text-ink">{{ monthLabel }}支出</h2>
      </div>

      <div class="mt-6 shrink-0">
        <p class="text-xs text-ink-soft">总计</p>
        <p class="mt-1 text-3xl font-semibold tracking-tight text-ink" data-test="expense-month-total">
          {{ flowMoney(totalCents) }}
        </p>
      </div>

      <div class="mt-5 min-h-0 flex-1 overflow-y-auto overscroll-contain pr-1" data-test="expense-month-body">
        <div class="space-y-2.5">
          <label
            v-for="item in expenseItems"
            :key="item.id"
            class="ledger-field flex items-center justify-between"
          >
            <span class="min-w-0 flex-1 truncate text-sm text-ink">{{ item.name }}</span>
            <span class="flex items-center">
              <input
                v-model="amounts[item.id]"
                inputmode="decimal"
                placeholder="0"
                class="w-28 bg-transparent text-right text-base text-ink outline-none placeholder:text-ink-faint"
                :data-test="`expense-month-amount-${item.id}`"
              />
              <span class="ml-1 text-xs text-ink-faint">元</span>
            </span>
          </label>
        </div>

        <p class="mt-3 text-[11px] leading-relaxed text-ink-faint">
          按月修正各支出项目的金额，保存后覆盖该月记录；金额为 0 也会按 0 元记录。
        </p>
      </div>

      <p v-if="message" class="mt-3 shrink-0 text-xs text-ledger-up" data-test="expense-month-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full shrink-0 rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="saving || !hasItems"
        data-test="expense-month-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '记录' }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import { formatYuan, MONEY_MASK, parseAmountToCents } from '../../utils/money'
import { useLedgerPrivacy } from '../../composables/useLedgerPrivacy'
import type { CashflowEntry, CashflowExpenseMonthItem, CashflowItem } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  /** YYYY-MM */
  month: string
  /** 该月全部支出项目。 */
  items: CashflowItem[]
  /** 该月已保存的支出记录。 */
  entries: CashflowEntry[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', payload: { items: CashflowExpenseMonthItem[] }): void
}>()

const { hidden } = useLedgerPrivacy()
// 弹层内金额统一以「元」展示（隐藏态仍显示占位符）。
const flowMoney = (cents: number): string => (hidden.value ? MONEY_MASK : formatYuan(cents))
const amounts = ref<Record<number, string>>({})
const localError = ref('')

const expenseItems = computed(() => props.items.filter((item) => item.direction === 'expense'))
const message = computed(() => localError.value || props.error)
const hasItems = computed(() => expenseItems.value.length > 0)

const monthLabel = computed(() => {
  const [year, month] = props.month.split('-')
  return `${year} 年 ${Number(month)} 月`
})

/** 项目默认月度金额：年度金额均摊；无年度金额时退回每期金额。 */
function defaultMonthlyCents(item: CashflowItem): number {
  if (item.annual_cents > 0) return Math.round(item.annual_cents / 12)
  return item.amount_cents
}

/** 分 → 输入框文本（整数不带小数，避免出现 2000.00）。 */
function centsToInput(cents: number): string {
  if (cents < 0) return ''
  const yuan = cents / 100
  return Number.isInteger(yuan) ? String(yuan) : yuan.toFixed(2)
}

/** 输入框文本 → 分；空或 0 视为 0（按 0 元记录），非法返回 null。 */
function parseOrZero(raw: string): number | null {
  const text = raw.trim()
  if (!text) return 0
  if (/^0+(\.0{0,2})?$/.test(text)) return 0
  return parseAmountToCents(text)
}

const totalCents = computed(() => {
  let sum = 0
  for (const item of expenseItems.value) {
    const cents = parseOrZero(amounts.value[item.id] ?? '')
    if (cents !== null) sum += cents
  }
  return sum
})

watch(
  () => [props.open, props.month] as const,
  ([open]) => {
    if (!open) return
    // 历史同月同项目可能有多笔记录，弹层按合计金额预填。
    const saved = new Map<number, number>()
    for (const entry of props.entries) {
      saved.set(entry.item_id, (saved.get(entry.item_id) ?? 0) + entry.amount_cents)
    }
    const next: Record<number, string> = {}
    for (const item of expenseItems.value) {
      next[item.id] = centsToInput(saved.get(item.id) ?? defaultMonthlyCents(item))
    }
    amounts.value = next
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  const items: CashflowExpenseMonthItem[] = []
  for (const item of expenseItems.value) {
    const cents = parseOrZero(amounts.value[item.id] ?? '')
    if (cents === null) {
      localError.value = '请输入有效的金额（最多两位小数）'
      return
    }
    items.push({ item_id: item.id, amount_cents: cents })
  }
  localError.value = ''
  emit('submit', { items })
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>
