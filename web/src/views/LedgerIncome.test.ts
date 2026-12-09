import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerIncome from './LedgerIncome.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'

const {
  getMeta,
  getConsent,
  acceptConsent,
  listMembers,
  getIncome,
  createIncomeEntry,
  updateIncomeEntry,
  deleteIncomeEntry,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  acceptConsent: vi.fn(),
  listMembers: vi.fn(),
  getIncome: vi.fn(),
  createIncomeEntry: vi.fn(),
  updateIncomeEntry: vi.fn(),
  deleteIncomeEntry: vi.fn(),
}))

vi.mock('../api/ledger', async () => {
  const actual = await vi.importActual<typeof import('../api/ledger')>('../api/ledger')
  return {
    ...actual,
    getMeta,
    getConsent,
    acceptConsent,
    listMembers,
    getIncome,
    createIncomeEntry,
    updateIncomeEntry,
    deleteIncomeEntry,
  }
})

const meta = {
  categories: [],
  risk_types: [],
  currencies: [],
  consent_policy_version: 'v1',
  consent_required: false,
  income_categories: [
    {
      key: 'fixed_expense',
      label: '固定支出',
      direction: 'expense',
      color: '#E9A66B',
      description: '每月稳定发生的刚性支出。',
      sub_types: [
        { key: 'mortgage', label: '房贷', is_passive: false },
        { key: 'rent', label: '房租', is_passive: false },
      ],
    },
    {
      key: 'fixed_income',
      label: '固定收入',
      direction: 'income',
      color: '#63C6A5',
      description: '可预期的经常性收入。',
      sub_types: [
        { key: 'salary', label: '工资', is_passive: false },
        { key: 'interest', label: '利息', is_passive: true },
      ],
    },
  ],
}

const entries = [
  {
    id: 1,
    year: '2026',
    occur_date: '2026-01-05',
    direction: 'income',
    category: 'fixed_income',
    category_label: '固定收入',
    sub_type: 'salary',
    sub_type_label: '工资',
    amount_cents: 1_000_000,
    note: '月薪',
    version: 1,
    updated_at: '2026-01-05T00:00:00Z',
  },
  {
    id: 2,
    year: '2026',
    occur_date: '2026-01-20',
    direction: 'expense',
    category: 'fixed_expense',
    category_label: '固定支出',
    sub_type: 'mortgage',
    sub_type_label: '房贷',
    amount_cents: 300_000,
    note: '',
    version: 1,
    updated_at: '2026-01-20T00:00:00Z',
  },
]

const summary = {
  year: '2026',
  total_income_cents: 1_000_000,
  total_expense_cents: 300_000,
  fixed_expense_cents: 300_000,
  passive_income_cents: 30_000,
  balance_cents: 700_000,
  fixed_expense_ratio: 0.3,
  surplus_ratio: 0.7,
  financial_freedom: 0.1,
  entry_count: 2,
  breakdown: [
    { category: 'fixed_income', sub_type: 'salary', label: '工资', direction: 'income', amount_cents: 1_000_000, count: 1, is_passive: false },
    { category: 'fixed_expense', sub_type: 'mortgage', label: '房贷', direction: 'expense', amount_cents: 300_000, count: 1, is_passive: false },
  ],
  entries,
}

function buildRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/ledger/income', name: 'ledger-income', component: LedgerIncome },
      { path: '/ledger', name: 'ledger-dashboard', component: { template: '<div />' } },
    ],
  })
}

async function mountView() {
  const router = buildRouter()
  router.push('/ledger/income')
  await router.isReady()
  const wrapper = mount(LedgerIncome, { global: { plugins: [router] } })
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
    getIncome,
    createIncomeEntry,
    updateIncomeEntry,
    deleteIncomeEntry,
  }).forEach((fn) => fn.mockReset())

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-01-01T00:00:00Z' })
  listMembers.mockResolvedValue([])
  getIncome.mockResolvedValue(summary)
  createIncomeEntry.mockResolvedValue(entries[0])
  updateIncomeEntry.mockResolvedValue({ ...entries[0], version: 2 })
  deleteIncomeEntry.mockResolvedValue(undefined)
})

describe('LedgerIncome.vue 年度收支', () => {
  it('渲染利润表指标、构成与流水', async () => {
    const wrapper = await mountView()
    expect(getIncome).toHaveBeenCalledWith('2026')
    expect(wrapper.find('[data-test="income-metric-income"]').text()).toBe('10,000.00')
    expect(wrapper.find('[data-test="income-metric-expense"]').text()).toBe('3,000.00')
    expect(wrapper.find('[data-test="income-metric-balance"]').text()).toBe('7,000.00')
    expect(wrapper.find('[data-test="income-ratio-fixed-expense"]').text()).toBe('30.00%')
    expect(wrapper.find('[data-test="income-ratio-surplus"]').text()).toBe('70.00%')
    expect(wrapper.find('[data-test="income-ratio-freedom"]').text()).toBe('10.00%')
    expect(wrapper.find('[data-test="income-breakdown-income"]').text()).toContain('工资')
    expect(wrapper.find('[data-test="income-breakdown-expense"]').text()).toContain('房贷')
    expect(wrapper.find('[data-test="income-row-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="income-row-2"]').exists()).toBe(true)
  })

  it('切换年度后按新年份重新加载', async () => {
    const wrapper = await mountView()
    getIncome.mockClear()
    await wrapper.find('[data-test="income-year"]').setValue('2025')
    await flushPromises()
    expect(getIncome).toHaveBeenLastCalledWith('2025')
  })

  it('记一笔收入：弹窗内选择收入与子类并提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="income-add"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="income-dialog"]').exists()).toBe(true)

    await wrapper.find('[data-test="income-direction-income"]').trigger('click')
    await wrapper.find('[data-test="income-subtype-interest"]').trigger('click')
    await wrapper.find('[data-test="income-date"]').setValue('2026-03-01')
    await wrapper.find('[data-test="income-amount"]').setValue('8000')
    await wrapper.find('[data-test="income-note"]').setValue('季度利息')
    await wrapper.find('[data-test="income-submit"]').trigger('click')
    await flushPromises()

    expect(createIncomeEntry).toHaveBeenCalledWith({
      occur_date: '2026-03-01',
      direction: 'income',
      category: 'fixed_income',
      sub_type: 'interest',
      amount_cents: 800_000,
      note: '季度利息',
    })
    expect(wrapper.find('[data-test="income-dialog"]').exists()).toBe(false)
    expect(getIncome).toHaveBeenCalledTimes(2)
  })

  it('编辑流水时携带版本号提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="income-edit-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="income-amount"]').element).toHaveProperty('value', '10000.00')

    await wrapper.find('[data-test="income-amount"]').setValue('12000')
    await wrapper.find('[data-test="income-submit"]').trigger('click')
    await flushPromises()

    expect(updateIncomeEntry).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ amount_cents: 1_200_000, sub_type: 'salary' }),
      1,
    )
  })

  it('删除流水需二次确认', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="income-remove-2"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('删除这条收支？')

    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()
    expect(deleteIncomeEntry).toHaveBeenCalledWith(2)
  })

  it('隐藏金额时指标与比率同步脱敏', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="income-eye"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="income-metric-income"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="income-ratio-surplus"]').text()).toBe('••')
  })

  it('未同意时展示告知入口，同意后加载数据', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    getMeta.mockResolvedValue({ ...meta, consent_required: true })
    acceptConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-01-01T00:00:00Z' })

    const wrapper = await mountView()
    expect(wrapper.find('[data-test="income-consent-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="income-add"]').attributes('disabled')).toBeDefined()
    expect(getIncome).not.toHaveBeenCalled()

    await wrapper.find('[data-test="consent-check"]').setValue(true)
    await wrapper.find('[data-test="consent-accept"]').trigger('click')
    await flushPromises()
    expect(getIncome).toHaveBeenCalledTimes(1)
  })

  it('没有流水时展示空态', async () => {
    getIncome.mockResolvedValue({ ...summary, entry_count: 0, entries: [], breakdown: [] })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="income-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="income-breakdown-expense"]').text()).toContain('还没有支出记录')
  })

  it('加载失败时展示错误信息', async () => {
    getIncome.mockRejectedValue({ response: { data: { message: '服务暂不可用' } } })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="income-error"]').text()).toContain('服务暂不可用')
  })
})
