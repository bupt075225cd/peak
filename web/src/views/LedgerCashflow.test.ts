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
  saveCashflowExpenseMonth,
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
  saveCashflowExpenseMonth: vi.fn(),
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
    saveCashflowExpenseMonth,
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
    saveCashflowExpenseMonth,
    composeCashflowImage,
    downloadBlob,
    watermarkDataURL,
  }).forEach((fn) => fn.mockReset())

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-01-01T00:00:00Z' })
  listMembers.mockResolvedValue([])
  getCashflow.mockResolvedValue(summaryFixture())
  saveCashflowIncomeMonth.mockResolvedValue([])
  saveCashflowExpenseMonth.mockResolvedValue([])
  composeCashflowImage.mockResolvedValue('data:image/png;base64,COMPOSED')
  watermarkDataURL.mockResolvedValue('data:image/png;base64,QQ==')
})

afterEach(() => {
  vi.useRealTimers()
})

describe('LedgerCashflow.vue 追踪页', () => {
  it('渲染年度指标、桑基图、收入与支出 12 月卡片', async () => {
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

    const expenseCards = wrapper.findAll('[data-test^="cashflow-expense-month-"]')
    expect(expenseCards).toHaveLength(12)
    const currentExpenseCard = wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`)
    expect(currentExpenseCard.text()).toContain(`${currentMonthNumber} 月`)
    expect(
      currentExpenseCard.find(`[data-test="cashflow-expense-total-${currentMonth}"]`).text(),
    ).toBe('4,800.00元')

    // 支出追踪之后展示现金流趋势。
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

  it('点击支出月份打开弹层，按已保存记录或月度预算预填并整月保存', async () => {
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
    getCashflow.mockResolvedValue({
      ...summaryFixture([mortgageEntry]),
      items: [incomeItem, rentItem, mortgageItem, yearlyItem],
    })
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).trigger('click')
    await flushPromises()

    const sheet = wrapper.find('[data-test="expense-month-sheet"]')
    expect(sheet.exists()).toBe(true)
    expect(sheet.text()).toContain(`${year} 年 ${currentMonthNumber} 月支出`)
    // 支出项较多时列表区域单独滚动，提交按钮保持可见。
    const body = wrapper.find('[data-test="expense-month-body"]')
    expect(body.classes()).toContain('overflow-y-auto')
    expect(body.find('[data-test="expense-month-submit"]').exists()).toBe(false)
    expect(
      (wrapper.find(`[data-test="expense-month-amount-${mortgageItem.id}"]`).element as HTMLInputElement).value,
    ).toBe('4800')
    expect(
      (wrapper.find(`[data-test="expense-month-amount-${yearlyItem.id}"]`).element as HTMLInputElement).value,
    ).toBe('1000')
    expect(wrapper.find('[data-test="expense-month-total"]').text()).toBe('5,800.00元')

    await wrapper.find(`[data-test="expense-month-amount-${mortgageItem.id}"]`).setValue('4321.50')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-month-total"]').text()).toBe('5,321.50元')

    await wrapper.find('[data-test="expense-month-submit"]').trigger('click')
    await flushPromises()

    expect(saveCashflowExpenseMonth).toHaveBeenCalledTimes(1)
    expect(saveCashflowExpenseMonth).toHaveBeenCalledWith(currentMonth, {
      items: [
        { item_id: mortgageItem.id, amount_cents: 432_150 },
        { item_id: yearlyItem.id, amount_cents: 100_000 },
      ],
    })
    expect(wrapper.find('[data-test="expense-month-sheet"]').exists()).toBe(false)
    expect(getCashflow).toHaveBeenCalledTimes(trendYearCount * 2)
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
    const futureExpense = wrapper.find(`[data-test="cashflow-expense-month-${year}-07"]`)
    expect(futureExpense.text()).toContain('未到月份')
    expect(futureExpense.attributes('disabled')).toBeDefined()

    // 过去的月份仍可打开弹层。
    await wrapper.find(`[data-test="cashflow-income-month-${year}-05"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="income-month-sheet"]').text()).toContain(`${year} 年 5 月收入`)
    await wrapper.find(`[data-test="cashflow-expense-month-${year}-05"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-month-sheet"]').text()).toContain(`${year} 年 5 月支出`)
  })

  it('支出金额改为 0 按 0 元保存，非法金额则拦截且可关闭弹层', async () => {
    getCashflow.mockResolvedValue(summaryFixture([mortgageEntry]))
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).trigger('click')
    await flushPromises()

    await wrapper.find(`[data-test="expense-month-amount-${mortgageItem.id}"]`).setValue('0')
    await wrapper.find('[data-test="expense-month-submit"]').trigger('click')
    await flushPromises()

    expect(saveCashflowExpenseMonth).toHaveBeenCalledWith(currentMonth, {
      items: [{ item_id: mortgageItem.id, amount_cents: 0 }],
    })
    expect(wrapper.find('[data-test="expense-month-sheet"]').exists()).toBe(false)

    saveCashflowExpenseMonth.mockClear()
    await wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).trigger('click')
    await flushPromises()
    await wrapper.find(`[data-test="expense-month-amount-${mortgageItem.id}"]`).setValue('abc')
    await wrapper.find('[data-test="expense-month-submit"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="expense-month-error"]').text()).toContain('金额')
    expect(saveCashflowExpenseMonth).not.toHaveBeenCalled()

    await wrapper.find('[data-test="expense-month-close"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="expense-month-sheet"]').exists()).toBe(false)
  })

  it('支出整月保存失败时保留弹层并提示错误', async () => {
    saveCashflowExpenseMonth.mockRejectedValue(new Error('网络异常'))
    const wrapper = await mountView()
    await wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="expense-month-submit"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="expense-month-error"]').text()).toContain('保存支出失败')
    expect(wrapper.find('[data-test="expense-month-sheet"]').exists()).toBe(true)
  })

  it('同月多笔历史支出按合计预填，整月保存后刷新卡片与趋势图', async () => {
    const autoEntry = entryFixture({
      id: 53,
      item_id: mortgageItem.id,
      direction: 'expense',
      amount_cents: 500_000,
      note: '自动生成',
      version: 2,
    })
    const extraEntry = entryFixture({
      id: 54,
      item_id: mortgageItem.id,
      direction: 'expense',
      amount_cents: 100_000,
      note: '补记',
    })
    let entries = [autoEntry, extraEntry]
    getCashflow.mockImplementation(async (requested: string) =>
      requested === year ? summaryFixture(entries) : summaryFixture([], requested),
    )
    saveCashflowExpenseMonth.mockImplementation(
      async (_month: string, payload: { items: { item_id: number; amount_cents: number }[] }) => {
        const target = payload.items.find((item) => item.item_id === mortgageItem.id)
        entries = [{ ...autoEntry, amount_cents: target?.amount_cents ?? 0, note: '', version: 3 }]
        return entries
      },
    )
    const wrapper = await mountView()
    const trendPoint = () =>
      (wrapper.findComponent(CashflowTrendChart).props('points') as {
        month: string
        fixedExpenseCents: number | null
        mortgageCents: number | null
      }[]).find((point) => point.month === currentMonth)
    expect(wrapper.find(`[data-test="cashflow-expense-total-${currentMonth}"]`).text()).toBe('6,000.00元')
    expect(trendPoint()?.fixedExpenseCents).toBe(600_000)
    expect(trendPoint()?.mortgageCents).toBe(600_000)

    await wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).trigger('click')
    await flushPromises()
    expect(
      (wrapper.find(`[data-test="expense-month-amount-${mortgageItem.id}"]`).element as HTMLInputElement).value,
    ).toBe('6000')
    expect(wrapper.find('[data-test="expense-month-total"]').text()).toBe('6,000.00元')

    await wrapper.find(`[data-test="expense-month-amount-${mortgageItem.id}"]`).setValue('4321.50')
    await wrapper.find('[data-test="expense-month-submit"]').trigger('click')
    await flushPromises()

    expect(saveCashflowExpenseMonth).toHaveBeenCalledWith(currentMonth, {
      items: [{ item_id: mortgageItem.id, amount_cents: 432_150 }],
    })
    expect(wrapper.find('[data-test="expense-month-sheet"]').exists()).toBe(false)
    expect(wrapper.find(`[data-test="cashflow-expense-total-${currentMonth}"]`).text()).toBe('4,321.50元')
    expect(trendPoint()?.fixedExpenseCents).toBe(432_150)
    expect(trendPoint()?.mortgageCents).toBe(432_150)
  })

  it('没有支出项目时支出弹层禁用提交', async () => {
    getCashflow.mockResolvedValue({
      ...summaryFixture(),
      items: [incomeItem, rentItem],
    })
    const wrapper = await mountView()
    expect(wrapper.findAll('[data-test^="cashflow-expense-month-"]')).toHaveLength(12)
    await wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="expense-month-sheet"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="expense-month-submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.findAll('[data-test^="expense-month-amount-"]')).toHaveLength(0)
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

  it('可切换到下一年度并展示该年度独立的预算数据', async () => {
    const nextYear = String(today.getFullYear() + 1)
    const nextMortgage = { ...mortgageItem, id: 4, year: nextYear, name: '明年房贷' }
    getCashflow.mockImplementation(async (requested: string) =>
      requested === nextYear
        ? { ...summaryFixture([], nextYear), items: [nextMortgage] }
        : summaryFixture(),
    )
    const wrapper = await mountView()
    expect(
      (wrapper.findComponent(CashflowSankey).props('summary').items as { name: string }[]).map((item) => item.name),
    ).toContain('房贷')

    await wrapper.find('[data-test="cashflow-year"]').setValue(nextYear)
    await flushPromises()

    expect(getCashflow).toHaveBeenCalledWith(nextYear)
    expect(wrapper.find('[data-test="cashflow-chart-title"]').text()).toBe(`${nextYear} 年度现金流`)
    const sankeyNames = (
      wrapper.findComponent(CashflowSankey).props('summary').items as { name: string }[]
    ).map((item) => item.name)
    expect(sankeyNames).toContain('明年房贷')
    expect(sankeyNames).not.toContain('房贷')
    expect(wrapper.find(`[data-test="cashflow-expense-month-${nextYear}-01"]`).text()).toContain('未到月份')
  })

  it('眼睛图标隐藏金额后指标与追踪区同步脱敏', async () => {
    getCashflow.mockResolvedValue(summaryFixture([mortgageEntry]))
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="cashflow-mode-hidden"]').exists()).toBe(false)
    // 模拟点击页面左上角的眼睛图标。
    useLedgerPrivacy().hide()
    await flushPromises()
    expect(useLedgerPrivacy().hidden.value).toBe(true)
    expect(wrapper.find('[data-test="cashflow-metric-income"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="cashflow-ratio-freedom"]').text()).toBe('••')
    expect(wrapper.find(`[data-test="cashflow-expense-month-${currentMonth}"]`).text()).toContain('••••••')
    // 趋势图只有百分比、没有金额，隐藏金额时仍正常展示。
    expect(wrapper.find('[data-test="cashflow-trend-chart"]').exists()).toBe(true)
    useLedgerPrivacy().show()
    await flushPromises()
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
