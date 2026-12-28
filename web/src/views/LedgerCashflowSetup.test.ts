import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerCashflowSetup from './LedgerCashflowSetup.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'

const {
  getMeta,
  getConsent,
  acceptConsent,
  listMembers,
  getCashflow,
  createCashflowItem,
  updateCashflowItem,
  deleteCashflowItem,
  reorderCashflowItems,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  acceptConsent: vi.fn(),
  listMembers: vi.fn(),
  getCashflow: vi.fn(),
  createCashflowItem: vi.fn(),
  updateCashflowItem: vi.fn(),
  deleteCashflowItem: vi.fn(),
  reorderCashflowItems: vi.fn(),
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
    createCashflowItem,
    updateCashflowItem,
    deleteCashflowItem,
    reorderCashflowItems,
  }
})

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

const baseItem = {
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

const salary = { ...baseItem, id: 1 }
const bonus = { ...baseItem, id: 2, kind: 'bonus', kind_label: '奖金', name: '年终奖', annual_cents: 1_200_000, amount_cents: 1_200_000, sort_order: 1 }
const mortgage = {
  ...baseItem,
  id: 3,
  direction: 'expense' as const,
  kind: 'mortgage',
  kind_label: '房贷',
  icon: '🏠',
  name: '房贷',
  amount_cents: 500_000,
  frequency: 'monthly' as const,
  frequency_label: '每月',
  annual_cents: 6_000_000,
  expense_type: 'stable' as const,
  expense_type_label: '固定支出',
  sort_order: 2,
}

function summaryFixture() {
  return {
    year: String(new Date().getFullYear()),
    items: [salary, bonus, mortgage],
    planned: {
      income_cents: 3_600_000,
      expense_cents: 6_000_000,
      balance_cents: -2_400_000,
      balance_rate: -0.67,
      passive_income_cents: 0,
      stable_expense_cents: 6_000_000,
      financial_freedom: 0,
    },
    months: [],
  }
}

function buildRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/ledger/cashflow', name: 'ledger-cashflow', component: { template: '<div />' } },
      { path: '/ledger/cashflow/setup', name: 'ledger-cashflow-setup', component: LedgerCashflowSetup },
      { path: '/ledger', name: 'ledger-dashboard', component: { template: '<div />' } },
    ],
  })
}

async function mountView() {
  const router = buildRouter()
  router.push('/ledger/cashflow/setup')
  await router.isReady()
  const wrapper = mount(LedgerCashflowSetup, { global: { plugins: [router] } })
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
    createCashflowItem,
    updateCashflowItem,
    deleteCashflowItem,
    reorderCashflowItems,
  }).forEach((fn) => fn.mockReset())

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-01-01T00:00:00Z' })
  listMembers.mockResolvedValue([])
  getCashflow.mockResolvedValue(summaryFixture())
  createCashflowItem.mockResolvedValue({ ...mortgage, id: 9 })
  updateCashflowItem.mockResolvedValue({ ...mortgage, version: 2 })
  deleteCashflowItem.mockResolvedValue(undefined)
  reorderCashflowItems.mockResolvedValue(undefined)
})

describe('LedgerCashflowSetup.vue 设置页', () => {
  it('默认展示收入预估、合计与项目列表', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="cashflow-setup-total"]').text()).toContain('36,000.00元')
    expect(wrapper.find('[data-test="cashflow-item-1"]').text()).toContain('工资')
    expect(wrapper.find('[data-test="cashflow-item-1"]').text()).toContain('每年')
    expect(wrapper.find('[data-test="cashflow-item-1"]').text()).toContain('24,000.00元')
    expect(wrapper.find('[data-test="cashflow-item-3"]').exists()).toBe(false)
  })

  it('年份下拉包含 2019 年与下一年，切换后按该年度加载', async () => {
    const wrapper = await mountView()
    const nextYear = String(new Date().getFullYear() + 1)
    const options = wrapper.find('[data-test="cashflow-setup-year"]').findAll('option')
    expect(options.some((option) => option.text() === `${nextYear} 年`)).toBe(true)
    expect(options.some((option) => option.text() === '2020 年')).toBe(true)
    expect(options.some((option) => option.text() === '2019 年')).toBe(true)
    expect(options.some((option) => option.text() === '2018 年')).toBe(false)

    await wrapper.find('[data-test="cashflow-setup-year"]').setValue(nextYear)
    await flushPromises()
    expect(getCashflow).toHaveBeenLastCalledWith(nextYear)
  })

  it('切换到支出预估后展示支出项目与支出子类', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-setup-tab-expense"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-setup-total"]').text()).toContain('60,000.00元')
    expect(wrapper.find('[data-test="cashflow-item-3"]').text()).toContain('固定支出')
    expect(wrapper.find('[data-test="cashflow-add-mortgage"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-add-salary"]').exists()).toBe(false)
  })

  it('收入项对话框的频率不含每季，支出项仍保留每季', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-add-salary"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="cashflow-frequency-yearly"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-frequency-monthly"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-frequency-quarterly"]').exists()).toBe(false)

    await wrapper.find('[data-test="cashflow-item-dialog"] button[aria-label="关闭"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="cashflow-setup-tab-expense"]').trigger('click')
    await wrapper.find('[data-test="cashflow-add-mortgage"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-frequency-quarterly"]').exists()).toBe(true)
  })

  it('添加支出项目按子类默认频率与支出类型提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-setup-tab-expense"]').trigger('click')
    await wrapper.find('[data-test="cashflow-add-mortgage"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="cashflow-item-dialog"]').exists()).toBe(true)
    // 名称默认取子类名，频率默认每月（12 期），支出类型默认稳定。
    expect((wrapper.find('[data-test="cashflow-item-name"]').element as HTMLInputElement).value).toBe('房贷')
    await wrapper.find('[data-test="cashflow-item-amount"]').setValue('5000')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-item-annual"]').text()).toContain('60,000.00元')

    await wrapper.find('[data-test="cashflow-item-submit"]').trigger('click')
    await flushPromises()

    expect(createCashflowItem).toHaveBeenCalledWith({
      year: String(new Date().getFullYear()),
      direction: 'expense',
      kind: 'mortgage',
      name: '房贷',
      amount_cents: 500_000,
      frequency: 'monthly',
      expense_type: 'stable',
      is_passive: false,
    })
    expect(getCashflow).toHaveBeenCalledTimes(2)
  })

  it('编辑项目回填并携带版本号提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-item-1"] button').trigger('click')
    await flushPromises()

    expect((wrapper.find('[data-test="cashflow-item-name"]').element as HTMLInputElement).value).toBe('工资')
    await wrapper.find('[data-test="cashflow-item-name"]').setValue('工资（税后）')
    await wrapper.find('[data-test="cashflow-item-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowItem).toHaveBeenCalledWith(1, {
      year: String(new Date().getFullYear()),
      direction: 'income',
      kind: 'salary',
      name: '工资（税后）',
      amount_cents: 2_400_000,
      frequency: 'yearly',
      expense_type: '',
      is_passive: false,
    }, 1)
  })

  it('自定义收入可勾选计入被动收入', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-add-custom_income"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="cashflow-item-name"]').setValue('利息')
    await wrapper.find('[data-test="cashflow-item-amount"]').setValue('100')
    await wrapper.find('[data-test="cashflow-item-passive-toggle"]').trigger('click')
    await wrapper.find('[data-test="cashflow-item-submit"]').trigger('click')
    await flushPromises()

    expect(createCashflowItem).toHaveBeenCalledWith({
      year: String(new Date().getFullYear()),
      direction: 'income',
      kind: 'custom_income',
      name: '利息',
      amount_cents: 10_000,
      frequency: 'monthly',
      expense_type: '',
      is_passive: true,
    })
  })

  it('同方向内上下移动按全局顺序提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-item-down-1"]').trigger('click')
    await flushPromises()

    expect(reorderCashflowItems).toHaveBeenCalledWith([2, 1, 3])
    expect(getCashflow).toHaveBeenCalledTimes(2)
  })

  it('删除项目需二次确认', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-item-remove-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('删除这个项目？')

    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()
    expect(deleteCashflowItem).toHaveBeenCalledWith(1)
    expect(getCashflow).toHaveBeenCalledTimes(2)
  })

  it('空列表提示从子类添加，并支持返回追踪页', async () => {
    getCashflow.mockResolvedValue({ ...summaryFixture(), items: [] })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="cashflow-setup-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-setup-next"]').attributes('href')).toBe(
      `/ledger/cashflow?year=${new Date().getFullYear()}`,
    )
  })

  it('未同意隐私告知时禁用添加入口', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="cashflow-setup-consent-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="cashflow-add-salary"]').attributes('disabled')).toBeDefined()
    expect(getCashflow).not.toHaveBeenCalled()
  })

  it('编辑月度支出预算允许输入 0 并提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-setup-tab-expense"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="cashflow-item-3"] button').trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="cashflow-item-amount"]').setValue('0')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-item-annual"]').text()).toContain('0.00元')
    expect(wrapper.find('[data-test="cashflow-item-submit"]').attributes('disabled')).toBeUndefined()

    await wrapper.find('[data-test="cashflow-item-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowItem).toHaveBeenCalledWith(3, {
      year: String(new Date().getFullYear()),
      direction: 'expense',
      kind: 'mortgage',
      name: '房贷',
      amount_cents: 0,
      frequency: 'monthly',
      expense_type: 'stable',
      is_passive: false,
    }, 1)
  })

  it('编辑年度支出预算允许输入 0 并提交', async () => {
    const yearlyExpense = {
      ...mortgage,
      id: 4,
      name: '物业费',
      amount_cents: 120_000,
      frequency: 'yearly' as const,
      frequency_label: '每年',
      annual_cents: 120_000,
    }
    getCashflow.mockResolvedValue({ ...summaryFixture(), items: [salary, bonus, mortgage, yearlyExpense] })
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-setup-tab-expense"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="cashflow-item-4"] button').trigger('click')
    await flushPromises()

    const input = wrapper.find('[data-test="cashflow-item-amount"]')
    expect((input.element as HTMLInputElement).value).toBe('1200.00')
    await input.setValue('0')
    await flushPromises()
    expect(wrapper.find('[data-test="cashflow-item-annual"]').text()).toContain('0.00元')

    await wrapper.find('[data-test="cashflow-item-submit"]').trigger('click')
    await flushPromises()

    expect(updateCashflowItem).toHaveBeenCalledWith(4, expect.objectContaining({
      direction: 'expense',
      frequency: 'yearly',
      amount_cents: 0,
    }), 1)
  })

  it('收入项目金额为 0 时仍阻止提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-add-salary"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="cashflow-item-name"]').setValue('工资')
    await wrapper.find('[data-test="cashflow-item-amount"]').setValue('0')
    await flushPromises()

    expect(wrapper.find('[data-test="cashflow-item-submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-test="cashflow-item-annual"]').text()).toContain('—')
  })

  it('名称或金额缺失时阻止提交并提示', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="cashflow-add-salary"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="cashflow-item-name"]').setValue('')
    // 按钮 disabled 时不触发 click，这里直接断言禁用态与提示文案存在。
    expect(wrapper.find('[data-test="cashflow-item-submit"]').attributes('disabled')).toBeDefined()
    await wrapper.find('[data-test="cashflow-item-amount"]').setValue('abc')
    expect(wrapper.find('[data-test="cashflow-item-annual"]').text()).toContain('—')
  })
})
