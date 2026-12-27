<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { Check, Download, Settings } from 'lucide-vue-next'
import CashflowSankey from '../components/ledger/CashflowSankey.vue'
import ChartFullscreenButton from '../components/ledger/ChartFullscreenButton.vue'
import ExpenseItemSheet from '../components/ledger/ExpenseItemSheet.vue'
import ExpenseRecordDialog from '../components/ledger/ExpenseRecordDialog.vue'
import IncomeMonthSheet from '../components/ledger/IncomeMonthSheet.vue'
import MetricHelp from '../components/ledger/MetricHelp.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import type { CompositionMode } from '../components/ledger/ledgerChartOptions'
import type { CashflowTrendPoint } from '../components/ledger/cashflowChartOptions'
import CashflowTrendChart from '../components/ledger/CashflowTrendChart.vue'
import {
  createCashflowEntry,
  errorMessage,
  getCashflow,
  saveCashflowIncomeMonth,
  updateCashflowEntry,
  type CashflowEntry,
  type CashflowIncomeMonthItem,
  type CashflowItem,
  type CashflowPlanned,
  type CashflowSummary,
} from '../api/ledger'
import { useChartFullscreen } from '../composables/useChartFullscreen'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { isLedgerHidden, useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { saveChartImage } from '../utils/chartDownload'
import { composeCashflowImage } from '../utils/cashflowImage'
import { formatPercent, formatYuan, MONEY_MASK } from '../utils/money'

const { meta, accepting, error: metaError, consentRequired, load, accept } = useLedgerMeta()
const { hidden, toggle: toggleHidden } = useLedgerPrivacy()
// 现金流页面金额统一以「元」展示（隐藏态仍显示占位符）。
const flowMoney = (cents: number): string => (hidden.value ? MONEY_MASK : formatYuan(cents))

const currentYear = String(new Date().getFullYear())
const currentMonthNumber = new Date().getMonth() + 1
// 年度列表从 2019 年起，包含下一年度以便提前编排来年预算。
const FIRST_YEAR = 2019
const year = ref(currentYear)
const years = computed(() => {
  const base = Number(currentYear)
  const list: string[] = []
  for (let value = base + 1; value >= FIRST_YEAR; value -= 1) list.push(String(value))
  return list.includes(year.value) ? list : [year.value, ...list]
})

const summary = ref<CashflowSummary | null>(null)
const loading = ref(true)
const error = ref('')

// 现金流趋势：跨年度各月收入与固定支出预算，房贷与被动收入指标默认折叠为可选。
const trendPoints = ref<CashflowTrendPoint[]>([])
const trendLoading = ref(false)
const trendExporting = ref(false)
const showMortgage = ref(false)
const showPassiveIncome = ref(false)
const excludeMortgageFromFixed = ref(false)
const trendRef = ref<InstanceType<typeof CashflowTrendChart> | null>(null)
const { fullscreen: sankeyFullscreen, toggleFullscreen: toggleSankeyFullscreen } = useChartFullscreen()
const { fullscreen: trendFullscreen, toggleFullscreen: toggleTrendFullscreen } = useChartFullscreen()

const mode = ref<CompositionMode>(isLedgerHidden() ? 'hidden' : 'ratio')
const exporting = ref(false)
const chartRef = ref<InstanceType<typeof CashflowSankey> | null>(null)

// ── 收入追踪：按月修正各收入项目 ──────────────────────────
const activeIncomeMonth = ref('')
const incomeSaving = ref(false)
const incomeError = ref('')

// ── 支出预算追踪：项目详情 + 逐笔支出记录 ──────────────────
const activeExpenseId = ref<number | null>(null)
const expenseError = ref('')

const recordTarget = ref<CashflowItem | null>(null)
/** 非空表示修改已有记录，空表示新增记录。 */
const editTarget = ref<CashflowEntry | null>(null)
const recordSaving = ref(false)
const recordError = ref('')

const MODES: { key: CompositionMode; label: string }[] = [
  { key: 'ratio', label: '比例' },
  { key: 'amount', label: '金额' },
  { key: 'hidden', label: '隐藏金额' },
]

const EMPTY_PLANNED: CashflowPlanned = {
  income_cents: 0,
  expense_cents: 0,
  balance_cents: 0,
  balance_rate: null,
  passive_income_cents: 0,
  stable_expense_cents: 0,
  financial_freedom: null,
}

const consentGate = computed(() => !!meta.value && consentRequired.value)
const combinedSummary = computed(() =>
  summary.value ? combineCashflowSummary(summary.value) : null,
)
const combined = computed(() => combinedSummary.value?.planned ?? EMPTY_PLANNED)
const months = computed(() => summary.value?.months ?? [])
const entries = computed(() => summary.value?.entries ?? [])
const items = computed(() => summary.value?.items ?? [])
const hasItems = computed(() => items.value.length > 0)

/** 当前自然月（YYYY-MM）。 */
const monthKey = computed(() => `${currentYear}-${String(currentMonthNumber).padStart(2, '0')}`)

const incomeItems = computed(() => items.value.filter((item) => item.direction === 'income'))
const expenseItems = computed(() => items.value.filter((item) => item.direction === 'expense'))

/** 收入记录按月份合计（收入每个项目每月至多一条）。 */
const incomeByMonth = computed(() => {
  const map = new Map<string, number>()
  for (const entry of entries.value) {
    if (entry.direction !== 'income') continue
    map.set(entry.month, (map.get(entry.month) ?? 0) + entry.amount_cents)
  }
  return map
})

/** 12 个月卡片的展示数据：已记录金额 / 未记录。 */
const incomeMonths = computed(() =>
  months.value.map((month) => ({
    ...month,
    totalCents: incomeByMonth.value.get(month.month) ?? 0,
    recorded: incomeByMonth.value.has(month.month),
  })),
)

const incomeSheetEntries = computed<CashflowEntry[]>(() =>
  entries.value.filter((entry) => entry.direction === 'income' && entry.month === activeIncomeMonth.value),
)

/** 按年额均摊到 12 个月，余数落到 12 月（与服务端预算分摊口径一致）。 */
function splitAnnualCents(annual: number): number[] {
  if (!annual) return Array.from({ length: 12 }, () => 0)
  const base = Math.floor(annual / 12)
  const out = Array.from({ length: 12 }, () => base)
  out[11] += annual % 12
  return out
}

/** 将某月预算按项目年度预算占比分摊到项目，余数按小数部分从大到小补齐。 */
function allocateMonthlyBudget(items: CashflowItem[], total: number): number[] {
  const weights = items.map((item) => Math.max(item.annual_cents, 0))
  const weightSum = weights.reduce((sum, value) => sum + value, 0)
  if (total <= 0 || weightSum <= 0) return items.map(() => 0)
  const raw = weights.map((weight) => (total * weight) / weightSum)
  const result = raw.map((value) => Math.floor(value))
  let remainder = total - result.reduce((sum, value) => sum + value, 0)
  if (remainder <= 0) return result
  const order = raw
    .map((value, index) => ({ index, fraction: value - Math.floor(value) }))
    .sort((a, b) => b.fraction - a.fraction || a.index - b.index)
  let cursor = 0
  while (remainder > 0 && order.length > 0) {
    result[order[cursor % order.length].index] += 1
    remainder -= 1
    cursor += 1
  }
  return result
}

/** 预算兜底 + 已记录月份实际值：
 * 每月按收支方向优先采用实际记录合计，未记录月份回退到预算均摊；
 * 被动收入、固定支出沿用趋势图的分项口径，项目年度金额按同一口径折算，
 * 确保桑基图来源/分类与总额一致。 */
function combineCashflowSummary(data: CashflowSummary): CashflowSummary {
  const incomeItems = data.items.filter((item) => item.direction === 'income')
  const expenseItems = data.items.filter((item) => item.direction === 'expense')
  const passiveItems = incomeItems.filter((item) => item.is_passive)
  const itemById = new Map(data.items.map((item) => [item.id, item]))

  const add = (map: Map<string, number>, key: string, value: number) => {
    map.set(key, (map.get(key) ?? 0) + value)
  }
  const recordedIncome = new Map<string, number>()
  const recordedExpense = new Map<string, number>()
  const recordedFixed = new Map<string, number>()
  const recordedPassive = new Map<string, number>()
  const recordedByItem = new Map<string, number>()
  for (const entry of data.entries) {
    add(recordedByItem, `${entry.item_id}|${entry.month}`, entry.amount_cents)
    const item = itemById.get(entry.item_id)
    if (entry.direction === 'income') {
      add(recordedIncome, entry.month, entry.amount_cents)
      if (item?.is_passive) add(recordedPassive, entry.month, entry.amount_cents)
      continue
    }
    add(recordedExpense, entry.month, entry.amount_cents)
    if (item?.expense_type === 'stable') add(recordedFixed, entry.month, entry.amount_cents)
  }

  const incomeByMonth = splitAnnualCents(data.planned.income_cents)
  const expenseByMonth = splitAnnualCents(data.planned.expense_cents)
  const fixedByMonth = splitAnnualCents(data.planned.stable_expense_cents)
  const passiveByMonth = splitAnnualCents(
    passiveItems.reduce((sum, item) => sum + item.annual_cents, 0),
  )
  const fallbackMonths = Array.from({ length: 12 }, (_, index) => ({
    month: `${data.year}-${String(index + 1).padStart(2, '0')}`,
    planned_income_cents: incomeByMonth[index] ?? 0,
    planned_expense_cents: expenseByMonth[index] ?? 0,
  }))
  const monthRows = data.months.length > 0 ? data.months : fallbackMonths
  const effectiveByItem = new Map<number, number>(data.items.map((item) => [item.id, 0]))

  let income = 0
  let expense = 0
  let passive = 0
  let fixed = 0
  for (const [index, month] of monthRows.entries()) {
    const incomeRecorded = recordedIncome.has(month.month)
    const expenseRecorded = recordedExpense.has(month.month)
    const monthIncome = incomeRecorded
      ? (recordedIncome.get(month.month) ?? 0)
      : incomeItems.length > 0
        ? (month.planned_income_cents ?? incomeByMonth[index] ?? 0)
        : 0
    const monthExpense = expenseRecorded
      ? (recordedExpense.get(month.month) ?? 0)
      : expenseItems.length > 0
        ? (month.planned_expense_cents ?? expenseByMonth[index] ?? 0)
        : 0
    income += monthIncome
    expense += monthExpense
    passive += recordedPassive.get(month.month) ?? passiveByMonth[index] ?? 0
    fixed += recordedFixed.get(month.month) ?? fixedByMonth[index] ?? 0

    const addEffectiveItems = (
      directionItems: CashflowItem[],
      recorded: boolean,
      total: number,
    ) => {
      if (directionItems.length === 0) return
      if (recorded) {
        for (const item of directionItems) {
          const amount = recordedByItem.get(`${item.id}|${month.month}`) ?? 0
          effectiveByItem.set(item.id, (effectiveByItem.get(item.id) ?? 0) + amount)
        }
        return
      }
      const budgets = allocateMonthlyBudget(directionItems, total)
      directionItems.forEach((item, itemIndex) => {
        effectiveByItem.set(
          item.id,
          (effectiveByItem.get(item.id) ?? 0) + (budgets[itemIndex] ?? 0),
        )
      })
    }
    addEffectiveItems(incomeItems, incomeRecorded, monthIncome)
    addEffectiveItems(expenseItems, expenseRecorded, monthExpense)
  }

  const balance = income - expense
  return {
    ...data,
    items: data.items.map((item) => ({
      ...item,
      annual_cents: effectiveByItem.get(item.id) ?? 0,
    })),
    planned: {
      income_cents: income,
      expense_cents: expense,
      balance_cents: balance,
      balance_rate: income > 0 ? balance / income : null,
      passive_income_cents: passive,
      stable_expense_cents: fixed,
      financial_freedom: fixed > 0 ? passive / fixed : null,
    },
  }
}

/** 将某年度的月度汇总展开为趋势点（各月收入、固定支出、房贷与被动收入）。
 * 优先采用该月实际记录金额（含手动修正的自动生成记录），
 * 未记录月份再按年度预算均摊回退。 */
function monthlyTrendPoints(targetYear: string, data: CashflowSummary): CashflowTrendPoint[] {
  const fixedByMonth = splitAnnualCents(data.planned.stable_expense_cents)
  const mortgageItems = data.items.filter((item) => item.direction === 'expense' && item.kind === 'mortgage')
  const mortgageByMonth = splitAnnualCents(mortgageItems.reduce((sum, item) => sum + item.annual_cents, 0))
  const passiveItems = data.items.filter((item) => item.direction === 'income' && item.is_passive)
  const passiveByMonth = splitAnnualCents(passiveItems.reduce((sum, item) => sum + item.annual_cents, 0))
  const stableItemIds = new Set(
    data.items
      .filter((item) => item.direction === 'expense' && item.expense_type === 'stable')
      .map((item) => item.id),
  )
  const mortgageItemIds = new Set(mortgageItems.map((item) => item.id))
  const passiveItemIds = new Set(passiveItems.map((item) => item.id))
  const recordedIncome = new Map<string, number>()
  const recordedFixed = new Map<string, number>()
  const recordedMortgage = new Map<string, number>()
  const recordedPassive = new Map<string, number>()
  for (const entry of data.entries) {
    if (entry.direction === 'income') {
      recordedIncome.set(entry.month, (recordedIncome.get(entry.month) ?? 0) + entry.amount_cents)
      if (passiveItemIds.has(entry.item_id)) {
        recordedPassive.set(entry.month, (recordedPassive.get(entry.month) ?? 0) + entry.amount_cents)
      }
      continue
    }
    if (mortgageItemIds.has(entry.item_id)) {
      recordedMortgage.set(entry.month, (recordedMortgage.get(entry.month) ?? 0) + entry.amount_cents)
    }
    if (!stableItemIds.has(entry.item_id)) continue
    recordedFixed.set(entry.month, (recordedFixed.get(entry.month) ?? 0) + entry.amount_cents)
  }
  return data.months.map((month, index) => ({
    month: month.month,
    incomeCents: recordedIncome.get(month.month) ?? month.planned_income_cents,
    fixedExpenseCents: recordedFixed.get(month.month) ?? fixedByMonth[index] ?? 0,
    mortgageCents: recordedMortgage.get(month.month) ?? mortgageByMonth[index] ?? 0,
    passiveIncomeCents: recordedPassive.get(month.month) ?? passiveByMonth[index] ?? 0,
  }))
}

function emptyTrendYear(targetYear: string): CashflowTrendPoint[] {
  return Array.from({ length: 12 }, (_, index) => ({
    month: `${targetYear}-${String(index + 1).padStart(2, '0')}`,
    incomeCents: null,
    fixedExpenseCents: null,
    mortgageCents: null,
    passiveIncomeCents: null,
  }))
}

const hasTrendData = computed(() =>
  trendPoints.value.some(
    (point) =>
      (point.incomeCents ?? 0) > 0 ||
      (point.fixedExpenseCents ?? 0) > 0 ||
      (point.mortgageCents ?? 0) > 0 ||
      (point.passiveIncomeCents ?? 0) > 0,
  ),
)

const activeExpenseItem = computed<CashflowItem | null>(
  () => expenseItems.value.find((item) => item.id === activeExpenseId.value) ?? null,
)
const activeExpenseRecords = computed<CashflowEntry[]>(() =>
  entries.value.filter((entry) => entry.item_id === activeExpenseId.value),
)

onMounted(bootstrap)
watch(year, () => {
  if (!consentGate.value) void loadSummary()
})
watch(hidden, (value) => {
  if (value) mode.value = 'hidden'
  else if (mode.value === 'hidden') mode.value = 'ratio'
})

async function bootstrap() {
  await load()
  if (consentRequired.value) return
  await loadSummary()
}

async function handleAccept() {
  const ok = await accept()
  if (ok) await loadSummary()
}

async function loadSummary() {
  loading.value = true
  error.value = ''
  try {
    summary.value = await getCashflow(year.value)
  } catch (err) {
    error.value = errorMessage(err, '加载年度现金流失败，请稍后重试')
  } finally {
    loading.value = false
  }
  await loadTrend()
}

/** 拉取年份列表内各年度的月度数据，供趋势图按月绘制；单年失败留空。 */
let trendRequestId = 0

async function loadTrend() {
  const requestId = ++trendRequestId
  trendLoading.value = true
  try {
    const current = summary.value
    const targetYears = [...years.value].reverse()
    const chunks = await Promise.all(
      targetYears.map(async (targetYear) => {
        if (current && current.year === targetYear) return monthlyTrendPoints(targetYear, current)
        try {
          return monthlyTrendPoints(targetYear, await getCashflow(targetYear))
        } catch {
          return emptyTrendYear(targetYear)
        }
      }),
    )
    if (requestId !== trendRequestId) return
    trendPoints.value = chunks.flat()
  } finally {
    if (requestId === trendRequestId) trendLoading.value = false
  }
}

function setMode(next: CompositionMode) {
  mode.value = next
  if (next === 'hidden') {
    if (!hidden.value) toggleHidden()
  } else if (hidden.value) {
    toggleHidden()
  }
}

async function downloadChart() {
  if (!chartRef.value || exporting.value) return
  exporting.value = true
  try {
    const failure = await saveChartImage({
      chart: chartRef.value,
      filename: `年度现金流-${year.value}.png`,
      logLabel: '导出现金流图失败',
      beforeWatermark: (dataUrl) =>
        composeCashflowImage(dataUrl, {
          year: year.value,
          incomeCents: combined.value.income_cents,
          expenseCents: combined.value.expense_cents,
          balanceRate: combined.value.balance_rate,
          financialFreedom: combined.value.financial_freedom,
          hidden: hidden.value,
        }),
    })
    if (failure) error.value = failure
  } finally {
    exporting.value = false
  }
}

async function downloadTrend() {
  if (!trendRef.value || trendExporting.value) return
  trendExporting.value = true
  try {
    const failure = await saveChartImage({
      chart: trendRef.value,
      filename: `现金流趋势-${year.value}.png`,
      logLabel: '导出年度趋势图失败',
    })
    if (failure) error.value = failure
  } finally {
    trendExporting.value = false
  }
}

function ratioText(value: number | null): string {
  if (hidden.value) return '••'
  return value === null ? '—' : formatPercent(value)
}

function monthNumber(month: string): number {
  return Number(month.slice(5, 7))
}

function isFutureMonth(month: string): boolean {
  return month > monthKey.value
}

function monthLabel(month: string): string {
  return `${monthNumber(month)} 月`
}

function isCurrentMonth(month: string): boolean {
  return year.value === currentYear && monthNumber(month) === currentMonthNumber
}

// ── 收入追踪交互 ─────────────────────────────────────────

function openIncomeMonth(month: string) {
  if (isFutureMonth(month)) return
  activeIncomeMonth.value = month
  incomeError.value = ''
}

async function submitIncomeMonth(payload: { items: CashflowIncomeMonthItem[] }) {
  if (!activeIncomeMonth.value) return
  incomeSaving.value = true
  incomeError.value = ''
  try {
    await saveCashflowIncomeMonth(activeIncomeMonth.value, { items: payload.items })
    activeIncomeMonth.value = ''
    await loadSummary()
  } catch (err) {
    incomeError.value = errorMessage(err, '保存收入失败，请稍后重试')
  } finally {
    incomeSaving.value = false
  }
}

// ── 支出追踪交互 ─────────────────────────────────────────

/** 全年 12 个月的序号，用于年度口径的支出统计。 */
const ALL_MONTHS = Array.from({ length: 12 }, (_, index) => index + 1)

/** 支出项目的展示口径：月度项目看当月，季度项目看本季，年度项目看全年。 */
type ExpensePeriod = 'month' | 'quarter' | 'year'

function expensePeriod(item: CashflowItem): ExpensePeriod {
  if (item.frequency === 'monthly') return 'month'
  if (item.frequency === 'quarterly') return 'quarter'
  return 'year'
}

/** 项目预算频率的中文标签（不随卡片查看周期变化）。 */
function periodLabelOf(item: CashflowItem): string {
  if (item.frequency === 'monthly') return '月度'
  if (item.frequency === 'quarterly') return '季度'
  return '年度'
}

function spentInMonths(item: CashflowItem, monthNumbers: number[]): number {
  const allowed = new Set(monthNumbers.map((m) => String(m).padStart(2, '0')))
  let sum = 0
  for (const entry of entries.value) {
    if (entry.item_id !== item.id) continue
    if (allowed.has(entry.month.slice(5, 7))) sum += entry.amount_cents
  }
  return sum
}

/** 当前周期覆盖的月份序号：月度=当月，季度=本季三个月，年度=全年。 */
function periodMonthNumbers(item: CashflowItem): number[] {
  const period = expensePeriod(item)
  if (period === 'month') return [currentMonthNumber]
  if (period === 'quarter') {
    const first = Math.floor((currentMonthNumber - 1) / 3) * 3 + 1
    return [first, first + 1, first + 2]
  }
  return ALL_MONTHS
}

/** 周期支出：只累计该周期内的月度记录。 */
function periodSpent(item: CashflowItem): number {
  return spentInMonths(item, periodMonthNumbers(item))
}

/** 周期预算：每期金额即该周期的预算（月度=当月、季度=本季、年度=全年）。 */
function periodBudget(item: CashflowItem): number {
  return item.amount_cents
}

function periodRemaining(item: CashflowItem): number {
  return periodBudget(item) - periodSpent(item)
}

/** 周期进度（0~1，超支按 1 截断）。 */
function periodProgress(item: CashflowItem): number {
  const budget = periodBudget(item)
  if (budget <= 0) return 0
  return Math.min(Math.max(periodSpent(item) / budget, 0), 1)
}

function periodProgressWidth(item: CashflowItem): string {
  return `${(periodProgress(item) * 100).toFixed(1)}%`
}

function periodSpentLabel(item: CashflowItem): string {
  const period = expensePeriod(item)
  // 月度项目显示当前月份的实际支出，如「12月支出」。
  if (period === 'month') return `${currentMonthNumber}月支出`
  if (period === 'quarter') return '本季支出'
  return '年度支出'
}

function periodRemainingLabel(item: CashflowItem): string {
  const period = expensePeriod(item)
  if (period === 'month') return '月度剩余'
  if (period === 'quarter') return '季度剩余'
  return '年度剩余'
}

function openExpenseItem(item: CashflowItem) {
  activeExpenseId.value = item.id
  expenseError.value = ''
}

function openExpenseRecord(item: CashflowItem) {
  recordTarget.value = item
  editTarget.value = null
  recordError.value = ''
}

function openExpenseRecordEdit(record: CashflowEntry) {
  if (!activeExpenseItem.value) return
  recordTarget.value = activeExpenseItem.value
  editTarget.value = record
  recordError.value = ''
}

function addRecordFromSheet() {
  const item = activeExpenseItem.value
  if (item) openExpenseRecord(item)
}

function closeExpenseRecord() {
  recordTarget.value = null
  editTarget.value = null
  recordError.value = ''
}

async function submitExpenseRecord(payload: { month: string; amount_cents: number; note: string }) {
  const target = recordTarget.value
  if (!target) return
  recordSaving.value = true
  recordError.value = ''
  try {
    if (editTarget.value) {
      await updateCashflowEntry(editTarget.value.id, {
        ...payload,
        version: editTarget.value.version,
      })
    } else {
      await createCashflowEntry(target.id, payload)
    }
    recordTarget.value = null
    editTarget.value = null
    await loadSummary()
  } catch (err) {
    recordError.value = errorMessage(err, '保存支出记录失败，请稍后重试')
  } finally {
    recordSaving.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-ledger-canvas">
    <div class="ledger-page">
      <header class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex flex-wrap items-center gap-3">
          <h1 class="text-2xl font-semibold tracking-tight text-ink">年度现金流</h1>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <select
            v-model="year"
            class="ledger-select-sm"
            aria-label="选择年度"
            data-test="cashflow-year"
          >
            <option v-for="item in years" :key="item" :value="item">{{ item }} 年</option>
          </select>
          <RouterLink
            :to="{ path: '/ledger/cashflow/setup', query: { year } }"
            class="inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2.5 text-sm font-semibold text-white shadow-md shadow-slate-500/20 transition-colors hover:bg-ledger-ink-dark"
            data-test="cashflow-setup-link"
          >
            <Settings class="h-4 w-4" />
            设置项目
          </RouterLink>
        </div>
      </header>

      <div
        v-if="consentGate"
        class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-ledger-ink/15 bg-white px-5 py-4"
        data-test="cashflow-consent-banner"
      >
        <div>
          <p class="text-sm font-medium text-ink">记账前需要你单独同意敏感个人信息处理告知</p>
          <p class="mt-0.5 text-xs text-ink-faint">收支金额同样加密存储，仅你本人可见。</p>
        </div>
        <button
          type="button"
          class="rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark cursor-pointer"
          @click="handleAccept"
        >
          阅读并同意
        </button>
      </div>

      <p v-if="error || metaError" class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up" data-test="cashflow-error">
        {{ error || metaError }}
      </p>

      <div v-if="loading" class="mt-6 space-y-4" data-test="cashflow-skeleton">
        <div class="h-28 animate-pulse rounded-2xl bg-white" />
        <div class="h-[460px] animate-pulse rounded-2xl bg-white" />
      </div>

      <template v-else>
        <section class="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4" data-test="cashflow-metrics">
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <div class="flex items-start justify-between gap-2">
              <p class="text-xs text-ink-soft">收入</p>
              <MetricHelp
                test-key="cashflow-income"
                label="收入"
                formula=""
                :desc="`其中被动收入 ${flowMoney(combined.passive_income_cents)}`"
              />
            </div>
            <p class="mt-2 text-2xl font-semibold tracking-tight text-ledger-down" data-test="cashflow-metric-income">
              {{ flowMoney(combined.income_cents) }}
            </p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <div class="flex items-start justify-between gap-2">
              <p class="text-xs text-ink-soft">支出</p>
              <MetricHelp
                test-key="cashflow-expense"
                label="支出"
                formula=""
                :desc="`其中固定支出 ${flowMoney(combined.stable_expense_cents)}`"
                align="right"
              />
            </div>
            <p class="mt-2 text-2xl font-semibold tracking-tight text-ledger-up" data-test="cashflow-metric-expense">
              {{ flowMoney(combined.expense_cents) }}
            </p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <div class="flex items-start justify-between gap-2">
              <p class="text-xs text-ink-soft">结余率</p>
              <MetricHelp
                test-key="cashflow-balance"
                label="结余率"
                formula="（收入 − 支出）÷ 收入"
                desc=""
              />
            </div>
            <p class="mt-2 text-xl font-semibold text-ink" data-test="cashflow-ratio-balance">{{ ratioText(combined.balance_rate) }}</p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <div class="flex items-start justify-between gap-2">
              <p class="text-xs text-ink-soft">财务自由度</p>
              <MetricHelp
                test-key="cashflow-freedom"
                label="财务自由度"
                :formula="`被动收入 ${flowMoney(combined.passive_income_cents)} ÷ 固定支出 ${flowMoney(combined.stable_expense_cents)}`"
                desc=""
                align="right"
              />
            </div>
            <p class="mt-2 text-xl font-semibold text-ink" data-test="cashflow-ratio-freedom">{{ ratioText(combined.financial_freedom) }}</p>
          </div>
        </section>

        <section
          class="bg-white p-4"
          :class="
            sankeyFullscreen
              ? 'fixed inset-0 z-[80] flex flex-col overflow-hidden p-4 sm:p-6'
              : 'mt-6 rounded-2xl border border-slate-200/70 shadow-[0_1px_2px_rgba(15,23,42,0.04)]'
          "
          :role="sankeyFullscreen ? 'dialog' : undefined"
          :aria-modal="sankeyFullscreen ? 'true' : undefined"
          :aria-label="sankeyFullscreen ? '现金流桑基图全屏' : undefined"
          :data-fullscreen="sankeyFullscreen ? 'true' : 'false'"
          data-test="cashflow-chart"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 class="text-sm font-semibold text-ink" data-test="cashflow-chart-title">{{ year }} 年度现金流</h2>
            <div class="flex flex-wrap items-center gap-2">
              <div class="flex items-center rounded-xl bg-slate-50 p-1 ring-1 ring-slate-200">
                <button
                  v-for="item in MODES"
                  :key="item.key"
                  type="button"
                  class="rounded-lg px-3 py-1.5 text-xs transition-colors cursor-pointer"
                  :class="mode === item.key ? 'bg-ledger-ink text-white' : 'text-ink-soft hover:text-ink'"
                  :data-test="`cashflow-mode-${item.key}`"
                  @click="setMode(item.key)"
                >
                  {{ item.label }}
                </button>
              </div>
              <ChartFullscreenButton
                :active="sankeyFullscreen"
                label="现金流桑基图"
                test-id="cashflow-chart-fullscreen"
                :disabled="!summary || !hasItems || loading"
                @toggle="toggleSankeyFullscreen"
              />
              <button
                type="button"
                class="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-ledger-ink text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-slate-300 cursor-pointer"
                :disabled="exporting || !summary || !hasItems"
                :aria-label="exporting ? '正在生成图片' : '下载现金流图'"
                :aria-busy="exporting"
                data-test="cashflow-download"
                @click="downloadChart"
              >
                <Download class="h-4 w-4" />
              </button>
            </div>
          </div>
          <div
            class="mt-3"
            :class="sankeyFullscreen ? 'flex min-h-0 flex-1 flex-col' : ''"
          >
            <CashflowSankey
              v-if="combinedSummary"
              ref="chartRef"
              :summary="combinedSummary"
              :mode="mode"
              :loading="loading"
              :fullscreen="sankeyFullscreen"
            >
              <template #empty>
                <p class="text-sm text-ink-soft">还没有收入或支出预算</p>
                <p class="mt-1 text-xs text-ink-faint">先在设置页添加项目，这里会画出年度现金流。</p>
                <RouterLink
                  :to="{ path: '/ledger/cashflow/setup', query: { year } }"
                  class="mt-4 inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark"
                  data-test="cashflow-sankey-empty-setup"
                >
                  <Settings class="h-4 w-4" />
                  去设置预算
                </RouterLink>
              </template>
            </CashflowSankey>
            <div v-else class="h-[460px] animate-pulse rounded-xl bg-slate-100" />
          </div>
        </section>

        <p
          v-if="!hasItems"
          class="mt-6 rounded-2xl border border-dashed border-slate-200 bg-white px-4 py-5 text-center text-xs text-ink-faint"
          data-test="cashflow-tracking-empty"
        >
          还没有预算项目，先去
          <RouterLink to="/ledger/cashflow/setup" class="text-ledger-ink underline">设置项目</RouterLink>
          后再记录月度实际。
        </p>

        <template v-else>
          <section class="mt-8" data-test="cashflow-income-tracking">
            <div class="flex flex-wrap items-end justify-between gap-2">
              <h2 class="text-lg font-semibold tracking-tight text-ink">收入追踪</h2>
              <p class="text-xs text-ink-faint">{{ year }} 年度收入 {{ flowMoney(combined.income_cents) }}</p>
            </div>

            <div class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
              <button
                v-for="month in incomeMonths"
                :key="month.month"
                type="button"
                class="flex flex-col justify-between rounded-2xl border bg-white px-3.5 py-3.5 text-left transition-colors"
                :class="[
                  isCurrentMonth(month.month) && !month.recorded && !isFutureMonth(month.month)
                    ? 'border-dashed border-slate-300'
                    : 'border-slate-200/70',
                  isFutureMonth(month.month) ? 'cursor-not-allowed opacity-60' : 'cursor-pointer hover:border-ledger-ink/30',
                ]"
                :disabled="isFutureMonth(month.month)"
                :data-test="`cashflow-income-month-${month.month}`"
                @click="openIncomeMonth(month.month)"
              >
                <span class="text-xs text-ink-soft">{{ monthLabel(month.month) }}</span>
                <span v-if="isFutureMonth(month.month)" class="mt-3 text-xs text-ink-faint">未到月份</span>
                <span
                  v-else-if="month.recorded"
                  class="mt-3 text-lg font-semibold text-ink"
                  :data-test="`cashflow-income-total-${month.month}`"
                >
                  {{ flowMoney(month.totalCents) }}
                </span>
                <span v-else-if="isCurrentMonth(month.month)" class="mt-3 text-sm text-ink-soft">记录本月收入</span>
                <span v-else class="mt-3 text-sm text-ink-faint">暂无记录</span>
              </button>
            </div>
          </section>

          <section class="mt-8" data-test="cashflow-expense-tracking">
            <div class="flex flex-wrap items-end justify-between gap-2">
              <h2 class="text-lg font-semibold tracking-tight text-ink">支出预算追踪</h2>
              <p class="text-xs text-ink-faint">{{ year }} 年度支出 {{ flowMoney(combined.expense_cents) }}</p>
            </div>

            <div class="mt-3 space-y-3">
              <button
                v-for="item in expenseItems"
                :key="item.id"
                type="button"
                class="block w-full rounded-2xl border border-slate-200/70 bg-white px-5 py-4 text-left shadow-[0_1px_2px_rgba(15,23,42,0.04)] transition-colors hover:border-ledger-ink/25 cursor-pointer"
                :data-test="`cashflow-expense-item-${item.id}`"
                @click="openExpenseItem(item)"
              >
                <span class="flex min-w-0 items-center gap-2">
                  <span class="rounded-md border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[10px] text-indigo-500">
                    {{ periodLabelOf(item) }}
                  </span>
                  <span class="truncate text-base font-semibold text-ink">{{ item.name }}</span>
                </span>
                <div
                  class="mt-3 flex items-baseline gap-x-3 text-xs text-ink-soft"
                  :data-test="`cashflow-expense-summary-${item.id}`"
                >
                  <p class="whitespace-nowrap">{{ periodSpentLabel(item) }}
                    <span
                      class="ml-1 text-sm font-semibold text-[#E07A38]"
                      :data-test="`cashflow-expense-spent-${item.id}`"
                    >{{ flowMoney(periodSpent(item)) }}</span>
                  </p>
                  <span class="whitespace-nowrap">{{ periodRemainingLabel(item) }}
                    <span
                      class="ml-1 text-sm font-semibold"
                      :class="periodRemaining(item) < 0 ? 'text-ledger-up' : 'text-ink'"
                      :data-test="`cashflow-expense-remaining-${item.id}`"
                    >{{ flowMoney(periodRemaining(item)) }}</span>
                  </span>
                </div>
                <div class="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-[#EFF1F3]">
                  <div
                    class="h-full rounded-full"
                    :class="periodProgress(item) >= 1 ? 'bg-[#D9776F]' : 'bg-[#F08A55]'"
                    :style="{ width: periodProgressWidth(item) }"
                    :data-test="`cashflow-expense-progress-${item.id}`"
                  />
                </div>
              </button>
            </div>
          </section>

          <section
            class="bg-white p-4"
            :class="
              trendFullscreen
                ? 'fixed inset-0 z-[80] flex flex-col overflow-hidden p-4 sm:p-6'
                : 'mt-8 rounded-2xl border border-slate-200/70 shadow-[0_1px_2px_rgba(15,23,42,0.04)]'
            "
            :role="trendFullscreen ? 'dialog' : undefined"
            :aria-modal="trendFullscreen ? 'true' : undefined"
            :aria-label="trendFullscreen ? '现金流趋势图全屏' : undefined"
            :data-fullscreen="trendFullscreen ? 'true' : 'false'"
            data-test="cashflow-trend"
          >
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="flex flex-wrap items-center gap-2">
                <h2 class="text-lg font-semibold tracking-tight text-ink">现金流趋势</h2>
                <button
                  type="button"
                  role="checkbox"
                  :aria-checked="showPassiveIncome"
                  class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs transition-all cursor-pointer"
                  :class="
                    showPassiveIncome
                      ? 'border-slate-200 bg-white text-ink-soft shadow-sm'
                      : 'border-dashed border-slate-200 bg-slate-50 text-ink-faint'
                  "
                  data-test="cashflow-trend-toggle-passive-income"
                  @click="showPassiveIncome = !showPassiveIncome"
                >
                  <span
                    class="flex h-3.5 w-3.5 items-center justify-center rounded"
                    :style="{
                      backgroundColor: showPassiveIncome ? '#2F9E7E' : '#FFFFFF',
                      border: showPassiveIncome ? 'none' : '1px solid #2F9E7E',
                    }"
                  >
                    <Check v-if="showPassiveIncome" class="h-2.5 w-2.5 text-white" :stroke-width="3" />
                  </span>
                  被动收入
                </button>
                <button
                  type="button"
                  role="checkbox"
                  :aria-checked="showMortgage"
                  class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs transition-all cursor-pointer"
                  :class="
                    showMortgage
                      ? 'border-slate-200 bg-white text-ink-soft shadow-sm'
                      : 'border-dashed border-slate-200 bg-slate-50 text-ink-faint'
                  "
                  data-test="cashflow-trend-toggle-mortgage"
                  @click="showMortgage = !showMortgage"
                >
                  <span
                    class="flex h-3.5 w-3.5 items-center justify-center rounded"
                    :style="{
                      backgroundColor: showMortgage ? '#E07A38' : '#FFFFFF',
                      border: showMortgage ? 'none' : '1px solid #E07A38',
                    }"
                  >
                    <Check v-if="showMortgage" class="h-2.5 w-2.5 text-white" :stroke-width="3" />
                  </span>
                  房贷
                </button>
                <button
                  type="button"
                  role="checkbox"
                  :aria-checked="excludeMortgageFromFixed"
                  class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs transition-all cursor-pointer"
                  :class="
                    excludeMortgageFromFixed
                      ? 'border-slate-200 bg-white text-ink-soft shadow-sm'
                      : 'border-dashed border-slate-200 bg-slate-50 text-ink-faint'
                  "
                  data-test="cashflow-trend-toggle-exclude-mortgage"
                  @click="excludeMortgageFromFixed = !excludeMortgageFromFixed"
                >
                  <span
                    class="flex h-3.5 w-3.5 items-center justify-center rounded"
                    :style="{
                      backgroundColor: excludeMortgageFromFixed ? '#8A7FD1' : '#FFFFFF',
                      border: excludeMortgageFromFixed ? 'none' : '1px solid #8A7FD1',
                    }"
                  >
                    <Check v-if="excludeMortgageFromFixed" class="h-2.5 w-2.5 text-white" :stroke-width="3" />
                  </span>
                  固定支出排除房贷
                </button>
              </div>
              <div class="flex items-center gap-2">
                <ChartFullscreenButton
                  :active="trendFullscreen"
                  label="现金流趋势图"
                  test-id="cashflow-trend-fullscreen"
                  :disabled="trendLoading || !hasTrendData"
                  @toggle="toggleTrendFullscreen"
                />
                <button
                  type="button"
                  class="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-ledger-ink text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-slate-300 cursor-pointer"
                  :disabled="trendExporting || trendLoading || !hasTrendData"
                  :aria-label="trendExporting ? '正在生成图片' : '下载现金流趋势图'"
                :aria-busy="trendExporting"
                data-test="cashflow-trend-download"
                  @click="downloadTrend"
                >
                  <Download class="h-4 w-4" />
                </button>
              </div>
            </div>
            <div
              v-if="trendLoading"
              class="mt-4 animate-pulse rounded-xl bg-slate-100"
              :class="trendFullscreen ? 'min-h-0 flex-1' : 'h-[300px]'"
            />
            <CashflowTrendChart
              v-else
              ref="trendRef"
              :points="trendPoints"
              :hidden="hidden"
              :show-mortgage="showMortgage"
              :show-passive-income="showPassiveIncome"
              :exclude-mortgage-from-fixed="excludeMortgageFromFixed"
              :fullscreen="trendFullscreen"
            />
          </section>
        </template>
      </template>
    </div>

    <PrivacyConsentDialog
      :open="consentGate"
      :version="meta?.consent_policy_version ?? ''"
      :saving="accepting"
      :error="metaError"
      @accept="handleAccept"
    />

    <IncomeMonthSheet
      :open="!!activeIncomeMonth"
      :month="activeIncomeMonth"
      :items="incomeItems"
      :entries="incomeSheetEntries"
      :saving="incomeSaving"
      :error="incomeError"
      @close="activeIncomeMonth = ''"
      @submit="submitIncomeMonth"
    />

    <ExpenseItemSheet
      :open="!!activeExpenseItem"
      :year="year"
      :item="activeExpenseItem"
      :records="activeExpenseRecords"
      :saving="false"
      :error="expenseError"
      @close="activeExpenseId = null"
      @add-record="addRecordFromSheet"
      @edit-record="openExpenseRecordEdit"
    />

    <ExpenseRecordDialog
      :open="!!recordTarget"
      :year="year"
      :item-name="recordTarget?.name ?? ''"
      :default-month="monthKey"
      :record="editTarget"
      :saving="recordSaving"
      :error="recordError"
      @close="closeExpenseRecord"
      @submit="submitExpenseRecord"
    />
  </div>
</template>
