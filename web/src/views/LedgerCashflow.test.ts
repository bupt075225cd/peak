import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerCashflow from './LedgerCashflow.vue'
import CashflowSankey from '../components/ledger/CashflowSankey.vue'
import CashflowTrendChart from '../components/ledger/CashflowTrendChart.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'

const {
  getMeta,
  getConsent,
  acceptConsent,
  listMembers,
  getCashflow,
  saveCashflowIncomeMonth,
  createCashflowEntry,
  updateCashflowEntry,
  composeCashflowImage,
  downloadBlob,
  watermarkDataURL,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  acceptConsent: vi.fn(),
  listMembers: vi.fn(),
  getCashflow: vi.fn(),
  saveCashflowIncomeMonth: vi.fn(),
  createCashflowEntry: vi.fn(),
  updateCashflowEntry: vi.fn(),
  composeCashflowImage: vi.fn(),
  downloadBlob: vi.fn(),
  watermarkDataURL: vi.fn(),
}))

vi.mock('../api/ledger', async () => {
  const actual = await vi.importActual<typeof import('../api/ledger')>('../api/ledger')
  return {
    ...actual,
    getMeta,
    getConsent,
    acceptConsent,
    listMembers,
    getCashflow,
    saveCashflowIncomeMonth,
    createCashflowEntry,
    updateCashflowEntry,
  }
})

vi.mock('../utils/watermark', () => ({
  downloadBlob,
  watermarkDataURL,
  dataURLToBlob: () => new Blob(['x'], { type: 'image/png' }),
}))

vi.mock('../utils/cashflowImage', () => ({
  composeCashflowImage,
}))

vi.mock('vue-echarts', () => ({
  default: {
    name: 'VChart',
    setup(_: unknown, { expose }: { expose: (api: Record<string, unknown>) => void }) {
      expose({ getDataURL: () => 'data:image/png;base64,QQ==' })
      return () => null
    },
  },
}))

const meta = {
  categories: [],
  cashflow: {
    frequencies: [
      { key: 'yearly', label: '每年', months: 1 },
      { key: 'quarterly', label: '每季', months: 4 },
      { key: 'monthly', label: '每月', months: 12 },
    ],
    income_kinds: [
      { key: 'salary', label: '工资酬劳', icon: '💳', default_frequency: 'yearly', default_expense_type: '', allows_passive: false, default_passive: false },
      { key: 'rent_income', label: '收租', icon: '🏠', default_frequency: 'monthly', default_expense_type: '', allows_passive: false, default_passive: true },
      { key: 'custom_income', label: '自定义收入', icon: '➕', default_frequency: 'monthly', default_expense_type: '', allows_passive: true, default_passive: false },
    ],
    expense_kinds: [
      { key: 'mortgage', label: '房贷', icon: '🏠', default_frequency: 'monthly', default_expense_type: 'stable', allows_passive: false, default_passive: false },
      { key: 'custom_expense', label: '自定义支出', icon: '➕', default_frequency: 'monthly', default_expense_type: 'flexible', allows_passive: false, default_passive: false },
    ],
    expense_types: [
      { key: 'stable', label: '固定支出', description: '刚性支出' },
      { key: 'flexible', label: '弹性支出', description: '可压缩支出' },
      { key: 'other', label: '其他支出', description: '偶发支出' },
    ],
  },
  risk_types: [{ key: 'none', label: '不标记' }],
  currencies: [{ key: 'CNY', label: '人民币', symbol: '¥' }],
  consent_policy_version: 'v1',
  consent_required: false,
}

const incomeItem = {
  id: 1,
  year: String(new Date().getFullYear()),
  direction: 'income' as const,
  kind: 'salary',
  kind_label: '工资酬劳',
  icon: '💳',
  name: '工资',
  amount_cents: 2_400_000,
  frequency: 'yearly' as const,
  frequency_label: '每年',
  annual_cents: 2_400_000,
  expense_type: '' as const,
  expense_type_label: '',
  is_passive: false,
  sort_order: 0,
  version: 1,
  updated_at: '2026-01-01T00:00:00Z',
}

const rentItem = {
  ...incomeItem,
  id: 2,
  kind: 'rent_income',
  kind_label: '收租',
  name: '房租',
  amount_cents: 300_000,
  frequency: 'monthly' as const,
  frequency_label: '每月',
  annual_cents: 3_600_000,
  is_passive: true,
  sort_order: 1,
}

const mortgageItem = {
  ...incomeItem,
  id: 3,
  direction: 'expense' as const,
  kind: 'mortgage',
  kind_label: '房贷',
  name: '房贷',
  amount_cents: 500_000,
  frequency: 'monthly' as const,
  frequency_label: '每月',
  annual_cents: 6_000_000,
  expense_type: 'stable' as const,
  expense_type_label: '固定支出',
  sort_order: 2,
}

const today = new Date()
const year = String(today.getFullYear())
const currentMonthNumber = today.getMonth() + 1
const currentMonth = `${year}-${String(currentMonthNumber).padStart(2, '0')}`
// 年份下拉从 2019 年到下一年度（含两端）。
const trendYearCount = Math.max(1, today.getFullYear() + 1 - 2019 + 1)

function entryFixture(overrides: Record<string, unknown>) {
  return {
    id: 11,
    item_id: incomeItem.id,
    direction: 'income' as const,
    month: currentMonth,
    amount_cents: 0,
    note: '',
    version: 1,
    updated_at: '2026-03-02T10:00:00Z',
    ...overrides,
  }
}

const incomeEntry = entryFixture({ id: 51, item_id: incomeItem.id, direction: 'income', amount_cents: 200_000 })
const mortgageEntry = entryFixture({
  id: 52,
  item_id: mortgageItem.id,
  direction: 'expense',
  amount_cents: 480_000,
  note: '本月还款',
})

function monthRows(targetYear = year) {
  return Array.from({ length: 12 }, (_, index) => ({
    month: `${targetYear}-${String(index + 1).padStart(2, '0')}`,
    planned_income_cents: 500_000,
    planned_expense_cents: 500_000,
    actual_income_cents: 0,
    actual_expense_cents: 0,
    recorded: false,
  }))
}

function summaryFixture(entries: ReturnType<typeof entryFixture>[] = [], targetYear = year) {
  return {
    year: targetYear,
    items: [incomeItem, rentItem, mortgageItem],
    planned: {
      income_cents: 6_000_000,
      expense_cents: 6_000_000,
      balance_cents: 0,
      balance_rate: 0,
      passive_income_cents: 3_600_000,
      stable_expense_cents: 6_000_000,
      financial_freedom: 0.6,
    },
    months: monthRows(targetYear),
    entries,
  }
}

function buildRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/ledger/cashflow', name: 'ledger-cashflow', component: LedgerCashflow },
      { path: '/ledger/cashflow/setup', name: 'ledger-cashflow-setup', component: { template: '<div />' } },
      { path: '/ledger', name: 'ledger-dashboard', component: { template: '<div />' } },
    ],
  })
}

async function mountView() {
  const router = buildRouter()
  router.push('/ledger/cashflow')
  await router.isReady()
  const wrapper = mount(LedgerCashflow, { global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  resetLedgerMetaCache()
  sessionStorage.clear()
  useLedgerPrivacy().show()
  Object.values({
    getMeta,
    getConsent,
    acceptConsent,
    listMembers,
    getCashflow,
    saveCashflowIncomeMonth,
    createCashflowEntry,
    updateCashflowEntry,
    composeCashflowImage,
    downloadBlob,
    watermarkDataURL,
  }).forEach((fn) => fn.mockReset())

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-01-01T00:00:00Z' })
  listMembers.mockResolvedValue([])
  getCashflow.mockResolvedValue(summaryFixture())
  saveCashflowIncomeMonth.mockResolvedValue([])
  createCashflowEntry.mockResolvedValue(entryFixture({ id: 99, direction: 'expense', item_id: mortgageItem.id }))
  updateCashflowEntry.mockResolvedValue(entryFixture({ id: 99, direction: 'expense', item_id: mortgageItem.id }))
  composeCashflowImage.mockResolvedValue('data:image/png;base64,COMPOSED')
  watermarkDataURL.mockResolvedValue('data:image/png;base64,QQ==')
})

afterEach(() => {
  vi.useRealTimers()
})

describe('LedgerCashflow.vue 追踪页', () => {
  it('渲染年度指标、桑基图、收入 12 月卡片与支出项目列表', async () => {
    getCashflow.mockResolvedValue(summaryFixture([incomeEntry, mortgageEntry]))
    const wrapper = await mountView()

    expect(getCashflow).toHaveBeenCalledWith(year)
    // 年份下拉从 2019 年起，并包含下一年度，便于提前编排来年预算。
    const nextYear = String(today.getFullYear() + 1)
    const yearOptions = wrapper.find('[data-test="cashflow-year"]').findAll('option')
    expect(yearOptions.some((option) => option.text() === `${nextYear} 年`)).toBe(true)
    expect(yearOptions.some((option) => option.text() === '2019 年')).toBe(true)
    expect(yearOptions.some((option) => option.text() === '2018 年')).toBe(false)
    expect(wrapper.find('[data-test="metric-help-cashflow-income"]').text()).toContain('其中被动收入')
    expect(wrapper.find('[data-test="metric-help-cashflow-expense"]').text()).toContain('其中固定支出')
    expect(wrapper.find('[data-test="metric-help-cashflow-balance"]').text()).toContain('（收入 − 支出）÷ 收入')
    expect(wrapper.find('[data-test="metric-help-cashflow-freedom"]').text()).toContain('被动收入')
    expect(wrapper.find('[data-test="metric-help-cashflow-freedom"]').text()).toContain('固定支出')
    // 已记录月份采用实际值，其余月份用预算兜底：
    // 收入 = 200,000 + 11 × 500,000；支出 = 480,000 + 11 × 500,000。
    expect(wrapper.find('[data-test="cashflow-metric-income"]').text()).toBe('57,000.00元')
    expect(wrapper.find('[data-test="cashflow-metric-expense"]').text()).toBe('59,800.00元')
    // 顶部不再展示年度结余卡片。
    expect(wrapper.find('[data-test="cashflow-metric-balance"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="cashflow-ratio-balance"]').text()).toBe('-4.91%')
    // 被动收入 3,600,000 ÷ 固定支出 (480,000 + 11 × 500,000)。
    expect(wrapper.find('[data-test="cashflow-ratio-freedom"]').text()).toBe('60.20%')
    expect(wrapper.find('[data-test="cashflow-income-tracking"]').text()).toContain('年度收入 57,000.00元')
    expect(wrapper.find('[data-test="cashflow-expense-tracking"]').text()).toContain('年度支出 59,800.00元')
    expect(wrapper.findComponent(CashflowSankey).props('summary').planned).toMatchObject({
      income_cents: 5_700_000,
      expense_cents: 5_980_000,
      passive_income_cents: 3_600_000,
      stable_expense_cents: 5_980_000,
    })
    expect(wrapper.find('[data-test="cashflow-sankey"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-chart-title"]').text()).toBe(`${year} 年度现金流`)
    expect(wrapper.find('[data-test="cashflow-setup-link"]').attributes('href')).toBe(
      `/ledger/cashflow/setup?year=${year}`,
    )

    const incomeCards = wrapper.findAll('[data-test^="cashflow-income-month-"]')
    expect(incomeCards).toHaveLength(12)
    const currentCard = wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`)
    expect(currentCard.text()).toContain('2,000.00')

    const expenseRow = wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`)
    expect(expenseRow.text()).toContain('房贷')
    // 月度项目按当月口径：当月支出 4,800、月度剩余 200（月预算 5,000）；不再展示年度预算与百分比。
    expect(expenseRow.text()).toContain(`${currentMonthNumber}月支出`)
    expect(expenseRow.text()).toContain('4,800.00元')
    expect(expenseRow.text()).toContain('月度剩余')
    expect(expenseRow.text()).toContain('200.00元')
    // 当前周期支出与周期剩余在同一行展示。
    const summaryRow = expenseRow.find(`[data-test="cashflow-expense-summary-${mortgageItem.id}"]`)
    expect(summaryRow.exists()).toBe(true)
    expect(summaryRow.find(`[data-test="cashflow-expense-spent-${mortgageItem.id}"]`).exists()).toBe(true)
    expect(summaryRow.find(`[data-test="cashflow-expense-remaining-${mortgageItem.id}"]`).exists()).toBe(true)
    expect(expenseRow.text()).not.toContain('年度预算')
    expect(expenseRow.find(`[data-test="cashflow-expense-percent-${mortgageItem.id}"]`).exists()).toBe(false)
    expect(expenseRow.find('[data-test="budget-donut"]').exists()).toBe(false)
    expect(expenseRow.find(`[data-test="cashflow-expense-progress-${mortgageItem.id}"]`).exists()).toBe(true)

    // 支出预算追踪之后展示现金流趋势。
    const trend = wrapper.find('[data-test="cashflow-trend"]')
    expect(trend.exists()).toBe(true)
    expect(trend.text()).toContain('现金流趋势')
    expect(wrapper.find('[data-test="cashflow-trend-chart"]').exists()).toBe(true)
    // 房贷指标默认关闭，可按需勾选展示。
    const mortgageToggle = wrapper.find('[data-test="cashflow-trend-toggle-mortgage"]')
    expect(mortgageToggle.attributes('aria-checked')).toBe('false')
    expect(wrapper.findComponent(CashflowTrendChart).props('showMortgage')).toBe(false)
    await mortgageToggle.trigger('click')
    await flushPromises()
    expect(mortgageToggle.attributes('aria-checked')).toBe('true')
    expect(wrapper.findComponent(CashflowTrendChart).props('showMortgage')).toBe(true)

    // 被动收入指标同样默认关闭，可按需勾选展示；且开关排在房贷之前。
    const passiveToggle = wrapper.find('[data-test="cashflow-trend-toggle-passive-income"]')
    expect(passiveToggle.attributes('aria-checked')).toBe('false')
    expect(wrapper.findComponent(CashflowTrendChart).props('showPassiveIncome')).toBe(false)
    await passiveToggle.trigger('click')
    await flushPromises()
    expect(passiveToggle.attributes('aria-checked')).toBe('true')
    expect(wrapper.findComponent(CashflowTrendChart).props('showPassiveIncome')).toBe(true)

    // 「固定支出排除房贷」开关默认关闭，勾选后透传给趋势图。
    const excludeToggle = wrapper.find('[data-test="cashflow-trend-toggle-exclude-mortgage"]')
    expect(excludeToggle.exists()).toBe(true)
    expect(excludeToggle.attributes('aria-checked')).toBe('false')
    expect(wrapper.findComponent(CashflowTrendChart).props('excludeMortgageFromFixed')).toBe(false)
    await excludeToggle.trigger('click')
    await flushPromises()
    expect(excludeToggle.attributes('aria-checked')).toBe('true')
    expect(wrapper.findComponent(CashflowTrendChart).props('excludeMortgageFromFixed')).toBe(true)

    // 桑基图与趋势图均支持全屏查看与再点击退出。
    await wrapper.find('[data-test="cashflow-chart-fullscreen"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-chart"]').attributes('data-fullscreen')).toBe('true')
    expect(wrapper.findComponent(CashflowSankey).props('fullscreen')).toBe(true)
    await wrapper.find('[data-test="cashflow-chart-fullscreen"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-chart"]').attributes('data-fullscreen')).toBe('false')

    await wrapper.find('[data-test="cashflow-trend-fullscreen"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-trend"]').attributes('data-fullscreen')).toBe('true')
    expect(wrapper.findComponent(CashflowTrendChart).props('fullscreen')).toBe(true)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-trend"]').attributes('data-fullscreen')).toBe('false')
  })

  it('年度支出项卡片按年度口径展示剩余、支出与进度', async () => {
    const yearlyItem = {
      ...mortgageItem,
      id: 7,
      kind: 'custom_expense',
      kind_label: '自定义支出',
      name: '物业费',
      amount_cents: 1_200_000,
      frequency: 'yearly' as const,
      frequency_label: '每年',
      annual_cents: 1_200_000,
      expense_type: 'other' as const,
      expense_type_label: '其他支出',
    }
    const yearlyEntry = entryFixture({
      id: 53,
      item_id: yearlyItem.id,
      direction: 'expense',
      month: `${year}-03`,
      amount_cents: 200_000,
    })
    getCashflow.mockResolvedValue({
      ...summaryFixture([yearlyEntry]),
      items: [incomeItem, rentItem, yearlyItem],
    })
    const wrapper = await mountView()

    const card = wrapper.find(`[data-test="cashflow-expense-item-${yearlyItem.id}"]`)
    expect(card.text()).toContain('年度支出')
    expect(card.text()).toContain('2,000.00元')
    expect(card.text()).toContain('年度剩余')
    expect(card.text()).toContain('10,000.00元')
    expect(card.text()).not.toContain('年度预算')
  })

  it('点击收入月份打开弹层，按默认均摊金额预填并整月保存', async () => {
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`).trigger('click')
    await flushPromises()

    const sheet = wrapper.find('[data-test="income-month-sheet"]')
    expect(sheet.exists()).toBe(true)
    expect(sheet.text()).toContain(`${year} 年 ${currentMonthNumber} 月收入`)
    expect((wrapper.find('[data-test="income-month-amount-1"]').element as HTMLInputElement).value).toBe('2000')
    expect((wrapper.find('[data-test="income-month-amount-2"]').element as HTMLInputElement).value).toBe('3000')
    expect(wrapper.find('[data-test="income-month-total"]').text()).toBe('5,000.00元')

    await wrapper.find('[data-test="income-month-amount-1"]').setValue('2222.22')
    await flushPromises()
    expect(wrapper.find('[data-test="income-month-total"]').text()).toBe('5,222.22元')

    await wrapper.find('[data-test="income-month-submit"]').trigger('click')
    await flushPromises()

    expect(saveCashflowIncomeMonth).toHaveBeenCalledTimes(1)
    expect(saveCashflowIncomeMonth).toHaveBeenCalledWith(currentMonth, {
      items: [
        { item_id: incomeItem.id, amount_cents: 222_222 },
        { item_id: rentItem.id, amount_cents: 300_000 },
      ],
    })
    expect(wrapper.find('[data-test="income-month-sheet"]').exists()).toBe(false)
    expect(getCashflow).toHaveBeenCalledTimes(trendYearCount * 2)
  })

  it('收入金额改为 0 时按 0 元保存，非法金额则拦截', async () => {
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`).trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="income-month-amount-1"]').setValue('0')
    await wrapper.find('[data-test="income-month-submit"]').trigger('click')
    await flushPromises()

    expect(saveCashflowIncomeMonth).toHaveBeenCalledWith(currentMonth, {
      items: [
        { item_id: incomeItem.id, amount_cents: 0 },
        { item_id: rentItem.id, amount_cents: 300_000 },
      ],
    })

    saveCashflowIncomeMonth.mockClear()
    await wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`).trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="income-month-amount-1"]').setValue('abc')
    await wrapper.find('[data-test="income-month-submit"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="income-month-error"]').text()).toContain('金额')
    expect(saveCashflowIncomeMonth).not.toHaveBeenCalled()
  })

  it('未来月份不可记录', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date(Number(year), 5, 15))
    const wrapper = await mountView()

    const future = wrapper.find(`[data-test="cashflow-income-month-${year}-07"]`)
    expect(future.text()).toContain('未到月份')
    expect(future.attributes('disabled')).toBeDefined()

    // 过去的月份仍可打开弹层。
    await wrapper.find(`[data-test="cashflow-income-month-${year}-05"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="income-month-sheet"]').text()).toContain(`${year} 年 5 月收入`)
  })

  it('支出项目弹层按年/月切换预算、已支出与结余', async () => {
    getCashflow.mockResolvedValue(summaryFixture([mortgageEntry]))
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()

    const sheet = wrapper.find('[data-test="expense-item-sheet"]')
    expect(sheet.exists()).toBe(true)
    expect(wrapper.find('[data-test="expense-sheet-name"]').text()).toBe('房贷')
    // 默认按年度展示。
    expect(wrapper.find('[data-test="expense-sheet-budget-value"]').text()).toBe('60,000.00元')
    expect(wrapper.find('[data-test="expense-sheet-spent"]').text()).toBe('4,800.00元')
    expect(wrapper.find('[data-test="expense-sheet-remaining"]').text()).toBe('55,200.00元')
    expect(wrapper.findAll('[data-test="expense-record-row"]')).toHaveLength(1)
    expect(sheet.text()).toContain('本月还款')
    // 弹层内保留圆环展示。
    expect(sheet.find('[data-test="budget-donut"]').exists()).toBe(true)

    // 季度维度已移除，只保留月/年。
    expect(wrapper.find('[data-test="expense-period-quarter"]').exists()).toBe(false)

    await wrapper.find('[data-test="expense-period-month"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-sheet-month"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="expense-sheet-budget-value"]').text()).toBe('5,000.00元')
    expect(wrapper.find('[data-test="expense-sheet-remaining"]').text()).toBe('200.00元')

    await wrapper.find('[data-test="expense-period-year"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-sheet-budget-value"]').text()).toBe('60,000.00元')
    expect(wrapper.find('[data-test="expense-sheet-remaining"]').text()).toBe('55,200.00元')
  })

  it('支出项目弹层月度标签页金额统一按元展示', async () => {
    const largeItem = { ...mortgageItem, annual_cents: 21_840_000 }
    const largeEntry = entryFixture({
      id: 55,
      item_id: largeItem.id,
      direction: 'expense',
      month: currentMonth,
      amount_cents: 1_720_000,
    })
    getCashflow.mockResolvedValue({
      ...summaryFixture([largeEntry]),
      items: [incomeItem, rentItem, largeItem],
    })
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${largeItem.id}"]`).trigger('click')
    await flushPromises()
    // 年度标签页金额统一以「元」展示。
    expect(wrapper.find('[data-test="expense-sheet-budget-value"]').text()).toBe('218,400.00元')

    await wrapper.find('[data-test="expense-period-month"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-sheet-spent"]').text()).toBe('17,200.00元')
    expect(wrapper.find('[data-test="expense-sheet-budget-value"]').text()).toBe('18,200.00元')
    expect(wrapper.find('[data-test="expense-sheet-remaining"]').text()).toBe('1,000.00元')
    expect(wrapper.find('[data-test="expense-record-row"]').text()).toContain('17,200.00元')
    expect(wrapper.find('[data-test="expense-item-sheet"]').text()).not.toContain('万')
  })

  it('支出弹层内新增一笔记录并刷新', async () => {
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-sheet-empty"]').exists()).toBe(true)

    await wrapper.find('[data-test="expense-add-record"]').trigger('click')
    await flushPromises()
    const dialog = wrapper.find('[data-test="expense-record-dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.text()).toContain('房贷')

    await wrapper.find('[data-test="expense-record-amount"]').setValue('123.45')
    await wrapper.find('[data-test="expense-record-note"]').setValue('超市采购')
    await wrapper.find('[data-test="expense-record-submit"]').trigger('click')
    await flushPromises()

    expect(createCashflowEntry).toHaveBeenCalledTimes(1)
    expect(createCashflowEntry).toHaveBeenCalledWith(mortgageItem.id, {
      month: currentMonth,
      amount_cents: 12_345,
      note: '超市采购',
    })
    expect(wrapper.find('[data-test="expense-record-dialog"]').exists()).toBe(false)
    expect(getCashflow).toHaveBeenCalledTimes(trendYearCount * 2)
  })

  it('修改自动生成的月度支出记录并刷新', async () => {
    const autoEntry = entryFixture({
      id: 53,
      item_id: mortgageItem.id,
      direction: 'expense',
      amount_cents: 500_000,
      note: '自动生成',
      version: 2,
    })
    getCashflow.mockResolvedValue(summaryFixture([autoEntry]))
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="expense-record-row"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-record-amount"]').element).toHaveProperty('value', '5,000.00')
    expect(wrapper.find('[data-test="expense-record-note"]').element).toHaveProperty('value', '')

    await wrapper.find('[data-test="expense-record-amount"]').setValue('432.10')
    await wrapper.find('[data-test="expense-record-note"]').setValue('实际还款')
    await wrapper.find('[data-test="expense-record-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowEntry).toHaveBeenCalledWith(53, {
      month: currentMonth,
      amount_cents: 43_210,
      note: '实际还款',
      version: 2,
    })
    expect(createCashflowEntry).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="expense-record-dialog"]').exists()).toBe(false)
    expect(getCashflow).toHaveBeenCalledTimes(trendYearCount * 2)
  })

  it('修改月度支出记录允许金额为 0 并提交', async () => {
    const autoEntry = entryFixture({
      id: 53,
      item_id: mortgageItem.id,
      direction: 'expense',
      amount_cents: 500_000,
      note: '自动生成',
      version: 2,
    })
    getCashflow.mockResolvedValue(summaryFixture([autoEntry]))
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="expense-record-row"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="expense-record-amount"]').setValue('0')
    await wrapper.find('[data-test="expense-record-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowEntry).toHaveBeenCalledWith(53, {
      month: currentMonth,
      amount_cents: 0,
      note: '',
      version: 2,
    })
    expect(wrapper.find('[data-test="expense-record-error"]').exists()).toBe(false)
  })

  it('仅修改自动生成的支出记录金额后展示修改后的实际记录且不再显示自动生成', async () => {
    const autoEntry = entryFixture({
      id: 53,
      item_id: mortgageItem.id,
      direction: 'expense',
      amount_cents: 500_000,
      note: '自动生成',
      version: 2,
    })
    let entries = [autoEntry]
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture(entries) : summaryFixture([], requested),
    )
    updateCashflowEntry.mockImplementation(
      async (_id: number, payload: { amount_cents: number; note?: string; version?: number }) => {
        entries = [{
          ...autoEntry,
          amount_cents: payload.amount_cents,
          note: payload.note ?? '',
          version: (payload.version ?? autoEntry.version) + 1,
        }]
        return entries[0]
      },
    )
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-record-row"]').text()).toContain('自动生成')

    await wrapper.find('[data-test="expense-record-row"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-record-note"]').element).toHaveProperty('value', '')
    await wrapper.find('[data-test="expense-record-amount"]').setValue('432.10')
    await wrapper.find('[data-test="expense-record-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowEntry).toHaveBeenCalledWith(53, {
      month: currentMonth,
      amount_cents: 43_210,
      note: '',
      version: 2,
    })
    const row = wrapper.find('[data-test="expense-record-row"]')
    expect(row.text()).toContain('432.10')
    expect(row.text()).not.toContain('自动生成')
  })

  it('手动更新自动生成的月度支出记录后，趋势图固定支出同步刷新', async () => {
    const autoEntry = entryFixture({
      id: 53,
      item_id: mortgageItem.id,
      direction: 'expense',
      amount_cents: 500_000,
      note: '自动生成',
      version: 2,
    })
    let entries = [autoEntry]
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture(entries) : summaryFixture([], requested),
    )
    updateCashflowEntry.mockImplementation(async () => {
      entries = [{ ...autoEntry, amount_cents: 43_210, note: '实际还款', version: 3 }]
      return entries[0]
    })
    const wrapper = await mountView()
    const trendPoint = () =>
      (wrapper.findComponent(CashflowTrendChart).props('points') as {
        month: string
        fixedExpenseCents: number | null
        mortgageCents: number | null
      }[]).find((point) => point.month === currentMonth)
    expect(trendPoint()?.fixedExpenseCents).toBe(500_000)
    expect(trendPoint()?.mortgageCents).toBe(500_000)

    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="expense-record-row"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="expense-record-amount"]').setValue('432.10')
    await wrapper.find('[data-test="expense-record-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowEntry).toHaveBeenCalledWith(53, {
      month: currentMonth,
      amount_cents: 43_210,
      note: '',
      version: 2,
    })
    expect(trendPoint()?.fixedExpenseCents).toBe(43_210)
    expect(trendPoint()?.mortgageCents).toBe(43_210)
  })

  it('趋势图房贷序列优先使用月度房贷记录，未记录月份按预算回退', async () => {
    const recordedMonth = `${year}-02`
    const fallbackMonth = `${year}-03`
    const mortgageRecord = entryFixture({
      id: 54,
      item_id: mortgageItem.id,
      direction: 'expense',
      month: recordedMonth,
      amount_cents: 450_000,
      note: '自动生成',
    })
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture([mortgageRecord]) : summaryFixture([], requested),
    )
    const wrapper = await mountView()
    const points = wrapper.findComponent(CashflowTrendChart).props('points') as {
      month: string
      mortgageCents: number | null
    }[]
    const byMonth = new Map(points.map((point) => [point.month, point]))

    expect(byMonth.get(recordedMonth)?.mortgageCents).toBe(450_000)
    expect(byMonth.get(fallbackMonth)?.mortgageCents).toBe(500_000)
  })

  it('趋势图被动收入序列只统计被动收入项，优先使用实际记录，未记录月份按预算回退', async () => {
    const recordedMonth = `${year}-02`
    const fallbackMonth = `${year}-03`
    const passiveRecord = entryFixture({
      id: 55,
      item_id: rentItem.id,
      direction: 'income',
      month: recordedMonth,
      amount_cents: 280_000,
    })
    const salaryRecord = entryFixture({
      id: 56,
      item_id: incomeItem.id,
      direction: 'income',
      month: fallbackMonth,
      amount_cents: 200_000,
    })
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture([passiveRecord, salaryRecord]) : summaryFixture([], requested),
    )
    const wrapper = await mountView()
    const points = wrapper.findComponent(CashflowTrendChart).props('points') as {
      month: string
      passiveIncomeCents: number | null
    }[]
    const byMonth = new Map(points.map((point) => [point.month, point]))

    expect(byMonth.get(recordedMonth)?.passiveIncomeCents).toBe(280_000)
    expect(byMonth.get(fallbackMonth)?.passiveIncomeCents).toBe(300_000)
  })

  it('手动更新自动生成的月度收入记录后，趋势图收入同步刷新', async () => {
    const salaryEntry = entryFixture({
      id: 51,
      item_id: incomeItem.id,
      direction: 'income',
      amount_cents: 200_000,
      note: '自动生成',
    })
    const rentEntry = entryFixture({
      id: 52,
      item_id: rentItem.id,
      direction: 'income',
      amount_cents: 300_000,
      note: '自动生成',
    })
    let entries = [salaryEntry, rentEntry]
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture(entries) : summaryFixture([], requested),
    )
    saveCashflowIncomeMonth.mockImplementation(async () => {
      entries = [
        { ...salaryEntry, amount_cents: 222_222, note: '实际工资', version: 2 },
        rentEntry,
      ]
      return entries
    })
    const wrapper = await mountView()
    const trendPoint = () =>
      (wrapper.findComponent(CashflowTrendChart).props('points') as {
        month: string
        incomeCents: number | null
      }[]).find((point) => point.month === currentMonth)
    expect(trendPoint()?.incomeCents).toBe(500_000)

    await wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`).trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="income-month-amount-1"]').setValue('2222.22')
    await wrapper.find('[data-test="income-month-submit"]').trigger('click')
    await flushPromises()

    expect(saveCashflowIncomeMonth).toHaveBeenCalledWith(currentMonth, {
      items: [
        { item_id: incomeItem.id, amount_cents: 222_222 },
        { item_id: rentItem.id, amount_cents: 300_000 },
      ],
    })
    expect(trendPoint()?.incomeCents).toBe(522_222)
  })

  it('收入记录为 0 时趋势图与弹层均保持 0，不回退预算默认值', async () => {
    const zeroRent = entryFixture({
      id: 57,
      item_id: rentItem.id,
      direction: 'income',
      month: currentMonth,
      amount_cents: 0,
      version: 3,
    })
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture([zeroRent]) : summaryFixture([], requested),
    )
    const wrapper = await mountView()
    const point = (
      wrapper.findComponent(CashflowTrendChart).props('points') as {
        month: string
        incomeCents: number | null
        passiveIncomeCents: number | null
      }[]
    ).find((item) => item.month === currentMonth)

    expect(point?.incomeCents).toBe(0)
    expect(point?.passiveIncomeCents).toBe(0)
    expect(wrapper.find('[data-test="cashflow-metric-income"]').text()).toBe('55,000.00元')
    expect(wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`).text()).toContain('0.00元')

    await wrapper.find(`[data-test="cashflow-income-month-${currentMonth}"]`).trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-test="income-month-amount-2"]').element as HTMLInputElement).value).toBe('0')
    expect(wrapper.find('[data-test="income-month-total"]').text()).toBe('2,000.00元')
  })

  it('支出记录金额非法时提示且不发请求', async () => {
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-item-${mortgageItem.id}"]`).trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="expense-add-record"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="expense-record-amount"]').setValue('abc')
    await wrapper.find('[data-test="expense-record-submit"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="expense-record-error"]').text()).toContain('不小于 0')
    expect(createCashflowEntry).not.toHaveBeenCalled()
  })

  it('可切换到下一年度并展示该年度独立的预算数据', async () => {
    const nextYear = String(today.getFullYear() + 1)
    const nextMortgage = { ...mortgageItem, id: 4, year: nextYear, name: '明年房贷' }
    getCashflow.mockImplementation(async (requested: string) =>
      requested === nextYear
        ? { ...summaryFixture([], nextYear), items: [nextMortgage] }
        : summaryFixture(),
    )
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="cashflow-expense-item-3"]').text()).toContain('房贷')

    await wrapper.find('[data-test="cashflow-year"]').setValue(nextYear)
    await flushPromises()

    expect(getCashflow).toHaveBeenCalledWith(nextYear)
    expect(wrapper.find('[data-test="cashflow-chart-title"]').text()).toBe(`${nextYear} 年度现金流`)
    expect(wrapper.find('[data-test="cashflow-expense-item-3"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="cashflow-expense-item-4"]').text()).toContain('明年房贷')
  })

  it('切换隐藏金额后指标与追踪区同步脱敏', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-mode-hidden"]').trigger('click')
    await flushPromises()
    expect(useLedgerPrivacy().hidden.value).toBe(true)
    expect(wrapper.find('[data-test="cashflow-metric-income"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="cashflow-ratio-freedom"]').text()).toBe('••')
    expect(wrapper.find('[data-test="cashflow-expense-item-3"]').text()).toContain('••••••')
    // 趋势图只有百分比、没有金额，隐藏金额时仍正常展示。
    expect(wrapper.find('[data-test="cashflow-trend-chart"]').exists()).toBe(true)
  })

  it('导出图表生成带水印的图片', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-download"]').trigger('click')
    await flushPromises()
    expect(composeCashflowImage).toHaveBeenCalledWith('data:image/png;base64,QQ==', {
      year,
      incomeCents: 6_000_000,
      expenseCents: 6_000_000,
      balanceRate: 0,
      financialFreedom: 0.6,
      hidden: false,
    })
    expect(watermarkDataURL).toHaveBeenCalledWith('data:image/png;base64,COMPOSED')
    expect(downloadBlob).toHaveBeenCalled()

    // 年度趋势图同样可下载，文件名带当前年度。
    await wrapper.find('[data-test="cashflow-trend-download"]').trigger('click')
    await flushPromises()
    expect(downloadBlob).toHaveBeenCalledTimes(2)
    expect(downloadBlob.mock.calls[1][1]).toBe(`现金流趋势-${year}.png`)
  })

  it('无预算项时展示空态与设置入口', async () => {
    const empty = summaryFixture()
    empty.items = []
    empty.planned.income_cents = 0
    empty.planned.expense_cents = 0
    getCashflow.mockResolvedValue(empty)
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="cashflow-sankey-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-sankey-empty"]').text()).toContain('还没有收入或支出预算')
    // 空态里带前往设置页的引导按钮，而不是只剩一块空白。
    const setup = wrapper.find('[data-test="cashflow-sankey-empty-setup"]')
    expect(setup.exists()).toBe(true)
    expect(setup.text()).toContain('去设置预算')
    expect(setup.attributes('href')).toContain('/ledger/cashflow/setup')
    expect(wrapper.find('[data-test="cashflow-tracking-empty"]').text()).toContain('设置项目')
    expect(wrapper.find('[data-test="cashflow-income-tracking"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="cashflow-expense-tracking"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="cashflow-download"]').attributes('disabled')).toBeDefined()
  })

  it('未同意隐私告知时展示同意入口并跳过加载', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="cashflow-consent-banner"]').exists()).toBe(true)
    expect(getCashflow).not.toHaveBeenCalled()

    acceptConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-01-01T00:00:00Z' })
    await wrapper.find('[data-test="cashflow-consent-banner"] button').trigger('click')
    await flushPromises()
    expect(acceptConsent).toHaveBeenCalledWith('v1')
    expect(getCashflow).toHaveBeenCalledWith(year)
  })
})
