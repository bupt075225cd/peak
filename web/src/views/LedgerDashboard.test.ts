import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerDashboard from './LedgerDashboard.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { MONEY_MASK } from '../utils/money'

const {
  getMeta,
  getConsent,
  acceptConsent,
  getSummary,
  listSnapshots,
  listItems,
  listMembers,
  createItem,
  createMember,
  updateMember,
  deleteMember,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  acceptConsent: vi.fn(),
  getSummary: vi.fn(),
  listSnapshots: vi.fn(),
  listItems: vi.fn(),
  listMembers: vi.fn(),
  createItem: vi.fn(),
  createMember: vi.fn(),
  updateMember: vi.fn(),
  deleteMember: vi.fn(),
}))

vi.mock('../api/ledger', async () => {
  const actual = await vi.importActual<typeof import('../api/ledger')>('../api/ledger')
  return {
    ...actual,
    getMeta,
    getConsent,
    acceptConsent,
    getSummary,
    listSnapshots,
    listItems,
    listMembers,
    createItem,
    createMember,
    updateMember,
    deleteMember,
  }
})

// 图表依赖 canvas，测试用 stub 替代 vue-echarts。
vi.mock('vue-echarts', () => ({
  default: { name: 'VChart', template: '<div />' },
}))

const meta = {
  categories: [
    {
      key: 'liquid',
      label: '流动资金',
      kind: 'asset',
      color: '#E9A66B',
      sub_types: [{ key: 'bank_current', label: '银行活期', icon: 'Landmark', is_fixed: false }],
    },
    {
      key: 'fixed',
      label: '固定资产',
      kind: 'asset',
      color: '#9DBCC4',
      sub_types: [{ key: 'house_self', label: '房产（自住）', icon: 'House', is_fixed: true }],
    },
    {
      key: 'liability',
      label: '负债',
      kind: 'liability',
      color: '#B9B4C7',
      sub_types: [{ key: 'mortgage', label: '房屋贷款', icon: 'Landmark', is_fixed: false }],
    },
  ],
  risk_types: [
    { key: 'cash', label: '活钱' },
    { key: 'stable', label: '稳健' },
    { key: 'long', label: '长期' },
    { key: 'fixed', label: '固定' },
    { key: 'none', label: '不标记' },
  ],
  currencies: [{ key: 'CNY', label: '人民币', symbol: '¥' }],
  consent_policy_version: 'v1',
  consent_required: false,
}

const summary = {
  groups: [
    { category: 'liquid', label: '流动资金', kind: 'asset', color: '#E9A66B', amount_cents: 1_000_000, count: 2, children: [] },
    { category: 'fixed', label: '固定资产', kind: 'asset', color: '#9DBCC4', amount_cents: 2_000_000, count: 1, children: [] },
    { category: 'liability', label: '负债', kind: 'liability', color: '#B9B4C7', amount_cents: 500_000, count: 1, children: [] },
  ],
  money_buckets: [
    { key: 'cash', label: '活钱', amount_cents: 1_000_000, count: 1 },
    { key: 'stable', label: '稳健', amount_cents: 500_000, count: 1 },
    { key: 'long', label: '长期', amount_cents: 300_000, count: 1 },
    { key: 'insurance', label: '保险', amount_cents: 200_000, count: 2 },
  ],
  total_asset_cents: 3_000_000,
  total_liability_cents: 500_000,
  net_asset_cents: 2_500_000,
  item_count: 4,
  insurance_policy_count: 2,
  insurance_annual_premium_cents: 1_234_500,
  updated_at: '2026-10-01T10:00:00Z',
  has_foreign: false,
  consent_required: false,
}

const recentItems = {
  items: [
    {
      id: 1,
      name: '招行活期',
      category: 'liquid',
      sub_type: 'bank_current',
      amount_cents: 1_000_000,
      currency: 'CNY',
      risk_type: 'cash',
      member_id: null,
      member_name: '',
      note: '',
      version: 1,
      updated_at: '2026-10-01T10:00:00Z',
    },
  ],
  total: 1,
  sum_cents: 1_000_000,
  category_counts: { liquid: 1 },
}

const snapshotsFixture = [
  {
    period: '2026-11',
    payload: {
      total_asset_cents: 2_000_000,
      total_liability_cents: 500_000,
      net_asset_cents: 1_500_000,
      breakdown: [
        { category: 'cash', label: '活钱', amount_cents: 1_000_000, count: 1 },
        { category: 'fixed', label: '固定', amount_cents: 400_000, count: 1 },
        { category: 'other', label: '其他', amount_cents: 600_000, count: 1 },
        { category: 'liability', label: '负债', amount_cents: 500_000, count: 1 },
      ],
    },
    updated_at: '2026-11-30T00:00:00Z',
  },
  {
    period: '2026-12',
    payload: {
      total_asset_cents: 2_200_000,
      total_liability_cents: 400_000,
      net_asset_cents: 1_800_000,
      breakdown: [
        { category: 'cash', label: '活钱', amount_cents: 1_200_000, count: 1 },
        { category: 'fixed', label: '固定', amount_cents: 500_000, count: 1 },
        { category: 'other', label: '其他', amount_cents: 500_000, count: 1 },
        { category: 'liability', label: '负债', amount_cents: 400_000, count: 1 },
      ],
    },
    updated_at: '2026-12-31T00:00:00Z',
  },
]

function buildRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/ledger', name: 'ledger-dashboard', component: LedgerDashboard },
      { path: '/ledger/items', name: 'ledger-items', component: { template: '<div />' } },
      { path: '/ledger/update', name: 'ledger-update', component: { template: '<div />' } },
      { path: '/ledger/money-config', name: 'ledger-money-config', component: { template: '<div />' } },
    ],
  })
}

async function mountView() {
  const router = buildRouter()
  router.push('/ledger')
  await router.isReady()
  const wrapper = mount(LedgerDashboard, { global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  resetLedgerMetaCache()
  useLedgerPrivacy().show()
  sessionStorage.clear()
  getMeta.mockReset()
  getConsent.mockReset()
  acceptConsent.mockReset()
  getSummary.mockReset()
  listSnapshots.mockReset()
  listItems.mockReset()
  listMembers.mockReset()
  createItem.mockReset()
  createMember.mockReset()
  updateMember.mockReset()
  deleteMember.mockReset()

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-10-01T00:00:00Z' })
  listMembers.mockResolvedValue([])
  getSummary.mockResolvedValue(summary)
  listSnapshots.mockResolvedValue(snapshotsFixture)
  listItems.mockResolvedValue(recentItems)
  createItem.mockResolvedValue({ id: 9 })
})

describe('LedgerDashboard.vue 总览', () => {
  it('外币汇总展示汇率日期且不出现按面值计入提示', async () => {
    getSummary.mockResolvedValue({ ...summary, has_foreign: true, fx_rate_date: '2026-12-31' })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="summary-fx-date"]').text()).toContain('2026-12-31')
    expect(wrapper.text()).not.toContain('按面值')
    expect(wrapper.text()).not.toContain('含外币')
  })

  it('渲染总资产、净资产、负债率与四笔钱配置', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="ledger-total"]').text()).toBe('30,000.00')
    expect(wrapper.text()).toContain('25,000.00')
    expect(wrapper.text()).toContain('16.67%')

    expect(wrapper.find('[data-test="money-buckets"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="money-bucket-amount-cash"]').text()).toContain('10,000.00')
    expect(wrapper.find('[data-test="money-bucket-amount-stable"]').text()).toContain('5,000.00')
    expect(wrapper.find('[data-test="money-bucket-amount-long"]').text()).toContain('3,000.00')
    expect(wrapper.find('[data-test="money-bucket-amount-insurance"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="money-bucket-insurance"]').text()).toContain('意外')
    expect(wrapper.find('[data-test="money-bucket-insurance"]').findAll('svg')).toHaveLength(1)
    expect(wrapper.find('[data-test="money-bucket-insurance-count"]').text()).toContain('共 2 项')
    expect(wrapper.find('[data-test="money-bucket-insurance-premium"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="money-bucket-insurance"]').text()).not.toContain('每年保费')
    expect(wrapper.find('[data-test="money-bucket-insurance"]').text()).not.toContain('12,345.00')
    expect(wrapper.find('[data-test="money-bucket-insurance"]').text()).not.toContain('2,000.00')
    expect(wrapper.find('[data-test="money-bucket-insurance"]').attributes('href')).toBe('/ledger/money-config')
    expect(wrapper.text()).toContain('1 年以内')
    expect(wrapper.text()).toContain('5 年以上')

    // 活钱/稳健/长期提示说明（参考稿文案）。
    expect(wrapper.find('[data-test="metric-help-money-cash"]').text()).toContain('应对日常开支充当备用金')
    expect(wrapper.find('[data-test="metric-help-money-stable"]').text()).toContain('债券基金')
    expect(wrapper.find('[data-test="metric-help-money-long"]').text()).toContain('5 年以上的闲置资金')
  })

  it('未同意时弹出告知并跳过数据请求', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="consent-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="consent-check"]').exists()).toBe(true)
    expect(getSummary).not.toHaveBeenCalled()
    expect(listSnapshots).not.toHaveBeenCalled()
    // 未勾选时按钮禁用
    expect(wrapper.find('[data-test="consent-accept"]').attributes('disabled')).toBeDefined()
  })

  it('同意后记录留痕并加载总览', async () => {
    getConsent.mockResolvedValue({ policy_version: 'v1', required: true, consented_at: null })
    acceptConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-10-23T00:00:00Z' })
    const wrapper = await mountView()

    await wrapper.find('[data-test="consent-check"]').setValue(true)
    await wrapper.find('[data-test="consent-accept"]').trigger('click')
    await flushPromises()

    expect(acceptConsent).toHaveBeenCalledWith('v1')
    expect(getSummary).toHaveBeenCalled()
    expect(listSnapshots).toHaveBeenCalledWith('all')
    expect(wrapper.find('[data-test="ledger-total"]').text()).toBe('30,000.00')
  })

  it('隐藏金额后主卡与四笔钱同步脱敏', async () => {
    const wrapper = await mountView()
    useLedgerPrivacy().toggle()
    await flushPromises()
    expect(wrapper.find('[data-test="ledger-total"]').text()).toBe(MONEY_MASK)
    expect(wrapper.find('[data-test="ledger-net"]').text()).toBe(MONEY_MASK)
    expect(wrapper.find('[data-test="money-bucket-amount-cash"]').text()).toContain(MONEY_MASK)
    expect(wrapper.find('[data-test="money-bucket-insurance-premium"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="money-bucket-insurance"]').text()).not.toContain(MONEY_MASK)
    expect(wrapper.find('[data-test="money-bucket-insurance-count"]').text()).toContain('共 2 项')
  })

  it('排除固定资产后标题改为资产汇总、金额扣除固定资产，净资产与负债率不变', async () => {
    const wrapper = await mountView()
    const title = () => wrapper.find('[data-test="ledger-total-title"]').text()
    expect(title()).toBe('总资产（元）')

    await wrapper.find('[data-test="exclude-fixed"]').trigger('click')
    await flushPromises()

    // 标题切换为「资产汇总」，金额 = 3,000,000 - 2,000,000 = 1,000,000 分 => 10,000.00 元
    expect(title()).toBe('资产汇总')
    expect(wrapper.find('[data-test="ledger-total"]').text()).toBe('10,000.00')
    // 净资产（2,500,000 分）与负债率（500,000 / 3,000,000）仍按全部资产口径，不随开关变化。
    expect(wrapper.find('[data-test="ledger-net"]').text()).toBe('25,000.00')
    expect(wrapper.text()).toContain('16.67%')
  })

  it('右上角只保留「更新资产」入口，点击进入更新流程', async () => {
    const router = buildRouter()
    router.push('/ledger')
    await router.isReady()
    const wrapper = mount(LedgerDashboard, { global: { plugins: [router] } })
    await flushPromises()

    // 旧的「更多固定资产」「添加资产」两个入口已合并。
    expect(wrapper.find('[data-test="open-fixed-picker"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="open-add-asset"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="open-update-assets"]').text()).toContain('更新资产')

    await wrapper.find('[data-test="open-update-assets"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger/update')
  })

  it('还没有资产时右上角显示「添加资产」', async () => {
    getSummary.mockResolvedValue({
      ...summary,
      groups: [],
      money_buckets: [],
      total_asset_cents: 0,
      total_liability_cents: 0,
      net_asset_cents: 0,
      item_count: 0,
    })
    const router = buildRouter()
    router.push('/ledger')
    await router.isReady()
    const wrapper = mount(LedgerDashboard, { global: { plugins: [router] } })
    await flushPromises()

    expect(wrapper.find('[data-test="open-update-assets"]').exists()).toBe(false)
    const button = wrapper.find('[data-test="open-add-asset"]')
    expect(button.exists()).toBe(true)
    expect(button.text()).toContain('添加资产')

    await button.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger/update')
  })

  it('点击保险组件进入保单配置入口而不是资产组成', async () => {
    const router = buildRouter()
    router.push('/ledger')
    await router.isReady()
    const wrapper = mount(LedgerDashboard, { global: { plugins: [router] } })
    await flushPromises()

    await wrapper.find('[data-test="money-bucket-insurance"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/ledger/money-config')
  })

  it('未标记资产不计入四笔钱，快照趋势展示资产类型', async () => {
    getSummary.mockResolvedValue({
      ...summary,
      money_buckets: [
        { key: 'cash', label: '活钱', amount_cents: 1_000_000, count: 1 },
        { key: 'stable', label: '稳健', amount_cents: 0, count: 0 },
        { key: 'long', label: '长期', amount_cents: 0, count: 0 },
        { key: 'insurance', label: '保险', amount_cents: 0, count: 0 },
      ],
    })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="money-bucket-amount-cash"]').text()).toContain('10,000.00')
    expect(wrapper.find('[data-test="money-bucket-amount-stable"]').text()).toContain('0.00')
    expect(wrapper.find('[data-test="asset-trend-toggle-other"]').exists()).toBe(true)
  })

  it('不再展示资产月历与最近更新', async () => {
    const wrapper = await mountView()
    expect(wrapper.text()).not.toContain('资产月历')
    expect(wrapper.text()).not.toContain('最近更新')
    expect(wrapper.find('[data-test="month-total-asset"]').exists()).toBe(false)
    // 总览只拉取一次汇总与一次趋势快照，不再为最近列表多发一次条目请求。
    expect(listItems).not.toHaveBeenCalled()
  })

  it('资产趋势展示图表，可切换时间范围、分类图例与净资产口径', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="asset-trend"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="asset-trend-chart"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="asset-trend-empty"]').exists()).toBe(false)
    for (const key of ['cash', 'stable', 'long', 'fixed', 'other', 'liability']) {
      expect(wrapper.find(`[data-test="asset-trend-toggle-${key}"]`).exists()).toBe(true)
    }

    // 时间范围下拉。
    expect(wrapper.find('[data-test="asset-trend-range"]').text()).toContain('记账以来')
    await wrapper.find('[data-test="asset-trend-range"]').trigger('click')
    await wrapper.find('[data-test="asset-trend-range-6m"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="asset-trend-range"]').text()).toContain('近半年')

    // 取消勾选活钱。
    const cashToggle = wrapper.find('[data-test="asset-trend-toggle-cash"]')
    expect(cashToggle.attributes('aria-checked')).toBe('true')
    await cashToggle.trigger('click')
    expect(cashToggle.attributes('aria-checked')).toBe('false')

    // 切换净资产口径后隐藏分类勾选。
    await wrapper.find('[data-test="asset-trend-mode-net"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="asset-trend-mode-net"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-test="asset-trend-legend"]').exists()).toBe(false)

    // 趋势图支持全屏查看，Esc 退出。
    expect(wrapper.find('[data-test="asset-trend"]').attributes('data-fullscreen')).toBe('false')
    await wrapper.find('[data-test="asset-trend-fullscreen"]').trigger('click')
    expect(wrapper.find('[data-test="asset-trend"]').attributes('data-fullscreen')).toBe('true')
    expect(wrapper.find('[data-test="asset-trend"]').classes()).toContain('fixed')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wrapper.find('[data-test="asset-trend"]').attributes('data-fullscreen')).toBe('false')
  })

  it('没有快照或快照加载失败时展示趋势空态且不影响总览', async () => {
    listSnapshots.mockRejectedValueOnce(new Error('snapshots down'))
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="ledger-total"]').text()).toBe('30,000.00')
    expect(wrapper.find('[data-test="asset-trend-empty"]').exists()).toBe(true)
  })

  it('月份不足时趋势图按时间范围裁剪', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="asset-trend-range"]').trigger('click')
    await wrapper.find('[data-test="asset-trend-range-1y"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="asset-trend-chart"]').exists()).toBe(true)
  })

  it('成员切换条展示可见成员，点击成员按 member_id 重新聚合', async () => {
    listMembers.mockResolvedValue([
      { id: 3, name: '配偶', sort_order: 1, visible: true },
      { id: 4, name: '隐藏成员', sort_order: 2, visible: false },
    ])
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="member-scope-all"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="member-scope-self"]').text()).toBe('我')
    expect(wrapper.find('[data-test="member-scope-3"]').text()).toBe('配偶')
    // 关闭「在记账中显示」的成员不出现在切换条。
    expect(wrapper.find('[data-test="member-scope-4"]').exists()).toBe(false)

    await wrapper.find('[data-test="member-scope-3"]').trigger('click')
    await flushPromises()
    expect(getSummary).toHaveBeenLastCalledWith('3')

    await wrapper.find('[data-test="member-scope-self"]').trigger('click')
    await flushPromises()
    expect(getSummary).toHaveBeenLastCalledWith('self')
  })

  it('管理入口打开家庭成员对话框，可添加成员', async () => {
    listMembers.mockResolvedValue([{ id: 3, name: '配偶', sort_order: 1, visible: true }])
    createMember.mockResolvedValue({ id: 5, name: '孩子', sort_order: 2, visible: true })
    const wrapper = await mountView()

    await wrapper.find('[data-test="manage-members"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="member-manager"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="manager-member-3"]').text()).toContain('配偶')

    await wrapper.find('[data-test="manager-add"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="member-form-title"]').text()).toBe('添加成员')

    await wrapper.find('[data-test="member-name"]').setValue('孩子')
    await wrapper.find('[data-test="member-submit"]').trigger('click')
    await flushPromises()
    expect(createMember).toHaveBeenCalledWith('孩子', true)
  })

  it('关闭成员显示开关后该成员从切换条移除并回落「全部」', async () => {
    listMembers.mockResolvedValue([{ id: 3, name: '配偶', sort_order: 1, visible: true }])
    updateMember.mockResolvedValue({ id: 3, name: '配偶', sort_order: 1, visible: false })
    const wrapper = await mountView()

    await wrapper.find('[data-test="member-scope-3"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="manage-members"]').trigger('click')
    await wrapper.find('[data-test="manager-member-3"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="member-visible"]').trigger('click')

    listMembers.mockResolvedValue([{ id: 3, name: '配偶', sort_order: 1, visible: false }])
    await wrapper.find('[data-test="member-submit"]').trigger('click')
    await flushPromises()

    expect(updateMember).toHaveBeenCalledWith(3, { name: '配偶', visible: false })
    expect(wrapper.find('[data-test="member-scope-3"]').exists()).toBe(false)
    expect(getSummary).toHaveBeenLastCalledWith('')
  })

  it('页脚不再展示资产组成与数据导出入口', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('a[href="/ledger/items"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="open-settings"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('数据导出与注销')
  })

  it('加载失败时展示错误提示', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    getSummary.mockRejectedValue({ response: { data: { message: '账本服务暂不可用' } } })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="dashboard-error"]').text()).toContain('账本服务暂不可用')
    errorSpy.mockRestore()
  })
})
