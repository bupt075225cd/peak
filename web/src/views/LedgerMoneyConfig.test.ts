import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerMoneyConfig from './LedgerMoneyConfig.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { MONEY_MASK } from '../utils/money'

const {
  getMeta,
  getConsent,
  acceptConsent,
  getSummary,
  listItems,
  listInsurancePolicies,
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
    createInsurancePolicy,
    deleteInsurancePolicy,
    listMembers,
    createMember,
  }
})

const meta = {
  categories: [],
  risk_types: [],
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
  coverage_cents: 40_000_000,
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
  createInsurancePolicy.mockReset()
  deleteInsurancePolicy.mockReset()
  listMembers.mockReset()
  createMember.mockReset()

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-10-01T00:00:00Z' })
  listInsurancePolicies.mockImplementation(async () => policies)
  listMembers.mockResolvedValue([{ id: 3, name: '干锅', sort_order: 1, visible: true }])
  createMember.mockResolvedValue({ id: 4, name: '孩子', sort_order: 2, visible: true })
})

async function fillRequiredPolicy(wrapper: any, coverage = '500000') {
  await wrapper.find('[data-test="policy-name"]').setValue('百万医疗险')
  await wrapper.find('[data-test="policy-company"]').setValue('平安保险')
  await wrapper.find('[data-test="policy-category"]').setValue('medical')
  await wrapper.find('[data-test="policy-amount"]').setValue('100')
  await wrapper.find('[data-test="policy-coverage"]').setValue(coverage)
}

describe('LedgerMoneyConfig.vue 保单配置', () => {
  it('仅展示保单配置页，直接返回总览且不请求资产汇总', async () => {
    const { wrapper, router } = await mountView()

    expect(wrapper.find('[data-test="insurance-title"]').text()).toBe('保单配置')
    expect(wrapper.find('[data-test="intro-title"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="mark-title"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="insurance-service-banner"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('了解「家庭保险服务」')
    expect(wrapper.find('[data-test="insurance-empty"]').text()).toContain('现在录入，统一管理家庭成员保单')
    expect(getSummary).not.toHaveBeenCalled()
    expect(listItems).not.toHaveBeenCalled()

    await wrapper.find('[data-test="money-config-back"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger')
  })

  it('已有保单展示保额与每年保费，不再提供复制已有保单按钮', async () => {
    policies = [existingPolicy]
    const { wrapper } = await mountView()

    const card = wrapper.find('[data-test="policy-card-1"]')
    expect(card.text()).toContain('百万医疗险')
    expect(card.text()).toContain('被保险人：干锅')
    expect(wrapper.find('[data-test="policy-card-coverage"]').text()).toBe('400,000.00')
    expect(card.text()).toContain('每年保费')
    expect(card.text()).toContain('14,400.00')

    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="policy-copy"]').exists()).toBe(false)
    expect((wrapper.find('[data-test="policy-frequency"]').element as HTMLSelectElement).value).toBe('yearly')
    expect((wrapper.find('[data-test="policy-coverage"]').element as HTMLInputElement).value).toBe('')

    await wrapper.find('[data-test="policy-close"]').trigger('click')
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(false)
  })

  it('保险空态录入保单：校验保额、提交、列表展示、删除与完成', async () => {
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
    expect(wrapper.find('[data-test="policy-error"]').text()).toBe('请输入大于 0 且最多两位小数的保额')

    await wrapper.find('[data-test="policy-coverage"]').setValue('500000')
    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    await flushPromises()

    expect(createInsurancePolicy).toHaveBeenCalledWith({
      name: '百万医疗险',
      company: '平安保险',
      member_id: null,
      category: 'medical',
      frequency: 'yearly',
      amount_cents: 10_000,
      coverage_cents: 50_000_000,
    })
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('百万医疗险')
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('每年保费')
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('100.00')
    expect(wrapper.find('[data-test="policy-card-coverage"]').text()).toBe('500,000.00')
    expect(wrapper.find('[data-test="policy-card-5"]').text()).toContain('被保险人：我')

    await wrapper.find('[data-test="policy-delete-5"]').trigger('click')
    await flushPromises()
    expect(deleteInsurancePolicy).toHaveBeenCalledWith(5)
    expect(wrapper.find('[data-test="insurance-empty"]').exists()).toBe(true)

    await wrapper.find('[data-test="insurance-done"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger')
  })

  it('录入时选择成员并添加新成员', async () => {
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

    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    await fillRequiredPolicy(wrapper)
    await wrapper.find('[data-test="policy-frequency"]').setValue('monthly')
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
        amount_cents: 10_000,
        coverage_cents: 50_000_000,
      }),
    )
    expect(wrapper.find('[data-test="policy-card-6"]').exists()).toBe(true)
  })

  it('保存失败、删除失败与成员创建失败均展示错误', async () => {
    policies = [existingPolicy]
    createInsurancePolicy.mockRejectedValue({ response: { data: { message: '保单保存失败' } } })
    deleteInsurancePolicy.mockRejectedValue({ response: { data: { message: '保单删除失败' } } })
    createMember.mockRejectedValue({ response: { data: { message: '成员已存在' } } })
    const { wrapper } = await mountView()

    await wrapper.find('[data-test="policy-delete-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="money-config-error"]').text()).toContain('保单删除失败')

    await wrapper.find('[data-test="insurance-add-policy"]').trigger('click')
    await fillRequiredPolicy(wrapper)
    await wrapper.find('[data-test="entry-member-add"]').trigger('click')
    await wrapper.find('[data-test="entry-member-draft"]').setValue('干锅')
    await wrapper.find('[data-test="entry-member-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="policy-error"]').text()).toContain('成员已存在')

    await wrapper.find('[data-test="policy-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="policy-error"]').text()).toContain('保单保存失败')
    expect(wrapper.find('[data-test="policy-form"]').exists()).toBe(true)
  })

  it('隐私模式下保额与保费均显示掩码', async () => {
    policies = [existingPolicy]
    useLedgerPrivacy().hide()
    const { wrapper } = await mountView()
    expect(wrapper.find('[data-test="policy-card-1"]').text()).toContain(MONEY_MASK)
    expect(wrapper.find('[data-test="policy-card-1"]').text()).not.toContain('400,000.00')
  })

  it('未同意时弹出告知并跳过数据请求', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    const { wrapper } = await mountView()
    expect(wrapper.find('[data-test="consent-check"]').exists()).toBe(true)
    expect(listInsurancePolicies).not.toHaveBeenCalled()
    expect(getSummary).not.toHaveBeenCalled()
  })

  it('加载失败展示错误提示', async () => {
    listInsurancePolicies.mockRejectedValue({ response: { data: { message: '配置服务不可用' } } })
    const { wrapper } = await mountView()
    expect(wrapper.find('[data-test="money-config-error"]').text()).toContain('配置服务不可用')
  })
})
