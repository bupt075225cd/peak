import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerMoneyConfig from './LedgerMoneyConfig.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'

const {
  getMeta,
  getConsent,
  acceptConsent,
  getSummary,
  listItems,
  listInsurancePolicies,
  updateItem,
  createInsurancePolicy,
  deleteInsurancePolicy,
  listMembers,
  createMember,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  acceptConsent: vi.fn(),
  getSummary: vi.fn(),
  listItems: vi.fn(),
  listInsurancePolicies: vi.fn(),
  updateItem: vi.fn(),
  createInsurancePolicy: vi.fn(),
  deleteInsurancePolicy: vi.fn(),
  listMembers: vi.fn(),
  createMember: vi.fn(),
}))

vi.mock('../api/ledger', async () => {
  const actual = await vi.importActual<typeof import('../api/ledger')>('../api/ledger')
  return {
    ...actual,
    getMeta,
    getConsent,
    acceptConsent,
    getSummary,
    listItems,
    listInsurancePolicies,
    updateItem,
    createInsurancePolicy,
    deleteInsurancePolicy,
    listMembers,
    createMember,
  }
})

const meta = {
  categories: [
    {
      key: 'liquid',
      label: '流动资金',
      kind: 'asset',
      color: '#E9A66B',
      description: '',
      sub_types: [{ key: 'bank_current', label: '银行活期', icon: 'Landmark', is_fixed: false }],
    },
    {
      key: 'fixed',
      label: '固定资产',
      kind: 'asset',
      color: '#9DBCC4',
      description: '',
      sub_types: [{ key: 'house_self', label: '房产（自住）', icon: 'House', is_fixed: true }],
    },
    {
      key: 'investment',
      label: '投资理财',
      kind: 'asset',
      color: '#A9A3D4',
      description: '',
      sub_types: [{ key: 'stock', label: '股票', icon: 'TrendingUp', is_fixed: false }],
    },
    {
      key: 'liability',
      label: '负债',
      kind: 'liability',
      color: '#B9B4C7',
      description: '',
      sub_types: [{ key: 'mortgage', label: '房屋贷款', icon: 'Landmark', is_fixed: false }],
    },
  ],
  risk_types: [
    { key: 'cash', label: '活钱', description: '随时可用的钱，包括日常花销和紧急备用金' },
    { key: 'stable', label: '稳健', description: '未来 1-3 年内要用到的钱，或追求稳健增值的资金' },
    { key: 'long', label: '长期', description: '5 年以上不用的闲钱，用于长期投资获取更高收益' },
    { key: 'none', label: '不标记', description: '自住房产、负债等不属于四笔钱的资产无需标记' },
  ],
  insurance: {
    categories: [
      { key: 'accident', label: '意外' },
      { key: 'medical', label: '医疗' },
      { key: 'critical', label: '重疾' },
      { key: 'life', label: '寿险' },
      { key: 'other', label: '其他' },
    ],
    frequencies: [
      { key: 'yearly', label: '年度缴费', months: 1 },
      { key: 'quarterly', label: '季度缴费', months: 4 },
      { key: 'monthly', label: '月度缴费', months: 12 },
    ],
  },
  currencies: [{ key: 'CNY', label: '人民币', symbol: '¥' }],
  consent_policy_version: 'v1',
  consent_required: false,
}

const bankItem = {
  id: 7,
  name: '银行活期',
  category: 'liquid',
  sub_type: 'bank_current',
  amount_cents: 22_000_000,
  currency: 'CNY',
  risk_type: 'cash',
  member_id: null,
  member_name: '',
  note: '',
  version: 1,
  updated_at: '2026-02-28T10:00:00Z',
}

const stockItem = {
  id: 8,
  name: '股票',
  category: 'investment',
  sub_type: 'stock',
  amount_cents: 6_287_400,
  currency: 'CNY',
  risk_type: 'none',
  member_id: 3,
  member_name: '干锅',
  note: '',
  version: 1,
  updated_at: '2026-02-28T10:00:00Z',
}

const summary = {
  groups: [],
  money_buckets: [
    { key: 'cash', label: '活钱', amount_cents: 22_000_000, count: 1 },
    { key: 'stable', label: '稳健', amount_cents: 0, count: 0 },
    { key: 'long', label: '长期', amount_cents: 0, count: 0 },
    { key: 'insurance', label: '保险', amount_cents: 0, count: 0 },
  ],
  total_asset_cents: 28_287_400,
  total_liability_cents: 0,
  net_asset_cents: 28_287_400,
  item_count: 2,
  insurance_policy_count: 0,
  insurance_annual_premium_cents: 0,
  updated_at: '2026-02-28T10:00:00Z',
  has_foreign: false,
  consent_required: false,
}

let policies: any[] = []

const existingPolicy = {
  id: 1,
  name: '百万医疗险',
  company: '平安保险',
  member_id: 3,
  insured_name: '干锅',
  category: 'medical',
  category_label: '医疗',
  frequency: 'monthly',
  frequency_label: '月度缴费',
  amount_cents: 120_000,
  annual_premium_cents: 1_440_000,
  version: 1,
  updated_at: '2026-02-28T10:00:00Z',
}

function buildRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/ledger', name: 'ledger-dashboard', component: { template: '<div />' } },
      { path: '/ledger/money-config', name: 'ledger-money-config', component: LedgerMoneyConfig },
    ],
  })
}

async function mountView() {
  const router = buildRouter()
  router.push('/ledger/money-config')
  await router.isReady()
  const wrapper = mount(LedgerMoneyConfig, { global: { plugins: [router] } })
  await flushPromises()
  return { wrapper, router }
}

async function goToInsurance(wrapper: any) {
  await wrapper.find('[data-test="intro-next"]').trigger('click')
  await wrapper.find('[data-test="mark-next"]').trigger('click')
  await flushPromises()
}

beforeEach(() => {
  resetLedgerMetaCache()
  useLedgerPrivacy().show()
  sessionStorage.clear()
  policies = []
  getMeta.mockReset()
  getConsent.mockReset()
  acceptConsent.mockReset()
  getSummary.mockReset()
  listItems.mockReset()
  listInsurancePolicies.mockReset()
  updateItem.mockReset()
  createInsurancePolicy.mockReset()
  deleteInsurancePolicy.mockReset()
  listMembers.mockReset()
  createMember.mockReset()

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-10-01T00:00:00Z' })
  getSummary.mockResolvedValue(summary)
  listItems.mockResolvedValue({
    items: [bankItem, stockItem],
    total: 2,
    sum_cents: 28_287_400,
    category_counts: { liquid: 1, investment: 1 },
  })
  listInsurancePolicies.mockImplementation(async () => policies)
  listMembers.mockResolvedValue([{ id: 3, name: '干锅', sort_order: 1, visible: true }])
  createMember.mockResolvedValue({ id: 4, name: '孩子', sort_order: 2, visible: true })
})

describe('LedgerMoneyConfig.vue 四笔钱配置', () => {
  it('介绍页展示四笔钱口径与保险汇总，下一步进入标记资产', async () => {
    policies = [existingPolicy]
    const { wrapper } = await mountView()

    expect(wrapper.find('[data-test="intro-title"]').text()).toBe('为什么要分配好四笔钱？')
    expect(wrapper.find('[data-test="intro-bucket-cash"]').text()).toContain('1 年以内')
    expect(wrapper.find('[data-test="intro-bucket-stable"]').text()).toContain('1~5 年')
    expect(wrapper.find('[data-test="intro-bucket-long"]').text()).toContain('5 年以上')
    expect(wrapper.find('[data-test="intro-insurance-summary"]').text()).toContain('共 1 项，每年保费')
    expect(wrapper.find('[data-test="intro-insurance-summary"]').text()).toContain('14,400.00')

    await wrapper.find('[data-test="intro-next"]').trigger('click')
    expect(wrapper.find('[data-test="mark-title"]').text()).toBe('四笔钱配置')
    expect(wrapper.find('[data-test="mark-bucket-amount-cash"]').text()).toContain('220,000.00')
    expect(wrapper.find('[data-test="mark-bucket-stable"]').text()).toContain('没有资产')
    expect(wrapper.find('[data-test="mark-group-liquid"]').text()).toContain('银行活期')
    expect(wrapper.find('[data-test="mark-group-investment"]').text()).toContain('股票')
    expect(wrapper.find('[data-test="mark-item-risk-7"]').text()).toBe('活钱')
    expect(wrapper.find('[data-test="mark-item-risk-8"]').text()).toBe('选择类别')
  })

  it('点击选择类别弹层选择稳健并保存，刷新分桶金额', async () => {
    const updatedStock = { ...stockItem, risk_type: 'stable', version: 2 }
    updateItem.mockResolvedValue(updatedStock)
    getSummary.mockResolvedValueOnce(summary).mockResolvedValueOnce({
      ...summary,
      money_buckets: [
        { key: 'cash', label: '活钱', amount_cents: 22_000_000, count: 1 },
        { key: 'stable', label: '稳健', amount_cents: 6_287_400, count: 1 },
        { key: 'long', label: '长期', amount_cents: 0, count: 0 },
        { key: 'insurance', label: '保险', amount_cents: 0, count: 0 },
      ],
    })
    const { wrapper } = await mountView()
    await wrapper.find('[data-test="intro-next"]').trigger('click')

    await wrapper.find('[data-test="mark-item-risk-8"]').trigger('click')
    expect(wrapper.find('[data-test="risk-sheet"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="risk-sheet-title"]').text()).toBe('股票')
    expect(wrapper.find('[data-test="risk-option-stable"]').text()).toContain('未来 1-3 年内要用到的钱')
    expect(wrapper.find('[data-test="risk-option-long"]').text()).toContain('5 年以上不用的闲钱')

    await wrapper.find('[data-test="risk-option-stable"]').trigger('click')
    await flushPromises()

    expect(updateItem).toHaveBeenCalledWith(
      8,
      expect.objectContaining({
        name: '股票',
        category: 'investment',
        sub_type: 'stock',
        amount_cents: 6_287_400,
        risk_type: 'stable',
        member_id: 3,
      }),
      1,
    )
    expect(wrapper.find('[data-test="risk-sheet"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="mark-item-risk-8"]').text()).toBe('稳健')
    expect(wrapper.find('[data-test="mark-bucket-amount-stable"]').text()).toContain('62,874.00')
    expect(wrapper.find('[data-test="mark-bucket-stable"]').text()).toContain('1 项资产')
  })

  it('保存类别冲突时展示提示；重复选择当前类别不提交', async () => {
    updateItem.mockRejectedValue({ response: { status: 409, data: { message: 'conflict' } } })
    const { wrapper } = await mountView()
    await wrapper.find('[data-test="intro-next"]').trigger('click')

    await wrapper.find('[data-test="mark-item-risk-7"]').trigger('click')
    await wrapper.find('[data-test="risk-option-cash"]').trigger('click')
    await flushPromises()
    expect(updateItem).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="risk-sheet"]').exists()).toBe(false)

    await wrapper.find('[data-test="mark-item-risk-8"]').trigger('click')
    await wrapper.find('[data-test="risk-option-long"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="risk-sheet-error"]').text()).toContain('该条目已在其他窗口被修改')
    await wrapper.find('[data-test="risk-sheet-close"]').trigger('click')
    expect(wrapper.find('[data-test="risk-sheet"]').exists()).toBe(false)
  })

  it('返回按钮在步骤间回退，介绍页返回到总览', async () => {
    const { wrapper, router } = await mountView()
    await wrapper.find('[data-test="money-config-back"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger')

    const second = await mountView()
    await second.wrapper.find('[data-test="intro-next"]').trigger('click')
    await second.wrapper.find('[data-test="money-config-back"]').trigger('click')
    expect(second.wrapper.find('[data-test="intro-title"]').exists()).toBe(true)

    await second.wrapper.find('[data-test="intro-next"]').trigger('click')
    await second.wrapper.find('[data-test="mark-next"]').trigger('click')
    await second.wrapper.find('[data-test="money-config-back"]').trigger('click')
    expect(second.wrapper.find('[data-test="mark-title"]').exists()).toBe(true)
  })

  it('保险空态录入保单：表单校验、提交、列表展示、删除与完成', async () => {
    createInsurancePolicy.mockImplementation(async (input: any) => {
      const created = {
        id: 5,
        ...input,
        insured_name: input.member_id ? '干锅' : '',
        category_label: '医疗',
        frequency_label: '年度缴费',
        annual_premium_cents: input.amount_cents * 1,
        version: 1,
        updated_at: '2026-03-01T00:00:00Z',
      }
      policies = [created]
      return created
    })
    deleteInsurancePolicy.mockImplementation(async () => {
      policies = []
    })
    const { wrapper, router } = await mountView()
    await goToInsurance(wrapper)

    expect(wrapper.find('[data-test="insurance-title"]').text()).toBe('四笔钱配置')
    expect(wrapper.find('[data-test="insurance-empty"]').text()).toContain('现在录入，统一管理家庭成员保单')
    await wrapper.find('[data-test="insurance-service-banner"]').trigger('click')
    await wrapper.find('[data-test="insurance-import"]').trigger('click')

    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    expect(wrapper.find('[data-test="policy-form-title"]').text()).toBe('录入保单')

    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    expect(wrapper.find('[data-test="policy-error"]').text()).toBe('请输入保险名称')

    await wrapper.find('[data-test="policy-name"]').setValue('百万医疗险')
    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    expect(wrapper.find('[data-test="policy-error"]').text()).toBe('请输入保险公司')

    await wrapper.find('[data-test="policy-company"]').setValue('平安保险')
    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    expect(wrapper.find('[data-test="policy-error"]').text()).toBe('请选择保险分类')

    await wrapper.find('[data-test="policy-category"]').setValue('medical')
    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    expect(wrapper.find('[data-test="policy-error"]').text()).toBe('请输入大于 0 且最多两位小数的金额')

    await wrapper.find('[data-test="policy-amount"]').setValue('100')
    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    await flushPromises()

    expect(createInsurancePolicy).toHaveBeenCalledWith({
      name: '百万医疗险',
      company: '平安保险',
      member_id: null,
      category: 'medical',
      frequency: 'yearly',
      amount_cents: 10_000,
    })
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('百万医疗险')
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('每年保费')
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('100.00')
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('被保险人：我')

    await wrapper.find('[data-test="policy-delete-5"]').trigger('click')
    await flushPromises()
    expect(deleteInsurancePolicy).toHaveBeenCalledWith(5)
    expect(wrapper.find('[data-test="insurance-empty"]').exists()).toBe(true)

    await wrapper.find('[data-test="insurance-done"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger')
  })

  it('已有保单可复制最近一条，选择成员并添加新成员', async () => {
    policies = [existingPolicy]
    createInsurancePolicy.mockImplementation(async (input: any) => {
      const created = {
        id: 6,
        ...input,
        insured_name: input.member_id ? '干锅' : '',
        category_label: '医疗',
        frequency_label: '月度缴费',
        annual_premium_cents: input.amount_cents * 12,
        version: 1,
        updated_at: '2026-03-01T00:00:00Z',
      }
      policies = [created, ...policies]
      return created
    })
    const { wrapper } = await mountView()
    await goToInsurance(wrapper)
    expect(wrapper.find('[data-test="policy-card-1"]').text()).toContain('被保险人：干锅')
    expect(wrapper.find('[data-test="policy-card-1"]').text()).toContain('14,400.00')

    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="policy-frequency"]').element).toHaveProperty('value', 'yearly')

    await wrapper.find('[data-test="policy-copy"]').trigger('click')
    expect((wrapper.find('[data-test="policy-name"]').element as HTMLInputElement).value).toBe('百万医疗险')
    expect((wrapper.find('[data-test="policy-company"]').element as HTMLInputElement).value).toBe('平安保险')
    expect((wrapper.find('[data-test="policy-amount"]').element as HTMLInputElement).value).toBe('1200.00')

    await wrapper.find('[data-test="entry-member-add"]').trigger('click')
    await wrapper.find('[data-test="entry-member-draft"]').setValue('孩子')
    await wrapper.find('[data-test="entry-member-submit"]').trigger('click')
    await flushPromises()
    expect(createMember).toHaveBeenCalledWith('孩子')

    await wrapper.find('[data-test="entry-member-3"]').trigger('click')
    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    await flushPromises()
    expect(createInsurancePolicy).toHaveBeenCalledWith(
      expect.objectContaining({
        name: '百万医疗险',
        company: '平安保险',
        member_id: 3,
        category: 'medical',
        frequency: 'monthly',
        amount_cents: 120_000,
      }),
    )
    expect(wrapper.find('[data-test="policy-card-6"]').exists()).toBe(true)
  })

  it('没有可复制保单时提示，关闭录入表单', async () => {
    const { wrapper } = await mountView()
    await goToInsurance(wrapper)
    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    await wrapper.find('[data-test="policy-copy"]').trigger('click')
    expect(wrapper.find('[data-test="policy-error"]').text()).toBe('暂无可复制的保单')
    await wrapper.find('[data-test="policy-close"]').trigger('click')
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(false)
  })

  it('保存失败、删除失败与成员创建失败均展示错误', async () => {
    policies = [existingPolicy]
    createInsurancePolicy.mockRejectedValue({ response: { data: { message: '保单保存失败' } } })
    deleteInsurancePolicy.mockRejectedValue({ response: { data: { message: '保单删除失败' } } })
    createMember.mockRejectedValue({ response: { data: { message: '成员已存在' } } })
    const { wrapper } = await mountView()
    await goToInsurance(wrapper)

    await wrapper.find('[data-test="policy-delete-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="money-config-error"]').text()).toContain('保单删除失败')

    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    await wrapper.find('[data-test="policy-copy"]').trigger('click')
    await wrapper.find('[data-test="entry-member-add"]').trigger('click')
    await wrapper.find('[data-test="entry-member-draft"]').setValue('干锅')
    await wrapper.find('[data-test="entry-member-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="policy-error"]').text()).toContain('成员已存在')

    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="policy-error"]').text()).toContain('保单保存失败')
  })

  it('未同意时弹出告知并跳过数据请求', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    const { wrapper } = await mountView()
    expect(wrapper.find('[data-test="consent-check"]').exists()).toBe(true)
    expect(getSummary).not.toHaveBeenCalled()
    expect(listInsurancePolicies).not.toHaveBeenCalled()
  })

  it('加载失败展示错误提示', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    getSummary.mockRejectedValue({ response: { data: { message: '配置服务不可用' } } })
    const { wrapper } = await mountView()
    expect(wrapper.find('[data-test="money-config-error"]').text()).toContain('配置服务不可用')
    errorSpy.mockRestore()
  })
})
