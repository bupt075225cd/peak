import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import LedgerItems from './LedgerItems.vue'
import ReauthDialog from '../components/ledger/ReauthDialog.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { todayISODate } from '../utils/returns'

const {
  getMeta,
  getConsent,
  acceptConsent,
  listMembers,
  listItems,
  getSummary,
  createItem,
  updateItem,
  deleteItem,
  exportLedger,
  importLedger,
  getDeletion,
  requestDeletion,
  cancelDeletion,
  downloadBlob,
  watermarkDataURL,
  getMe,
  passwordLogin,
} = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  acceptConsent: vi.fn(),
  listMembers: vi.fn(),
  listItems: vi.fn(),
  getSummary: vi.fn(),
  createItem: vi.fn(),
  updateItem: vi.fn(),
  deleteItem: vi.fn(),
  exportLedger: vi.fn(),
  importLedger: vi.fn(),
  getDeletion: vi.fn(),
  requestDeletion: vi.fn(),
  cancelDeletion: vi.fn(),
  downloadBlob: vi.fn(),
  watermarkDataURL: vi.fn(),
  getMe: vi.fn(),
  passwordLogin: vi.fn(),
}))

vi.mock('../api/ledger', async () => {
  const actual = await vi.importActual<typeof import('../api/ledger')>('../api/ledger')
  return {
    ...actual,
    getMeta,
    getConsent,
    acceptConsent,
    listMembers,
    listItems,
    getSummary,
    createItem,
    updateItem,
    deleteItem,
    exportLedger,
    importLedger,
    getDeletion,
    requestDeletion,
    cancelDeletion,
  }
})

vi.mock('../utils/watermark', () => ({
  downloadBlob,
  watermarkDataURL,
  dataURLToBlob: () => new Blob(['x'], { type: 'image/png' }),
}))
vi.mock('../api', () => ({ getMe, passwordLogin }))

// 桑基图依赖 canvas，测试用 stub 暴露导出方法。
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
  ],
  risk_types: [
    { key: 'cash', label: '活钱' },
    { key: 'fixed', label: '固定' },
    { key: 'none', label: '不标记' },
  ],
  currencies: [{ key: 'CNY', label: '人民币', symbol: '¥' }],
  consent_policy_version: 'v1',
  consent_required: false,
}

const item = {
  id: 1,
  name: '招行活期',
  category: 'liquid',
  sub_type: 'bank_current',
  amount_cents: 1_000_000,
  currency: 'CNY',
  risk_type: 'none',
  member_id: null,
  member_name: '',
  note: '工资卡',
  version: 1,
  updated_at: '2026-10-01T10:00:00Z',
}

function listResult(overrides: Record<string, unknown> = {}) {
  return { items: [item], total: 1, sum_cents: 1_000_000, category_counts: { liquid: 1 }, ...overrides }
}

const summary = {
  groups: [
    { category: 'liquid', label: '流动资金', kind: 'asset', color: '#E9A66B', amount_cents: 1_000_000, count: 1, children: [] },
    { category: 'fixed', label: '固定资产', kind: 'asset', color: '#9DBCC4', amount_cents: 2_000_000, count: 1, children: [] },
    { category: 'liability', label: '负债', kind: 'liability', color: '#B9B4C7', amount_cents: 500_000, count: 1, children: [] },
  ],
  total_asset_cents: 3_000_000,
  total_liability_cents: 500_000,
  net_asset_cents: 2_500_000,
  item_count: 2,
  updated_at: '2026-10-01T10:00:00Z',
  has_foreign: false,
  consent_required: false,
}

function buildRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/ledger/items', name: 'ledger-items', component: LedgerItems },
      { path: '/ledger', name: 'ledger-dashboard', component: { template: '<div />' } },
      { path: '/ledger/update', name: 'ledger-update', component: { template: '<div />' } },
    ],
  })
}

async function mountView() {
  const router = buildRouter()
  router.push('/ledger/items')
  await router.isReady()
  const wrapper = mount(LedgerItems, { global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  resetLedgerMetaCache()
  sessionStorage.clear()
  useLedgerPrivacy().show()
  Object.values({ getMeta, getConsent, acceptConsent, listMembers, listItems, getSummary, createItem, updateItem, deleteItem, exportLedger, importLedger, getDeletion, requestDeletion, cancelDeletion, downloadBlob, watermarkDataURL, getMe, passwordLogin }).forEach((fn) => fn.mockReset())

  getMeta.mockResolvedValue(meta)
  getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-10-01T00:00:00Z' })
  listMembers.mockResolvedValue([{ id: 3, name: '配偶', sort_order: 1 }])
  listItems.mockResolvedValue(listResult())
  getSummary.mockResolvedValue(summary)
  watermarkDataURL.mockResolvedValue('data:image/png;base64,QQ==')
  getDeletion.mockResolvedValue({ status: 'none', requested_at: null, execute_after: null, days_left: 0 })
  createItem.mockResolvedValue({ ...item, id: 9 })
  updateItem.mockResolvedValue({ ...item, version: 2 })
  deleteItem.mockResolvedValue(undefined)
  exportLedger.mockResolvedValue({ blob: new Blob(['{}']), filename: '账本.json' })
  importLedger.mockResolvedValue({
    mode: 'replace',
    items: 2,
    members: 1,
    snapshots: 1,
    valuations: 0,
    cash_flows: 0,
    cashflow_items: 1,
    cashflow_entries: 0,
  })
  requestDeletion.mockResolvedValue({
    status: 'pending',
    requested_at: '2026-10-23T00:00:00Z',
    execute_after: '2026-11-22T00:00:00Z',
    days_left: 30,
  })
  cancelDeletion.mockResolvedValue({ status: 'cancelled', requested_at: null, execute_after: null, days_left: 0 })
  getMe.mockResolvedValue({ id: 1, account: '13800001234', phone: '13800001234', email: null, name: '小明', email_verified: false })
})

describe('LedgerItems.vue 明细', () => {
  it('渲染条目、合计与分页信息', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="item-row-1"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('招行活期')
    expect(wrapper.find('[data-test="items-sum"]').text()).toBe('10,000.00')
    expect(wrapper.text()).toContain('金额合计（扣除负债）')
    expect(wrapper.text()).toContain('1 / 1')
  })

  it('已有资产时右上角显示「更新资产」，点击进入更新流程', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="items-fixed-picker"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="add-item"]').exists()).toBe(false)

    const button = wrapper.find('[data-test="open-update-assets"]')
    expect(button.exists()).toBe(true)
    expect(button.text()).toContain('更新资产')

    await button.trigger('click')
    await flushPromises()
    expect((wrapper.vm as unknown as { $route: { path: string } }).$route.path).toBe('/ledger/update')
  })

  it('还没有资产时右上角显示「添加资产」，分类与子类在弹窗内选择', async () => {
    getSummary.mockResolvedValue({
      ...summary,
      groups: [],
      total_asset_cents: 0,
      total_liability_cents: 0,
      net_asset_cents: 0,
      item_count: 0,
    })
    const wrapper = await mountView()
    const button = wrapper.find('[data-test="add-item"]')
    expect(button.exists()).toBe(true)
    expect(button.text()).toContain('添加资产')
    expect(wrapper.find('[data-test="open-update-assets"]').exists()).toBe(false)

    await button.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="asset-flow-title"]').text()).toBe('添加资产')
    expect(wrapper.findAll('[data-test^="update-step-"]').map((item) => item.find('span').text())).toEqual([
      '流动资金',
      '固定资产',
    ])

    // 已添加条目按成员分组展示名称、金额与更新日期。
    const group = wrapper.find('[data-test="asset-flow-group-self"]')
    expect(group.text()).toContain('我')
    expect(group.text()).toContain('招行活期')
    expect(group.text()).toContain('¥ 10,000.00')
    expect(group.text()).toContain('10月01日')

    await wrapper.find('[data-test="asset-flow-more"]').trigger('click')
    expect(wrapper.find('[data-test="subtype-sheet"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="subtype-title"]').text()).toBe('更多流动资金')
    expect(wrapper.find('[data-test="subtype-bank_current"]').text()).toContain('银行活期')
  })

  it('桑基图位于明细列表之前，页头成员胶囊同时聚合图表与明细', async () => {
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="items-composition"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="composition-chart"]').exists()).toBe(true)

    const html = wrapper.html()
    expect(html.indexOf('data-test="items-composition"')).toBeLessThan(html.indexOf('data-test="item-row-1"'))

    // 归属成员以页头标题右侧的胶囊按钮呈现，样式与投资收益页一致。
    const group = wrapper.find('header [data-test="items-member-filter"]')
    expect(group.exists()).toBe(true)
    expect(group.findAll('button').map((item) => item.text())).toEqual(['全部', '我', '配偶'])
    expect(wrapper.find('[data-test="items-member-all"]').attributes('aria-pressed')).toBe('true')

    const spouseItem = { ...item, id: 2, name: '配偶车产', member_id: 3, member_name: '配偶', amount_cents: 200000 }
    listItems.mockResolvedValue(listResult({ items: [item, spouseItem], total: 2, sum_cents: 1_200_000 }))
    getSummary.mockClear()
    listItems.mockClear()
    await wrapper.find('[data-test="items-member-3"]').trigger('click')
    await flushPromises()
    expect(getSummary).toHaveBeenLastCalledWith('3')
    expect(wrapper.find('[data-test="items-member-3"]').attributes('aria-pressed')).toBe('true')
    // 明细列表与资产组成共用同一成员筛选，改为取回结果集在内存中过滤。
    expect(listItems).toHaveBeenCalledWith(expect.objectContaining({ offset: 0, limit: 500 }))
    expect(wrapper.find('[data-test="item-row-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="item-row-2"]').exists()).toBe(true)

    await wrapper.find('[data-test="items-member-self"]').trigger('click')
    await flushPromises()
    expect(getSummary).toHaveBeenLastCalledWith('self')
    expect(wrapper.find('[data-test="item-row-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="item-row-2"]').exists()).toBe(false)

    await wrapper.find('[data-test="items-member-all"]').trigger('click')
    await flushPromises()
    expect(getSummary).toHaveBeenLastCalledWith('')
    expect(wrapper.find('[data-test="items-member-all"]').attributes('aria-pressed')).toBe('true')
  })

  it('隐藏金额模式与全局隐藏态同步', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="mode-hidden"]').trigger('click')
    await flushPromises()
    expect(useLedgerPrivacy().hidden.value).toBe(true)
  })

  it('下载资产组成图时叠加会话水印', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="download-composition"]').trigger('click')
    await flushPromises()
    expect(watermarkDataURL).toHaveBeenCalledWith('data:image/png;base64,QQ==')
    expect(downloadBlob).toHaveBeenCalledWith(expect.any(Blob), expect.stringContaining('资产组成-'))
  })

  it('分类筛选带 category 参数重新查询', async () => {
    const wrapper = await mountView()
    listItems.mockClear()
    await wrapper.find('[data-test="filter-fixed"]').trigger('click')
    await flushPromises()
    expect(listItems).toHaveBeenCalledWith(expect.objectContaining({ category: 'fixed', offset: 0, limit: 10 }))
  })

  it('选择成员后改为取回结果集在内存中过滤，合计扣除负债', async () => {
    const wrapper = await mountView()
    listItems.mockClear()
    const liability = { ...item, id: 2, name: '房贷', category: 'liability', sub_type: 'mortgage', amount_cents: 400_000 }
    listItems.mockResolvedValue(listResult({ items: [item, liability], total: 2, sum_cents: 600_000 }))
    await wrapper.find('[data-test="items-member-self"]').trigger('click')
    await flushPromises()
    expect(listItems).toHaveBeenCalledWith(expect.objectContaining({ offset: 0, limit: 500 }))
    expect(wrapper.find('[data-test="item-row-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="items-sum"]').text()).toBe('6,000.00')
  })

  it('删除需二次确认，确认后调用删除接口', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="remove-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('删除这条记录？')

    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()
    expect(deleteItem).toHaveBeenCalledWith(1)
    expect(wrapper.text()).not.toContain('删除这条记录？')
  })

  it('新增资产按「分类 → 子类 → 录入」流程提交后刷新列表', async () => {
    getSummary.mockResolvedValue({
      ...summary,
      groups: [],
      total_asset_cents: 0,
      total_liability_cents: 0,
      net_asset_cents: 0,
      item_count: 0,
    })
    const wrapper = await mountView()
    await wrapper.find('[data-test="add-item"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-test="asset-flow-more"]').trigger('click')
    await wrapper.find('[data-test="subtype-bank_current"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="asset-title"]').text()).toBe('添加银行活期')
    const dateInput = wrapper.find('[data-test="asset-updated-at"]')
    expect((dateInput.element as HTMLInputElement).value).toBe(todayISODate())
    await dateInput.setValue('2023-12-31')
    await wrapper.find('[data-test="asset-name"]').setValue('招行定期')
    await wrapper.find('[data-test="asset-amount"]').setValue('5000')

    listItems.mockResolvedValue(
      listResult({
        items: [{ ...item, id: 2, name: '招行定期', amount_cents: 500000 }],
      }),
    )
    await wrapper.find('[data-test="asset-submit"]').trigger('click')
    await flushPromises()

    expect(createItem).toHaveBeenCalledWith(
      expect.objectContaining({
        name: '招行定期',
        category: 'liquid',
        sub_type: 'bank_current',
        amount_cents: 500000,
        updated_at: '2023-12-31',
      }),
    )
    // 新增后弹窗保留，录入层收起，分组列表出现新条目。
    expect(wrapper.find('[data-test="asset-flow"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="asset-sheet"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="asset-flow-group-self"]').text()).toContain('招行定期')

    // 下一步切到固定资产，而不是回到资产组成页。
    await wrapper.find('[data-test="asset-flow-next"]').trigger('click')
    expect(wrapper.find('[data-test="update-step-fixed"]').attributes('aria-current')).toBe('step')
    expect(wrapper.find('[data-test="asset-flow"]').exists()).toBe(true)
  })

  it('点击条目进入「更新资产」录入弹层并按 version 提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="edit-1"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="asset-flow-title"]').text()).toBe('更新资产')
    expect(wrapper.find('[data-test="asset-title"]').text()).toBe('编辑银行活期')
    expect((wrapper.find('[data-test="asset-name"]').element as HTMLInputElement).value).toBe('招行活期')
    const dateInput = wrapper.find('[data-test="asset-updated-at"]')
    expect((dateInput.element as HTMLInputElement).value).toBe(todayISODate())
    expect(wrapper.find('[data-test="asset-risk-fixed"]').text()).toBe('固定')

    await dateInput.setValue('2024-01-02')
    await wrapper.find('[data-test="asset-risk-fixed"]').trigger('click')
    await wrapper.find('[data-test="asset-amount"]').setValue('6000')
    await wrapper.find('[data-test="asset-submit"]').trigger('click')
    await flushPromises()

    expect(updateItem).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ amount_cents: 600000, updated_at: '2024-01-02', risk_type: 'fixed' }),
      1,
    )
  })

  it('导出遇到 428 时弹出重认证，验证成功后自动重试', async () => {
    exportLedger.mockRejectedValueOnce({ response: { status: 428 } })
    const wrapper = await mountView()

    await wrapper.find('[data-test="export-data"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('重新验证身份')

    await wrapper.findComponent(ReauthDialog).vm.$emit('success')
    await flushPromises()

    expect(exportLedger).toHaveBeenCalledTimes(2)
    expect(downloadBlob).toHaveBeenCalledWith(expect.any(Blob), '账本.json')
  })

  it('导入恢复需二次确认，成功后刷新数据并展示提示', async () => {
    const wrapper = await mountView()
    const input = wrapper.find('[data-test="import-file-input"]')
    const raw = '{"exported_at":"2026-03-15T00:00:00Z","items":[]}'
    const file = { name: '家庭资产账本-导出-20260315.json', text: async () => raw } as unknown as File
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')
    await flushPromises()

    expect(wrapper.text()).toContain('导入并恢复账本？')
    expect(wrapper.text()).toContain('覆盖当前账本')
    listItems.mockClear()
    getSummary.mockClear()
    listMembers.mockClear()

    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(importLedger).toHaveBeenCalledWith(raw, 'replace')
    expect(listItems).toHaveBeenCalled()
    expect(getSummary).toHaveBeenCalled()
    expect(listMembers).toHaveBeenCalled()
    expect(wrapper.find('[data-test="import-notice"]').text()).toContain('已恢复 2 条资产记录')
    expect(wrapper.text()).not.toContain('导入并恢复账本？')
  })

  it('导入遇到 428 时弹出重认证，验证成功后自动重试并刷新', async () => {
    importLedger.mockRejectedValueOnce({ response: { status: 428 } })
    const wrapper = await mountView()
    const input = wrapper.find('[data-test="import-file-input"]')
    const file = { name: '备份.json', text: async () => '{"exported_at":"2026-03-15T00:00:00Z"}' } as unknown as File
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('重新验证身份')
    await wrapper.findComponent(ReauthDialog).vm.$emit('success')
    await flushPromises()

    expect(importLedger).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-test="import-notice"]').exists()).toBe(true)
  })

  it('导入失败展示服务端错误信息', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    importLedger.mockRejectedValueOnce({
      response: { status: 400, data: { message: '导入文件不是有效的账本导出 JSON' } },
    })
    const wrapper = await mountView()
    const input = wrapper.find('[data-test="import-file-input"]')
    const file = { name: '损坏.json', text: async () => '{}' } as unknown as File
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="items-error"]').text()).toContain('导入文件不是有效的账本导出 JSON')
    errorSpy.mockRestore()
  })

  it('读取导入文件失败时展示错误', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = await mountView()
    const input = wrapper.find('[data-test="import-file-input"]')
    const file = { name: '坏文件.json', text: async () => Promise.reject(new Error('read failed')) } as unknown as File
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="items-error"]').text()).toContain('读取导入文件失败')
    errorSpy.mockRestore()
  })

  it('申请注销后展示冷静期提示', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-deletion"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="request-deletion"]').trigger('click')
    await flushPromises()

    expect(requestDeletion).toHaveBeenCalled()
    expect(wrapper.find('[data-test="deletion-hint"]').text()).toContain('30 天')
  })

  it('冷静期提示条可直接撤销注销', async () => {
    getDeletion.mockResolvedValue({
      status: 'pending',
      requested_at: '2026-10-23T00:00:00Z',
      execute_after: '2026-11-22T00:00:00Z',
      days_left: 30,
    })
    const wrapper = await mountView()
    await flushPromises()

    const cancel = wrapper.find('[data-test="cancel-deletion"]')
    expect(cancel.exists()).toBe(true)
    await cancel.trigger('click')
    await flushPromises()

    expect(cancelDeletion).toHaveBeenCalled()
    expect(wrapper.find('[data-test="deletion-hint"]').exists()).toBe(false)
  })

  it('无资产时桑基图展示空态与添加入口，而不是空白画布', async () => {
    getSummary.mockResolvedValue({
      ...summary,
      groups: [],
      total_asset_cents: 0,
      total_liability_cents: 0,
      net_asset_cents: 0,
      item_count: 0,
    })
    listItems.mockResolvedValue(listResult({ items: [], total: 0, sum_cents: 0, category_counts: {} }))
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="add-item"]').text()).toContain('添加资产')

    const empty = wrapper.find('[data-test="composition-chart-empty"]')
    expect(empty.exists()).toBe(true)
    expect(empty.text()).toContain('还没有资产记录')

    await wrapper.find('[data-test="composition-empty-add"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="asset-flow-title"]').text()).toBe('添加资产')
  })

  it('空列表时引导添加第一笔资产', async () => {
    listItems.mockResolvedValue(listResult({ items: [], total: 0, sum_cents: 0, category_counts: {} }))
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('还没有记录，先添加第一笔资产')
  })

  it('列表加载失败展示错误', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    listItems.mockRejectedValue({ response: { data: { message: '解密失败' } } })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="items-error"]').text()).toContain('解密失败')
    errorSpy.mockRestore()
  })
})
