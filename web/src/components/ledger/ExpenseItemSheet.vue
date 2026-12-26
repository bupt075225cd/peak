<template>
  <div
    v-if="open && item"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="expense-item-sheet"
    @click.self="emit('close')"
  >
    <div class="flex max-h-[92vh] w-full max-w-md flex-col rounded-t-3xl bg-[#F4F5F7] shadow-2xl sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <header class="flex items-center justify-between px-5 pb-2 pt-5">
        <button
          type="button"
          class="flex h-9 w-9 items-center justify-center rounded-full bg-white text-ink shadow-sm transition-colors hover:bg-slate-100 cursor-pointer"
          aria-label="关闭"
          data-test="expense-sheet-close"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <RouterLink
          to="/ledger/cashflow/setup"
          class="flex h-9 w-9 items-center justify-center rounded-full bg-white text-ink-soft shadow-sm transition-colors hover:bg-slate-100"
          aria-label="设置项目"
          data-test="expense-sheet-settings"
        >
          <Settings class="h-4 w-4" />
        </RouterLink>
      </header>

      <div class="flex-1 overflow-y-auto px-5 pb-4 pt-1">
        <div class="flex items-center gap-2">
          <h2 class="truncate text-2xl font-semibold tracking-tight text-ink" data-test="expense-sheet-name">
            {{ item.name }}
          </h2>
          <span class="shrink-0 rounded-md border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[10px] text-indigo-500">
            {{ frequencyLabel }}
          </span>
        </div>

        <div class="mt-4 flex items-center gap-1 rounded-xl bg-white p-1 ring-1 ring-slate-200">
          <button
            v-for="tab in PERIODS"
            :key="tab.key"
            type="button"
            class="flex-1 rounded-lg px-3 py-1.5 text-xs transition-colors cursor-pointer"
            :class="period === tab.key ? 'bg-ledger-ink text-white' : 'text-ink-soft hover:text-ink'"
            :data-test="`expense-period-${tab.key}`"
            @click="period = tab.key"
          >
            {{ tab.label }}
          </button>
        </div>

        <div v-if="period === 'month'" class="mt-3 flex items-center justify-between rounded-xl bg-white px-4 py-2.5">
          <span class="text-xs text-ink-soft">查看月份</span>
          <select
            v-model.number="selectedMonth"
            class="bg-transparent text-sm text-ink outline-none cursor-pointer"
            aria-label="选择月份"
            data-test="expense-sheet-month"
          >
            <option v-for="m in 12" :key="m" :value="m">{{ m }} 月</option>
          </select>
        </div>

        <section class="mt-4 rounded-3xl bg-white p-5" data-test="expense-sheet-budget">
          <p class="text-sm font-medium text-ink">{{ budgetTitle }}</p>
          <div class="mt-4 flex items-center gap-5">
            <BudgetDonut
              :label="`${periodLabel}支出`"
              :budget-cents="budgetCents"
              :spent-cents="spentCents"
              :unit="period === 'month' ? 'yuan' : 'auto'"
              :size="132"
              spent-test="expense-sheet-spent"
            />
            <dl class="min-w-0 flex-1 space-y-2.5 text-sm">
              <div class="flex items-baseline gap-2">
                <dt class="text-ink-soft">{{ periodLabel }}结余</dt>
                <dd class="font-semibold text-ink" data-test="expense-sheet-remaining">{{ displayMoney(remainingCents) }}</dd>
              </div>
              <div class="flex items-baseline gap-2">
                <dt class="text-ink-soft">{{ periodLabel }}预算</dt>
                <dd class="font-semibold text-ink" data-test="expense-sheet-budget-value">{{ displayMoney(budgetCents) }}</dd>
              </div>
            </dl>
          </div>
        </section>

        <section class="mt-4">
          <h3 class="text-sm font-semibold text-ink">记录</h3>
          <p
            v-if="groups.length === 0"
            class="mt-3 rounded-2xl bg-white px-4 py-6 text-center text-xs text-ink-faint"
            data-test="expense-sheet-empty"
          >
            这段时间还没有支出记录
          </p>
          <div v-for="group in groups" :key="group.month" class="mt-3 rounded-2xl bg-white px-4 py-3">
            <div class="flex items-baseline justify-between">
              <p class="text-sm font-medium text-ink">{{ monthTitle(group.month) }}</p>
              <p class="text-[11px] text-ink-soft">
                月度支出
                <span class="ml-1 text-sm font-semibold text-ink">{{ displayMoney(group.totalCents) }}</span>
              </p>
            </div>
            <button
              v-for="record in group.list"
              :key="record.id"
              type="button"
              class="mt-2 block w-full rounded-xl bg-ledger-input px-3 py-2.5 text-left transition-colors hover:bg-slate-200/70 cursor-pointer"
              data-test="expense-record-row"
              :aria-label="`编辑支出记录 ${record.month}`"
              @click="emit('edit-record', record)"
            >
              <div class="flex items-baseline justify-between">
                <span class="text-sm font-medium text-ink">{{ displayMoney(record.amount_cents) }}</span>
                <span class="flex items-center gap-1 text-[11px] text-ink-faint">
                  {{ recordDate(record.updated_at) }}记录
                  <Pencil class="h-3 w-3" data-test="expense-record-edit" />
                </span>
              </div>
              <p v-if="record.note" class="mt-1 truncate text-[11px] text-ink-soft">{{ record.note }}</p>
            </button>
          </div>
        </section>

        <p v-if="error" class="mt-3 text-xs text-ledger-up" data-test="expense-sheet-error">{{ error }}</p>
      </div>

      <div class="px-5 pb-6 pt-2">
        <button
          type="button"
          class="w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
          :disabled="saving"
          data-test="expense-add-record"
          @click="emit('add-record')"
        >
          + 支出记录
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { RouterLink } from 'vue-router'
import { Pencil, Settings, X } from 'lucide-vue-next'
import BudgetDonut from './BudgetDonut.vue'
import { formatCents, formatMonthDay } from '../../utils/money'
import { useLedgerPrivacy } from '../../composables/useLedgerPrivacy'
import type { CashflowEntry, CashflowItem } from '../../api/ledger'

type Period = 'month' | 'year'

const props = defineProps<{
  open: boolean
  year: string
  item: CashflowItem | null
  /** 该项在该年度的全部支出记录。 */
  records: CashflowEntry[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'add-record'): void
  (e: 'edit-record', record: CashflowEntry): void
}>()

const { flowMoney, mask } = useLedgerPrivacy()

const PERIODS: { key: Period; label: string }[] = [
  { key: 'month', label: '月' },
  { key: 'year', label: '年' },
]

const now = new Date()
const period = ref<Period>('year')
const selectedMonth = ref<number>(now.getMonth() + 1)

watch(
  () => props.item?.id,
  () => {
    if (!props.item) return
    period.value = 'year'
    selectedMonth.value = now.getMonth() + 1
  },
  { immediate: true },
)

const frequencyLabel = computed(() => {
  if (!props.item) return ''
  if (props.item.frequency === 'yearly') return '年度'
  if (props.item.frequency === 'quarterly') return '季度'
  return '月度'
})

const periodLabel = computed(() => {
  if (period.value === 'month') return '月度'
  return '年度'
})

/** 选中周期间覆盖的月份序号。 */
const periodMonths = computed<number[]>(() => {
  if (period.value === 'year') return Array.from({ length: 12 }, (_, i) => i + 1)
  return [selectedMonth.value]
})

const budgetCents = computed(() => {
  const annual = props.item?.annual_cents ?? 0
  if (period.value === 'month') return Math.round(annual / 12)
  return annual
})

const spentCents = computed(() => {
  const months = new Set(periodMonths.value.map((m) => String(m).padStart(2, '0')))
  let sum = 0
  for (const record of props.records) {
    if (months.has(record.month.slice(5, 7))) sum += record.amount_cents
  }
  return sum
})

const remainingCents = computed(() => budgetCents.value - spentCents.value)

const budgetTitle = computed(() => {
  if (period.value === 'month') return `${props.year} 年 ${selectedMonth.value} 月预算`
  return `${props.year} 年预算`
})

/** 月度标签页固定按「元」展示，年度标签页沿用元/万自适应口径。 */
function displayMoney(cents: number): string {
  if (period.value === 'month') return mask(`${formatCents(cents)}元`)
  return flowMoney(cents)
}

interface RecordGroup {
  month: string
  totalCents: number
  list: CashflowEntry[]
}

/** 选中期间内的记录，按月份倒序分组。 */
const groups = computed<RecordGroup[]>(() => {
  const allowed = new Set(periodMonths.value.map((m) => String(m).padStart(2, '0')))
  const map = new Map<string, RecordGroup>()
  for (const record of props.records) {
    const monthNumber = record.month.slice(5, 7)
    if (!allowed.has(monthNumber)) continue
    const current = map.get(record.month)
    if (current) {
      current.totalCents += record.amount_cents
      current.list.push(record)
      continue
    }
    map.set(record.month, { month: record.month, totalCents: record.amount_cents, list: [record] })
  }
  return [...map.values()]
    .sort((a, b) => b.month.localeCompare(a.month))
    .map((group) => ({
      ...group,
      list: [...group.list].sort((a, b) => b.updated_at.localeCompare(a.updated_at)),
    }))
})

function monthTitle(month: string): string {
  return `${Number(month.slice(5, 7))} 月`
}

function recordDate(iso: string): string {
  return formatMonthDay(iso)
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open && !!props.item,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>
