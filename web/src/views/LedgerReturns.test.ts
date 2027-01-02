import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { VueWrapper } from '@vue/test-utils'
import LedgerReturns from './LedgerReturns.vue'
import ReturnsChart from '../components/ledger/ReturnsChart.vue'
import ReturnsRecordList from '../components/ledger/ReturnsRecordList.vue'
import { resetLedgerMetaCache } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { todayISODate } from '../utils/returns'
import type { LedgerReturns as LedgerReturnsView, PortfolioAsset } from '../api/ledger'

const mocks = vi.hoisted(() => ({
  getMeta: vi.fn(),
  getConsent: vi.fn(),
  listMembers: vi.fn(),
  getReturns: vi.fn(),
  listAssets: vi.fn(),
  listTrades: vi.fn(),
  listCashFlows: vi.fn(),
  listCashAdjustments: vi.fn(),
  listShareAdjustments: vi.fn(),
  listValuations: vi.fn(),
  getCashAccount: vi.fn(),
  getMarketStatus: vi.fn(),
  createTrade: vi.fn(),
  updateTrade: vi.fn(),
  createCashFlow: vi.fn(),
  createAsset: vi.fn(),
  createMember: vi.fn(),
  updateAsset: vi.fn(),
  setCashAccount: vi.fn(),
  createCashAdjustment: vi.fn(),
  createDividendReinvestment: vi.fn(),
  createShareAdjustment: vi.fn(),
  upsertValuation: vi.fn(),
  searchMarketSymbols: vi.fn(),
  refreshMarketQuotes: vi.fn(),
  deleteTrade: vi.fn(),
  deleteCashFlow: vi.fn(),
  deleteValuation: vi.fn(),
  deleteCashAdjustment: vi.fn(),
  deleteShareAdjustment: vi.fn(),
  downloadBlob: vi.fn(),
  watermarkDataURL: vi.fn(),
  composeReturnsImage: vi.fn(),
}))

// 只替换页面用到的接口，避免 importActual 触发 api/index → useAuth → localStorage。
vi.mock('../api/ledger', () => ({
  ...mocks,
  acceptConsent: vi.fn(),
  errorMessage: (error: unknown, fallback = '操作失败') =>
    (error as { response?: { data?: { message?: string } } })?.response?.data?.message || fallback,
}))

vi.mock('../utils/watermark', () => ({
  downloadBlob: mocks.downloadBlob,
  watermarkDataURL: mocks.watermarkDataURL,
  dataURLToBlob: () => new Blob(['x'], { type: 'image/png' }),
}))

vi.mock('../utils/returnsImage', () => ({
  composeReturnsImage: mocks.composeReturnsImage,
}))

// 图表依赖 canvas，测试用 stub 暴露导出方法。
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
    { key: 'investment', label: '投资理财', kind: 'asset', color: '#A9A3D4', sub_types: [], description: '' },
  ],
  risk_types: [],
  currencies: [],
  consent_policy_version: 'v1',
  consent_required: false,
}

const assetFixture: PortfolioAsset = {
  id: 1,
  symbol: '600519',
  name: '贵州茅台',
  alias: '贵州茅台',
  kind: 'stock',
  kind_label: '股票',
  market: 'SH',
  currency: 'CNY',
  archived: false,
  created_at: '',
}

const tradeFixture = {
  id: 41,
  asset_id: 1,
  symbol: '600519',
  name: '贵州茅台',
  trade_date: '2026-01-05',
  direction: 'buy' as const,
  status: 'confirmed' as const,
  risk_type: 'long' as const,
  shares_scaled: 1_000_000,
  price_scaled: 500_000,
  fee_cents: 0,
  amount_cents: 500_000,
  note: '',
  member_id: null,
  member_name: '',
  created_at: '',
}

const flowFixture = {
  id: 31,
  flow_date: '2026-01-02',
  direction: 'in' as const,
  amount_cents: 100_000,
  note: '年终奖转入',
  member_id: null,
  member_name: '',
  created_at: '',
}

const returnsFixture: LedgerReturnsView = {
  scope: 'investment',
  asset_cents: 782_405_131,
  cash_cents: 123_400,
  cumulative_return_cents: 273_471_618,
  mwr: 0.5566,
  annualized: 0.0498,
  twr: 0.4123,
  first_date: '2017-09-24',
  last_date: '2026-11-22',
  days: 3347,
  record_count: 553,
  flow_count: 2,
  pending_trades: 0,
  has_foreign: false,
  series: [
    { date: '2017-09-24', value_cents: 100_00, cumulative_return_cents: -163_300_000 },
    { date: '2026-11-22', value_cents: 782_405_131, cumulative_return_cents: 273_471_618 },
  ],
  flows: [{ date: '2018-01-05', direction: 'in', cumulative_return_cents: -100_000 }],
  positions: [
    {
      asset_id: 1,
      symbol: '600519',
      name: '贵州茅台',
      kind: 'stock',
      member_id: 1,
      member_name: '张三',
      shares_scaled: 600_000,
      cost_cents: 300_000,
      price_scaled: 1_500_000,
      price_date: '2026-11-22',
      value_cents: 900_000,
      pnl_cents: 600_000,
      stale_days: 0,
    },
    {
      asset_id: 1,
      symbol: '600519',
      name: '贵州茅台',
      kind: 'stock',
      member_id: 2,
      member_name: '李四',
      shares_scaled: 400_000,
      cost_cents: 200_000,
      price_scaled: 1_500_000,
      price_date: '2026-11-22',
      value_cents: 600_000,
      pnl_cents: 400_000,
      stale_days: 0,
    },
  ],
  asset_series: [
    {
      symbol: '600519',
      name: '贵州茅台',
      kind: 'stock',
      cumulative_return_cents: 120_000,
      value_cents: 900_000,
      mwr: 0.25,
      annualized: 0.1,
      twr: 0.2,
      days: 3347,
      series: [
        { date: '2017-09-24', value_cents: 100_00, cumulative_return_cents: 0 },
        { date: '2026-11-22', value_cents: 900_000, cumulative_return_cents: 120_000 },
      ],
    },
    {
      symbol: '000001',
      name: '平安银行',
      kind: 'stock',
      cumulative_return_cents: -5_000,
      value_cents: 50_000,
      mwr: null,
      annualized: null,
      twr: -0.1,
      days: 3347,
      series: [
        { date: '2017-09-24', value_cents: 100_00, cumulative_return_cents: 0 },
        { date: '2026-11-22', value_cents: 50_000, cumulative_return_cents: -5_000 },
      ],
    },
  ],
  last_quote_date: '2026-11-22',
  missing_dates: [],
  missing_ranges: [],
  missing_date_count: 0,
  override_dates: [],
  quote_provider: 'mock',
}

async function mountView() {
  const wrapper = mount(LedgerReturns)
  await flushPromises()
  return wrapper
}

async function expandHoldingsDetail(wrapper: VueWrapper) {
  await wrapper.find('[data-test="toggle-holdings-detail"]').trigger('click')
}

beforeEach(() => {
  resetLedgerMetaCache()
  sessionStorage.clear()
  useLedgerPrivacy().show()
  Object.values(mocks).forEach((fn) => fn.mockReset())
  mocks.getMeta.mockResolvedValue(meta)
  mocks.getConsent.mockResolvedValue({ policy_version: 'v1', required: false, consented_at: '2026-11-01T00:00:00Z' })
  mocks.listMembers.mockResolvedValue([])
  mocks.getReturns.mockResolvedValue(returnsFixture)
  mocks.listAssets.mockResolvedValue([assetFixture])
  mocks.listTrades.mockResolvedValue([tradeFixture])
  mocks.listCashFlows.mockResolvedValue([flowFixture])
  mocks.listCashAdjustments.mockResolvedValue([])
  mocks.listShareAdjustments.mockResolvedValue([])
  mocks.listValuations.mockResolvedValue([])
  mocks.getCashAccount.mockResolvedValue({ currency: 'CNY', opening_date: '2026-01-01', opening_cents: 0 })
  mocks.getMarketStatus.mockResolvedValue({
    provider: 'mock',
    last_quote_date: '2026-11-22',
    tracked_symbols: 1,
    coverage_percent: 100,
    missing_dates: [],
  })
  mocks.createTrade.mockResolvedValue(tradeFixture)
  mocks.updateTrade.mockResolvedValue(tradeFixture)
  mocks.createCashFlow.mockResolvedValue(flowFixture)
  mocks.createAsset.mockResolvedValue(assetFixture)
  mocks.createMember.mockResolvedValue({ id: 9, name: '成员', sort_order: 0, visible: true })
  mocks.updateAsset.mockResolvedValue({ ...assetFixture, archived: true })
  mocks.setCashAccount.mockResolvedValue({ currency: 'CNY', opening_date: '2026-01-01', opening_cents: 0 })
  mocks.createCashAdjustment.mockResolvedValue({})
  mocks.createDividendReinvestment.mockResolvedValue({ price_scaled: 500000, amount_cents: 500000 })
  mocks.createShareAdjustment.mockResolvedValue({ id: 1 })
  mocks.upsertValuation.mockResolvedValue({ id: 1, value_date: '2026-11-01', value_cents: 100_00, updated_at: '' })
  mocks.deleteTrade.mockResolvedValue(undefined)
  mocks.deleteCashFlow.mockResolvedValue(undefined)
  mocks.deleteValuation.mockResolvedValue(undefined)
  mocks.deleteCashAdjustment.mockResolvedValue(undefined)
  mocks.deleteShareAdjustment.mockResolvedValue(undefined)
  mocks.refreshMarketQuotes.mockResolvedValue({
    refreshed: 1,
    status: { provider: 'mock', last_quote_date: '2026-11-23', tracked_symbols: 1, coverage_percent: 100, missing_dates: [] },
  })
  mocks.watermarkDataURL.mockResolvedValue('data:image/png;base64,QQ==')
  mocks.composeReturnsImage.mockResolvedValue('data:image/png;base64,COMPOSED')
})

describe('LedgerReturns.vue 收益页（自动核算）', () => {
  it('展示指标、持仓、现金、行情状态与图例', async () => {
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="returns-asset"]').text()).toBe('7,824,051.31')
    expect(wrapper.find('[data-test="returns-cumulative"]').text()).toBe('+2,734,716.18')
    expect(wrapper.find('[data-test="returns-twr"]').text()).toBe('+41.23%')
    expect(wrapper.find('[data-test="returns-mwr"]').text()).toBe('+55.66%')
    expect(wrapper.find('[data-test="returns-annualized"]').text()).toBe('+4.98%')
    expect(wrapper.find('[data-test="returns-status"]').text()).toContain('2026-11-22')
    expect(wrapper.find('[data-test="returns-chart"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="holdings-chart"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="holdings-total"]').text()).toBe('15,000.00')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').text()).toContain('股票')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').text()).toContain('100.00%')
    expect(wrapper.find('[data-test="toggle-holdings-detail"]').text()).toContain('查看详细数据')
    expect(wrapper.find('[data-test="toggle-holdings-detail"]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-test="holdings-detail"]').exists()).toBe(false)

    await expandHoldingsDetail(wrapper)
    expect(wrapper.find('[data-test="toggle-holdings-detail"]').text()).toContain('收起详细数据')
    expect(wrapper.find('[data-test="toggle-holdings-detail"]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[data-test="returns-cash"]').text()).toBe('1,234.00')
    expect(wrapper.find('[data-test="returns-positions"]').text()).toContain('贵州茅台')
    expect(wrapper.find('[data-test="returns-positions"]').text()).toContain('60 股')
    expect(wrapper.find('[data-test="returns-positions"]').text()).toContain('张三')
    expect(wrapper.find('[data-test="returns-positions"]').text()).toContain('李四')
    expect(wrapper.find('[data-test="returns-stats"]').text()).toContain('553 笔交易')
    expect(wrapper.find('[data-test="returns-stats"]').text()).toContain('持有 1 个标的')

    await wrapper.find('[data-test="returns-chart-fullscreen"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="returns-chart-card"]').attributes('data-fullscreen')).toBe('true')
    expect(wrapper.findComponent(ReturnsChart).props('fullscreen')).toBe(true)
    await wrapper.find('[data-test="returns-chart-fullscreen"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="returns-chart-card"]').attributes('data-fullscreen')).toBe('false')
  })

  it('持仓构成饼图按五类展示，点击查看详细数据再展开持仓明细', async () => {
    const asset = (id: number, symbol: string, name: string, alias: string, kind: PortfolioAsset['kind']): PortfolioAsset => ({
      ...assetFixture,
      id,
      symbol,
      name,
      alias,
      kind,
    })
    mocks.listAssets.mockResolvedValue([
      asset(1, '600519', '贵州茅台', '贵州茅台', 'stock'),
      asset(2, '110020', '易方达沪深300ETF联接A', '宽基', 'fund_otc'),
      asset(3, '003949', '兴全稳泰债券A', '稳泰', 'fund_otc'),
      asset(4, '001821', '兴全天添益货币B', '天添益', 'fund_otc'),
      asset(5, '012345', '易方达蓝筹精选混合', '蓝筹', 'fund_otc'),
    ])
    const position = (assetId: number, symbol: string, name: string, kind: PortfolioAsset['kind'], valueCents: number) => ({
      ...returnsFixture.positions[0],
      asset_id: assetId,
      symbol,
      name,
      kind,
      value_cents: valueCents,
    })
    mocks.getReturns.mockResolvedValue({
      ...returnsFixture,
      positions: [
        position(1, '600519', '贵州茅台', 'stock', 500_000),
        position(2, '110020', '宽基', 'fund_otc', 300_000),
        position(3, '003949', '稳泰', 'fund_otc', 100_000),
        position(4, '001821', '天添益', 'fund_otc', 50_000),
        position(5, '012345', '蓝筹', 'fund_otc', 50_000),
      ],
    })
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="holdings-total"]').text()).toBe('10,000.00')
    expect(wrapper.find('[data-test="holdings-legend-index_fund"]').text()).toContain('30.00%')
    expect(wrapper.find('[data-test="holdings-legend-bond_fund"]').text()).toContain('10.00%')
    expect(wrapper.find('[data-test="holdings-legend-money_fund"]').text()).toContain('5.00%')
    expect(wrapper.find('[data-test="holdings-legend-mixed_fund"]').text()).toContain('5.00%')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').text()).toContain('50.00%')
    expect(wrapper.find('[data-test="holdings-detail"]').exists()).toBe(false)

    await expandHoldingsDetail(wrapper)
    expect(wrapper.find('[data-test="holdings-detail"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-test="position-row"]')).toHaveLength(5)
  })

  it('历史行情缺失时提示真实缺失天数、区间与估算口径', async () => {
    mocks.getReturns.mockResolvedValue({
      ...returnsFixture,
      missing_dates: ['2024-12-30', '2024-12-31'],
      missing_ranges: [{ start: '2024-12-30', end: '2024-12-31', count: 2 }],
      missing_date_count: 128,
    })
    const wrapper = await mountView()

    const hint = wrapper.find('[data-test="returns-missing"]')
    expect(hint.exists()).toBe(true)
    expect(hint.text()).toContain('128 个交易日')
    expect(hint.text()).toContain('2024-12-30 ~ 2024-12-31')
    expect(hint.text()).toContain('缺失区间按成交价估算')
  })

  it('历史行情完整时不展示缺失提示', async () => {
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="returns-missing"]').exists()).toBe(false)
  })

  it('四项指标的问号悬停提示给出计算方法', async () => {
    const wrapper = await mountView()

    const cumulative = wrapper.find('[data-test="metric-help-cumulative"]')
    expect(cumulative.exists()).toBe(true)
    expect(cumulative.attributes('role')).toBe('tooltip')
    expect(cumulative.text()).toContain('当前市值 − 本金基数')
    expect(cumulative.classes()).toContain('opacity-0')
    expect(cumulative.classes()).toContain('group-hover:opacity-100')
    expect(wrapper.find('[data-test="help-cumulative"]').attributes('aria-describedby')).toBe('metric-help-cumulative')

    expect(wrapper.find('[data-test="metric-help-twr"]').text()).toContain('∏(1 + 日收益率)')
    expect(wrapper.find('[data-test="metric-help-mwr"]').text()).toContain('XIRR')
    expect(wrapper.find('[data-test="metric-help-annualized"]').text()).toContain('365')
  })

  it('可切换全部资产或单个资产的累计收益曲线', async () => {
    const wrapper = await mountView()
    const chart = wrapper.findComponent(ReturnsChart)
    const filter = wrapper.find('[data-test="returns-asset-filter"]')

    expect(filter.findAll('option').map((item) => item.text())).toEqual(['全部资产', '贵州茅台', '平安银行'])
    expect(chart.props('series')).toEqual(returnsFixture.series)
    expect(chart.props('flows')).toEqual(returnsFixture.flows)

    await filter.setValue('600519')
    expect(chart.props('series')).toEqual(returnsFixture.asset_series[0].series)
    expect(chart.props('flows')).toEqual([])
    expect(wrapper.text()).toContain('资产累计收益')
    expect(wrapper.find('[data-test="returns-flow-legend"]').exists()).toBe(false)

    await filter.setValue('')
    expect(chart.props('series')).toEqual(returnsFixture.series)
    expect(chart.props('flows')).toEqual(returnsFixture.flows)
    expect(wrapper.text()).toContain('资金投入')
  })

  it('选择资产后指标卡切换为该资产口径', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="returns-asset-filter"]').setValue('600519')

    expect(wrapper.find('[data-test="returns-asset"]').text()).toBe('9,000.00')
    expect(wrapper.find('[data-test="returns-cumulative"]').text()).toBe('+1,200.00')
    expect(wrapper.find('[data-test="returns-twr"]').text()).toBe('+20.00%')
    expect(wrapper.find('[data-test="returns-mwr"]').text()).toBe('+25.00%')
    expect(wrapper.find('[data-test="returns-annualized"]').text()).toBe('+10.00%')

    await wrapper.find('[data-test="returns-asset-filter"]').setValue('')
    expect(wrapper.find('[data-test="returns-asset"]').text()).toBe('7,824,051.31')
    expect(wrapper.find('[data-test="returns-cumulative"]').text()).toBe('+2,734,716.18')
  })

  it('页面级归属成员胶囊联动收益、持仓与管理记录', async () => {
    mocks.listTrades.mockResolvedValue([
      { ...tradeFixture, id: 1, member_id: 1, member_name: '张三' },
      { ...tradeFixture, id: 2, member_id: 2, member_name: '李四' },
    ])
    const wrapper = await mountView()
    const group = wrapper.find('[data-test="returns-member-filter"]')
    const all = wrapper.find('[data-test="returns-member-all"]')

    expect(group.findAll('button').map((item) => item.text())).toEqual(['全部', '张三', '李四', '我'])
    expect(all.attributes('aria-pressed')).toBe('true')
    expect(all.classes()).toContain('bg-ledger-invest')
    await expandHoldingsDetail(wrapper)
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['张三', '李四'])

    const records = wrapper.findComponent(ReturnsRecordList)
    expect(records.props('trades')).toHaveLength(2)
    expect(records.props('scopeLabel')).toBe('')

    mocks.getReturns.mockResolvedValue({ ...returnsFixture, positions: [returnsFixture.positions[0]] })
    mocks.getReturns.mockClear()
    await wrapper.find('[data-test="returns-member-1"]').trigger('click')
    await flushPromises()

    expect(mocks.getReturns).toHaveBeenCalledWith({ member_id: 1 })
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['张三'])
    expect(all.attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('[data-test="returns-member-1"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-test="returns-member-1"]').classes()).toContain('bg-ledger-invest')
    expect(records.props('trades')).toHaveLength(1)
    expect(records.props('trades')[0].member_id).toBe(1)
    expect(records.props('flows')).toHaveLength(0)
    expect(records.props('valuations')).toEqual([])
    expect(records.props('scopeLabel')).toBe('张三')
  })

  it('家庭组内暂无记录的成员也可选，选中后按该成员口径请求', async () => {
    mocks.listMembers.mockResolvedValue([{ id: 3, name: '王五', sort_order: 0, visible: true }])
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="returns-member-filter"]').findAll('button').map((item) => item.text())).toContain('王五')

    mocks.getReturns.mockResolvedValue({
      ...returnsFixture,
      asset_cents: 0,
      cumulative_return_cents: 0,
      days: 0,
      record_count: 0,
      flow_count: 0,
      series: [],
      flows: [],
      positions: [],
      asset_series: [],
    })
    mocks.getReturns.mockClear()
    await wrapper.find('[data-test="returns-member-3"]').trigger('click')
    await flushPromises()

    expect(mocks.getReturns).toHaveBeenCalledWith({ member_id: 3 })
    expect(wrapper.find('[data-test="returns-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="holdings-composition-empty"]').text()).toBe('当前筛选范围内没有持仓。')
    await expandHoldingsDetail(wrapper)
    expect(wrapper.find('[data-test="positions-empty"]').text()).toBe('当前筛选范围内没有持仓。')
  })

  it('选择资产后持仓构成与明细同步过滤', async () => {
    const wrapper = await mountView()
    await expandHoldingsDetail(wrapper)
    expect(wrapper.findAll('[data-test="position-member"]')).toHaveLength(2)

    await wrapper.find('[data-test="returns-asset-filter"]').setValue('000001')
    expect(wrapper.find('[data-test="holdings-composition-empty"]').text()).toBe('当前筛选范围内没有持仓。')
    expect(wrapper.find('[data-test="positions-empty"]').text()).toBe('当前筛选范围内没有持仓。')

    await wrapper.find('[data-test="returns-asset-filter"]').setValue('600519')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-test="position-member"]')).toHaveLength(2)
  })

  it('点击持仓行查看该标的与归属成员的交易明细', async () => {
    mocks.listTrades.mockResolvedValue([
      { ...tradeFixture, id: 1, asset_id: 1, member_id: 1, member_name: '张三', trade_date: '2026-01-05' },
      { ...tradeFixture, id: 2, asset_id: 1, member_id: 2, member_name: '李四', trade_date: '2026-02-06' },
      { ...tradeFixture, id: 3, asset_id: 2, symbol: '000001', name: '平安银行', member_id: 1, member_name: '张三' },
    ])
    const wrapper = await mountView()
    await expandHoldingsDetail(wrapper)

    await wrapper.findAll('[data-test="position-row"]')[0].trigger('click')
    const drawer = wrapper.find('[data-test="position-trades"]')
    expect(drawer.exists()).toBe(true)
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('张三')
    expect(wrapper.findAll('[data-test="position-timeline-row"]')).toHaveLength(1)
    expect(wrapper.find('[data-test="position-timeline-row"]').text()).toContain('2026-01-05')

    await wrapper.find('[data-test="position-trades-close"]').trigger('click')
    expect(wrapper.find('[data-test="position-trades"]').exists()).toBe(false)

    await wrapper.findAll('[data-test="position-row"]')[1].trigger('click')
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('李四')
    expect(wrapper.find('[data-test="position-timeline-row"]').text()).toContain('2026-02-06')
  })

  it('持仓交易明细合并分红与份额调整，费用只显示合计并隔离其他成员与标的', async () => {
    mocks.listTrades.mockResolvedValue([
      { ...tradeFixture, id: 1, asset_id: 1, member_id: 1, member_name: '张三' },
    ])
    mocks.listCashAdjustments.mockResolvedValue([
      {
        id: 51,
        symbol: '600519',
        kind: 'dividend',
        adjust_date: '2026-01-10',
        amount_cents: 10_000,
        note: '年度分红',
        member_id: 1,
        member_name: '张三',
        created_at: '',
      },
      {
        id: 52,
        symbol: '600519',
        kind: 'fee',
        adjust_date: '2026-01-11',
        amount_cents: 300,
        note: '账户管理费',
        member_id: 1,
        member_name: '张三',
        created_at: '',
      },
      {
        id: 53,
        symbol: '600519',
        kind: 'dividend',
        adjust_date: '2026-01-12',
        amount_cents: 5_000,
        note: '李四分红',
        member_id: 2,
        member_name: '李四',
        created_at: '',
      },
      {
        id: 54,
        symbol: '000001',
        kind: 'dividend',
        adjust_date: '2026-01-13',
        amount_cents: 2_000,
        note: '其他标的分红',
        member_id: 1,
        member_name: '张三',
        created_at: '',
      },
    ])
    mocks.listShareAdjustments.mockResolvedValue([
      {
        id: 61,
        symbol: '600519',
        kind: 'split',
        adjust_date: '2026-01-15',
        ratio_from: 1,
        ratio_to: 2,
        note: '份额拆分',
        created_at: '',
      },
      {
        id: 62,
        symbol: '000001',
        kind: 'merge',
        adjust_date: '2026-01-16',
        ratio_from: 2,
        ratio_to: 1,
        note: '其他标的合并',
        created_at: '',
      },
    ])
    const wrapper = await mountView()
    await expandHoldingsDetail(wrapper)

    await wrapper.findAll('[data-test="position-row"]')[0].trigger('click')
    const text = wrapper.find('[data-test="position-trades"]').text()
    expect(text).toContain('年度分红')
    expect(text).toContain('份额拆分')
    expect(text).toContain('1 份 → 2 份')
    expect(text).not.toContain('账户管理费')
    expect(text).not.toContain('李四分红')
    expect(text).not.toContain('其他标的分红')
    expect(text).not.toContain('其他标的合并')
    expect(wrapper.find('[data-test="position-fees-total"]').text()).toContain('3.00 元')
    expect(wrapper.findAll('[data-test="position-timeline-row"]')).toHaveLength(3)

    await wrapper.find('[data-test="position-trades-close"]').trigger('click')
    await wrapper.findAll('[data-test="position-row"]')[1].trigger('click')
    const otherText = wrapper.find('[data-test="position-trades"]').text()
    expect(otherText).toContain('李四分红')
    expect(otherText).not.toContain('年度分红')
    expect(otherText).toContain('份额拆分')
  })

  it('切换归属成员时关闭已打开的交易明细抽屉', async () => {
    mocks.listTrades.mockResolvedValue([
      { ...tradeFixture, id: 1, member_id: 1, member_name: '张三' },
    ])
    const wrapper = await mountView()
    await expandHoldingsDetail(wrapper)
    await wrapper.findAll('[data-test="position-row"]')[0].trigger('click')
    expect(wrapper.find('[data-test="position-trades"]').exists()).toBe(true)

    await wrapper.find('[data-test="returns-member-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="position-trades"]').exists()).toBe(false)
  })

  it('单资产导出图带资产范围标签', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="returns-asset-filter"]').setValue('600519')
    await wrapper.find('[data-test="download-returns"]').trigger('click')
    await flushPromises()

    expect(mocks.composeReturnsImage).toHaveBeenCalledWith(
      'data:image/png;base64,QQ==',
      expect.objectContaining({ scopeLabel: '贵州茅台 累计收益' }),
    )
  })

  it('无数据时展示三步引导并禁用下载', async () => {
    mocks.getReturns.mockResolvedValue({
      ...returnsFixture,
      asset_cents: 0,
      cash_cents: 0,
      cumulative_return_cents: 0,
      mwr: null,
      annualized: null,
      twr: null,
      days: 0,
      record_count: 0,
      flow_count: 0,
      series: [],
      flows: [],
      positions: [],
      asset_series: [],
    })
    const wrapper = await mountView()

    expect(wrapper.find('[data-test="returns-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="returns-asset-filter"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="returns-mwr"]').text()).toBe('—')
    expect(wrapper.find('[data-test="download-returns"]').attributes('disabled')).toBeDefined()
  })

  it('记一笔交易：数量价格转定点后提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-trade"]').trigger('click')
    await wrapper.find('[data-test="trade-shares"]').setValue('100')
    await wrapper.find('[data-test="trade-price"]').setValue('50')
    await wrapper.find('[data-test="trade-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createTrade).toHaveBeenCalledWith({
      asset_id: 1,
      trade_date: todayISODate(),
      direction: 'buy',
      shares_scaled: 1_000_000,
      price_scaled: 500_000,
      fee_cents: 0,
      note: '',
      risk_type: 'long',
      unknown_price: false,
      member_id: null,
    })
    expect(wrapper.find('[data-test="trade-dialog"]').exists()).toBe(false)
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('记一笔交易：选择成员后按归属提交', async () => {
    mocks.listMembers.mockResolvedValue([{ id: 3, name: '配偶', sort_order: 0, visible: true }])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-trade"]').trigger('click')
    await wrapper.find('[data-test="trade-shares"]').setValue('100')
    await wrapper.find('[data-test="trade-price"]').setValue('50')
    await wrapper.find('[data-test="entry-member-3"]').trigger('click')
    await wrapper.find('[data-test="trade-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createTrade).toHaveBeenCalledWith({
      asset_id: 1,
      trade_date: todayISODate(),
      direction: 'buy',
      shares_scaled: 1_000_000,
      price_scaled: 500_000,
      fee_cents: 0,
      note: '',
      risk_type: 'long',
      unknown_price: false,
      member_id: 3,
    })
  })

  it('期初现金可以修改为 0', async () => {
    mocks.getCashAccount.mockResolvedValue({ currency: 'CNY', opening_date: '2026-01-01', opening_cents: 100_000 })
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-opening"]').trigger('click')

    const input = wrapper.find('[data-test="cash-opening-amount"]')
    expect((input.element as HTMLInputElement).value).toBe('1,000.00')
    await input.setValue('0')
    await wrapper.find('[data-test="cash-opening-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.setCashAccount).toHaveBeenCalledWith({
      currency: 'CNY',
      opening_date: '2026-01-01',
      opening_cents: 0,
    })
    expect(wrapper.find('[data-test="cash-opening-dialog"]').exists()).toBe(false)
  })

  it('记一笔时可直接添加成员，新成员出现在可选列表', async () => {
    mocks.createMember.mockResolvedValue({ id: 5, name: '孩子', sort_order: 1, visible: true })
    mocks.listMembers
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([{ id: 5, name: '孩子', sort_order: 1, visible: true }])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-cashflow"]').trigger('click')
    await wrapper.find('[data-test="entry-member-add"]').trigger('click')
    await wrapper.find('[data-test="entry-member-draft"]').setValue('孩子')
    await wrapper.find('[data-test="entry-member-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createMember).toHaveBeenCalledWith('孩子')
    expect(wrapper.find('[data-test="entry-member-5"]').exists()).toBe(true)
  })

  it('卖出超过可卖数量时拦截提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-trade"]').trigger('click')
    await wrapper.find('[data-test="trade-direction-sell"]').trigger('click')
    await wrapper.find('[data-test="trade-shares"]').setValue('200')
    await wrapper.find('[data-test="trade-price"]').setValue('50')
    await wrapper.find('[data-test="trade-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createTrade).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="trade-error"]').text()).toContain('超过该日可卖数量')
  })

  it('资金进出：按方向与金额提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-cashflow"]').trigger('click')
    await wrapper.find('[data-test="cashflow-direction-out"]').trigger('click')
    await wrapper.find('[data-test="cashflow-amount"]').setValue('1,000.00')
    await wrapper.find('[data-test="cashflow-note"]').setValue('取出装修')
    await wrapper.find('[data-test="cashflow-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createCashFlow).toHaveBeenCalledWith({
      flow_date: todayISODate(),
      direction: 'out',
      amount_cents: 100_000,
      note: '取出装修',
      member_id: null,
    })
    expect(wrapper.find('[data-test="cashflow-dialog"]').exists()).toBe(false)
  })

  it('资产库：输入代码自动带出资产名称', async () => {
    mocks.searchMarketSymbols.mockResolvedValue([
      { symbol: '600519', name: '贵州茅台', kind: 'stock', market: 'SH', currency: 'CNY' },
    ])
    mocks.listAssets.mockResolvedValue([])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-asset"]').trigger('click')
    await wrapper.find('[data-test="asset-symbol"]').setValue('600519')
    await new Promise((resolve) => setTimeout(resolve, 400))
    await flushPromises()

    // 精确匹配自动选中并回填名称，无需点选结果。
    const alias = wrapper.find('[data-test="asset-alias"]').element as HTMLInputElement
    expect(alias.value).toBe('贵州茅台')
    expect(wrapper.find('[data-test="asset-dialog"]').text()).toContain('已匹配：贵州茅台')

    await wrapper.find('[data-test="asset-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createAsset).toHaveBeenCalledWith({ symbol: '600519', alias: '贵州茅台', kind: 'stock' })
  })

  it('资产库：代码命中后仍可改类别（LOF 场外份额）', async () => {
    mocks.searchMarketSymbols.mockResolvedValue([
      { symbol: '160119', name: '500ETF联接LOF', kind: 'etf', market: 'SZ', currency: 'CNY' },
    ])
    mocks.listAssets.mockResolvedValue([])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-asset"]').trigger('click')
    await wrapper.find('[data-test="asset-symbol"]').setValue('160119')
    await new Promise((resolve) => setTimeout(resolve, 400))
    await flushPromises()

    await wrapper.find('[data-test="asset-kind"]').setValue('fund_otc')
    await wrapper.find('[data-test="asset-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createAsset).toHaveBeenCalledWith({ symbol: '160119', alias: '500ETF联接LOF', kind: 'fund_otc' })
  })

  it('资产库：已添加资产可切换类别', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-asset"]').trigger('click')
    await wrapper.find('[data-test="asset-kind-1"]').setValue('fund_otc')
    await flushPromises()

    expect(mocks.updateAsset).toHaveBeenCalledWith(1, { kind: 'fund_otc' })
  })

  it('资产库：修改代码后清除自动匹配', async () => {
    mocks.searchMarketSymbols
      .mockResolvedValueOnce([{ symbol: '600519', name: '贵州茅台', kind: 'stock', market: 'SH', currency: 'CNY' }])
      .mockResolvedValueOnce([])
    mocks.listAssets.mockResolvedValue([])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-asset"]').trigger('click')
    await wrapper.find('[data-test="asset-symbol"]').setValue('600519')
    await new Promise((resolve) => setTimeout(resolve, 400))
    await flushPromises()

    await wrapper.find('[data-test="asset-symbol"]').setValue('60052')
    await new Promise((resolve) => setTimeout(resolve, 400))
    await flushPromises()

    const alias = wrapper.find('[data-test="asset-alias"]').element as HTMLInputElement
    expect(alias.value).toBe('')
    expect(wrapper.find('[data-test="asset-kind"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="asset-search-hint"]').text()).toContain('未找到该代码')

    await wrapper.find('[data-test="asset-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.createAsset).toHaveBeenCalledWith({ symbol: '60052', alias: undefined, kind: 'stock' })
  })

  it('记一笔交易：可选择稳健类型', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-trade"]').trigger('click')
    await wrapper.find('[data-test="trade-risk-stable"]').trigger('click')
    await wrapper.find('[data-test="trade-shares"]').setValue('100')
    await wrapper.find('[data-test="trade-price"]').setValue('50')
    await wrapper.find('[data-test="trade-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createTrade).toHaveBeenCalledWith(expect.objectContaining({ risk_type: 'stable' }))
  })

  it('管理记录编辑交易类型与备注后重算', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-records"]').trigger('click')
    await wrapper.find('[data-test="edit-trade-41"]').trigger('click')
    const editDialog = wrapper.find('[data-test="trade-edit-dialog"]')
    expect(editDialog.exists()).toBe(true)
    expect(editDialog.classes()).toContain('z-[60]')
    await wrapper.find('[data-test="trade-edit-risk-stable"]').trigger('click')
    await wrapper.find('[data-test="trade-edit-note"]').setValue(' 调仓 ')
    await wrapper.find('[data-test="trade-edit-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.updateTrade).toHaveBeenCalledWith(41, { risk_type: 'stable', note: '调仓' })
    expect(wrapper.find('[data-test="trade-edit-dialog"]').exists()).toBe(false)
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('管理记录展示成员归属', async () => {
    mocks.listTrades.mockResolvedValue([{ ...tradeFixture, member_id: 3, member_name: '配偶' }])
    const wrapper = await mountView()
    const trigger = wrapper.find('[data-test="open-records"]')
    expect(trigger.text()).toContain('管理记录')
    await trigger.trigger('click')

    expect(wrapper.find('[data-test="returns-record-list"]').text()).toContain('管理记录')
    expect(wrapper.find('[data-test="returns-record-list"]').text()).toContain('配偶')
  })

  it('管理记录删除交易后重算', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-records"]').trigger('click')
    await wrapper.find('[data-test="delete-trade-41"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(mocks.deleteTrade).toHaveBeenCalledWith(41)
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('刷新行情后重新拉取收益', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="returns-refresh"]').trigger('click')
    await flushPromises()

    expect(mocks.refreshMarketQuotes).toHaveBeenCalled()
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('下载收益图时合并指标摘要并叠加会话水印', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="download-returns"]').trigger('click')
    await flushPromises()

    expect(mocks.composeReturnsImage).toHaveBeenCalledWith('data:image/png;base64,QQ==', {
      assetCents: 782_405_131,
      cumulativeReturnCents: 273_471_618,
      mwr: 0.5566,
      twr: 0.4123,
      annualized: 0.0498,
      hidden: false,
      scopeLabel: '全部资产累计收益',
    })
    expect(mocks.watermarkDataURL).toHaveBeenCalledWith('data:image/png;base64,COMPOSED')
    expect(mocks.downloadBlob).toHaveBeenCalledWith(expect.any(Blob), expect.stringContaining('收益记录-'))
  })

  it('隐藏金额后指标、持仓构成与持仓明细脱敏', async () => {
    const wrapper = await mountView()
    useLedgerPrivacy().toggle()
    await flushPromises()

    expect(wrapper.find('[data-test="returns-asset"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="returns-cumulative"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="holdings-total"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').text()).toContain('••••••')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').text()).not.toContain('100.00%')
    expect(wrapper.find('[data-test="holdings-legend-stock"]').text()).not.toContain('15,000.00')
    await expandHoldingsDetail(wrapper)
    expect(wrapper.find('[data-test="returns-cash"]').text()).toBe('••••••')
    expect(wrapper.find('[data-test="returns-positions"]').text()).toContain('••••••')
    expect(wrapper.find('[data-test="position-shares"]').text()).toContain('••••••')
    expect(wrapper.find('[data-test="position-shares"]').text()).not.toContain('60 股')
    expect(wrapper.find('[data-test="position-price"]').text()).toContain('••••••')
  })

  it('份额合并/拆分：校验比例方向并提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-share-adjust"]').trigger('click')
    expect(wrapper.find('[data-test="share-adjust-dialog"]').exists()).toBe(true)

    await wrapper.find('[data-test="share-adjust-submit"]').trigger('click')
    expect(wrapper.find('[data-test="share-adjust-error"]').text()).toContain('请选择资产')

    await wrapper.find('[data-test="share-adjust-symbol"]').setValue('600519')
    await wrapper.find('[data-test="share-adjust-from"]').setValue('0')
    await wrapper.find('[data-test="share-adjust-submit"]').trigger('click')
    expect(wrapper.find('[data-test="share-adjust-error"]').text()).toContain('折算比例')

    await wrapper.find('[data-test="share-adjust-from"]').setValue('1')
    await wrapper.find('[data-test="share-adjust-to"]').setValue('2')
    await wrapper.find('[data-test="share-adjust-submit"]').trigger('click')
    expect(wrapper.find('[data-test="share-adjust-error"]').text()).toContain('少于旧份额')

    await wrapper.find('[data-test="share-adjust-kind"]').setValue('split')
    await wrapper.find('[data-test="share-adjust-note"]').setValue('份额拆分')
    await wrapper.find('[data-test="share-adjust-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createShareAdjustment).toHaveBeenCalledWith({
      symbol: '600519',
      kind: 'split',
      adjust_date: todayISODate(),
      ratio_from: 1,
      ratio_to: 2,
      note: '份额拆分',
    })
    expect(wrapper.find('[data-test="share-adjust-dialog"]').exists()).toBe(false)
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('管理记录展示份额调整并可删除', async () => {
    mocks.listShareAdjustments.mockResolvedValue([
      {
        id: 7,
        symbol: '510300',
        kind: 'split',
        adjust_date: '2026-01-06',
        ratio_from: 1,
        ratio_to: 2,
        note: '份额拆分',
        created_at: '',
      },
    ])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-records"]').trigger('click')
    await wrapper.find('[data-test="records-tab-others"]').trigger('click')
    const records = wrapper.find('[data-test="returns-record-list"]')
    expect(records.text()).toContain('份额拆分')
    expect(records.text()).toContain('510300 · 1 份 → 2 份')
    expect(records.text()).toContain('份额拆分')

    await wrapper.find('[data-test="delete-share-adjust-7"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-test="confirm-action"]').trigger('click')
    await flushPromises()

    expect(mocks.deleteShareAdjustment).toHaveBeenCalledWith(7)
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('红利再投资：只填确认日期与分红份额即可提交', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-reinvest"]').trigger('click')
    expect(wrapper.find('[data-test="reinvest-dialog"]').exists()).toBe(true)

    await wrapper.find('[data-test="reinvest-submit"]').trigger('click')
    expect(wrapper.find('[data-test="reinvest-error"]').text()).toContain('份额')

    await wrapper.find('[data-test="reinvest-shares"]').setValue('80.5')
    await wrapper.find('[data-test="reinvest-submit"]').trigger('click')
    expect(wrapper.find('[data-test="reinvest-error"]').text()).toContain('整数')

    await wrapper.find('[data-test="reinvest-shares"]').setValue('80')
    await wrapper.find('[data-test="reinvest-date"]').setValue('2999-01-01')
    await wrapper.find('[data-test="reinvest-submit"]').trigger('click')
    expect(wrapper.find('[data-test="reinvest-error"]').text()).toContain('晚于今天')

    await wrapper.find('[data-test="reinvest-date"]').setValue(todayISODate())
    await wrapper.find('[data-test="reinvest-price"]').setValue('1.23456')
    await wrapper.find('[data-test="reinvest-submit"]').trigger('click')
    expect(wrapper.find('[data-test="reinvest-error"]').text()).toContain('净值格式')

    await wrapper.find('[data-test="reinvest-price"]').setValue('')
    await wrapper.find('[data-test="reinvest-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.createDividendReinvestment).toHaveBeenCalledWith({
      symbol: '600519',
      adjust_date: todayISODate(),
      shares_scaled: 800_000,
      price_scaled: 0,
      note: '红利再投资',
      member_id: null,
    })
    expect(wrapper.find('[data-test="reinvest-dialog"]').exists()).toBe(false)
    expect(mocks.getReturns).toHaveBeenCalledTimes(2)
  })

  it('红利再投资：展示预计金额并在无可用资产时提示', async () => {
    mocks.listAssets.mockResolvedValue([])
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-reinvest"]').trigger('click')
    expect(wrapper.find('[data-test="reinvest-dialog"]').text()).toContain('还没有可用')
  })

  it('红利再投资：手填净值时展示预计金额', async () => {
    const wrapper = await mountView()
    await wrapper.find('[data-test="open-entry-menu"]').trigger('click')
    await wrapper.find('[data-test="open-reinvest"]').trigger('click')
    await wrapper.find('[data-test="reinvest-shares"]').setValue('80')
    await wrapper.find('[data-test="reinvest-price"]').setValue('50')
    expect(wrapper.find('[data-test="reinvest-estimate"]').text()).toContain('4,000.00')
  })

  it('加载失败展示错误提示', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    mocks.getReturns.mockRejectedValue({ response: { data: { message: '账本服务暂不可用' } } })
    const wrapper = await mountView()
    expect(wrapper.find('[data-test="returns-error"]').text()).toContain('账本服务暂不可用')
    errorSpy.mockRestore()
  })
})
