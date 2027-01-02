import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import HoldingsComposition from './HoldingsComposition.vue'
import type { PortfolioAsset, ReturnsPosition } from '../../api/ledger'

vi.mock('vue-echarts', () => ({
  default: {
    name: 'VChart',
    props: ['option', 'autoresize'],
    render() {
      return null
    },
  },
}))

const assetBase: PortfolioAsset = {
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

const positionBase: ReturnsPosition = {
  asset_id: 1,
  symbol: '600519',
  name: '贵州茅台',
  kind: 'stock',
  member_id: 1,
  member_name: '张三',
  shares_scaled: 100_000,
  cost_cents: 400_000,
  price_scaled: 5_000_000,
  price_date: '2026-11-22',
  value_cents: 500_000,
  pnl_cents: 100_000,
  stale_days: 0,
}

const assets: PortfolioAsset[] = [
  assetBase,
  { ...assetBase, id: 2, symbol: '110020', name: '易方达沪深300ETF联接A', alias: '宽基', kind: 'fund_otc', kind_label: '场外基金', market: 'OTC' },
  { ...assetBase, id: 3, symbol: '003949', name: '兴全稳泰债券A', alias: '稳泰', kind: 'fund_otc', kind_label: '场外基金', market: 'OTC' },
  { ...assetBase, id: 4, symbol: '001821', name: '兴全天添益货币B', alias: '天添益', kind: 'fund_otc', kind_label: '场外基金', market: 'OTC' },
  { ...assetBase, id: 5, symbol: '012345', name: '易方达蓝筹精选混合', alias: '蓝筹', kind: 'fund_otc', kind_label: '场外基金', market: 'OTC' },
]

const positions: ReturnsPosition[] = [
  positionBase,
  { ...positionBase, asset_id: 2, symbol: '110020', name: '宽基', kind: 'fund_otc', shares_scaled: 300_000, value_cents: 300_000 },
  { ...positionBase, asset_id: 3, symbol: '003949', name: '稳泰', kind: 'fund_otc', shares_scaled: 100_000, value_cents: 100_000 },
  { ...positionBase, asset_id: 4, symbol: '001821', name: '天添益', kind: 'fund_otc', shares_scaled: 50_000, value_cents: 50_000 },
  { ...positionBase, asset_id: 5, symbol: '012345', name: '蓝筹', kind: 'fund_otc', shares_scaled: 50_000, value_cents: 50_000 },
]

function mountComposition(overrides: {
  positions?: ReturnsPosition[]
  hidden?: boolean
  emptyText?: string
} = {}) {
  return mount(HoldingsComposition, {
    props: {
      positions: overrides.positions ?? positions,
      assets,
      cashCents: 123_400,
      hidden: overrides.hidden ?? false,
      emptyText: overrides.emptyText,
    },
  })
}

describe('HoldingsComposition.vue 持仓构成', () => {
  it('按五类展示饼图与占比，默认收起持仓明细', async () => {
    const wrapper = mountComposition()

    expect(wrapper.find('[data-test="holdings-chart"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="holdings-total"]').text()).toBe('10,000.00')
    expect(wrapper.find('[data-test="holdings-detail"]').exists()).toBe(false)

    const legend = wrapper.findAll('[data-test^="holdings-legend-"]')
    expect(legend.map((item) => item.attributes('data-test'))).toEqual([
      'holdings-legend-index_fund',
      'holdings-legend-bond_fund',
      'holdings-legend-money_fund',
      'holdings-legend-mixed_fund',
      'holdings-legend-stock',
    ])
    expect(legend[0].text()).toContain('指数型基金')
    expect(legend[0].text()).toContain('30.00%')
    expect(legend[1].text()).toContain('债券型基金')
    expect(legend[1].text()).toContain('10.00%')
    expect(legend[2].text()).toContain('货币型基金')
    expect(legend[2].text()).toContain('5.00%')
    expect(legend[3].text()).toContain('混合型基金')
    expect(legend[3].text()).toContain('5.00%')
    expect(legend[4].text()).toContain('股票')
    expect(legend[4].text()).toContain('50.00%')

    const toggle = wrapper.find('[data-test="toggle-holdings-detail"]')
    expect(toggle.text()).toContain('查看详细数据')
    expect(toggle.attributes('aria-expanded')).toBe('false')

    await toggle.trigger('click')
    const detail = wrapper.find('[data-test="holdings-detail"]')
    expect(detail.exists()).toBe(true)
    expect(wrapper.find('[data-test="toggle-holdings-detail"]').text()).toContain('收起详细数据')
    expect(wrapper.find('[data-test="toggle-holdings-detail"]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.findAll('[data-test="position-row"]')).toHaveLength(5)
    expect(detail.text()).toContain('持仓明细')

    await wrapper.find('[data-test="toggle-holdings-detail"]').trigger('click')
    expect(wrapper.find('[data-test="holdings-detail"]').exists()).toBe(false)
  })

  it('点击持仓明细行向页面抛出 select 事件', async () => {
    const wrapper = mountComposition()
    await wrapper.find('[data-test="toggle-holdings-detail"]').trigger('click')
    await wrapper.findAll('[data-test="position-row"]')[1].trigger('click')

    expect(wrapper.emitted('select')).toEqual([[positions[1]]])
  })

  it('隐藏金额时中心总值、图例与提示框脱敏，保留分类名称', () => {
    const wrapper = mountComposition({ hidden: true })

    expect(wrapper.find('[data-test="holdings-total"]').text()).toBe('••••••')
    const legend = wrapper.find('[data-test="holdings-legend-stock"]')
    expect(legend.text()).toContain('股票')
    expect(legend.text()).toContain('••••••')
    expect(legend.text()).not.toContain('50.00%')
    expect(legend.text()).not.toContain('5,000.00')

    const chart = wrapper.findComponent({ name: 'VChart' })
    const option = chart.props('option') as any
    expect(option.tooltip.formatter({ name: '股票', value: 500_000 })).toBe(
      '<div style="font-weight:600">股票</div>',
    )
  })

  it('没有正市值持仓时展示空状态并支持自定义提示', () => {
    const wrapper = mountComposition({
      positions: [{ ...positionBase, value_cents: 0 }],
      emptyText: '当前筛选范围内没有持仓。',
    })

    expect(wrapper.find('[data-test="holdings-chart"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="holdings-composition-empty"]').text()).toBe('当前筛选范围内没有持仓。')

    const empty = mountComposition({ positions: [] })
    expect(empty.find('[data-test="holdings-composition-empty"]').text()).toBe('当前筛选范围内没有持仓。')
  })

  it('展开无持仓明细时透传筛选空状态提示', async () => {
    const wrapper = mountComposition({
      positions: [],
      emptyText: '当前筛选范围内没有持仓。',
    })
    await wrapper.find('[data-test="toggle-holdings-detail"]').trigger('click')

    expect(wrapper.find('[data-test="positions-empty"]').text()).toBe('当前筛选范围内没有持仓。')
  })
})
