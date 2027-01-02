import { mount } from '@vue/test-utils'
import { describe, it, expect } from 'vitest'
import PositionTradesDrawer from './PositionTradesDrawer.vue'
import type {
  LedgerCashAdjustment,
  LedgerShareAdjustment,
  LedgerTrade,
  ReturnsPosition,
} from '../../api/ledger'

const position: ReturnsPosition = {
  asset_id: 1,
  symbol: '600519',
  name: '贵州茅台',
  kind: 'stock',
  member_id: 2,
  member_name: '张三',
  shares_scaled: 100_0000,
  cost_cents: 500_000,
  price_scaled: 1_500_000,
  price_date: '2026-11-22',
  value_cents: 1_500_000,
  pnl_cents: 1_000_000,
  stale_days: 0,
}

const buyTrade: LedgerTrade = {
  id: 11,
  asset_id: 1,
  symbol: '600519',
  name: '贵州茅台',
  trade_date: '2026-01-05',
  direction: 'buy',
  status: 'confirmed',
  shares_scaled: 100_0000,
  price_scaled: 500_000,
  fee_cents: 500,
  amount_cents: 500_000,
  note: '首次建仓',
  risk_type: 'long',
  member_id: 2,
  member_name: '张三',
  created_at: '',
}

const sellTrade: LedgerTrade = {
  ...buyTrade,
  id: 12,
  trade_date: '2026-02-06',
  direction: 'sell',
  status: 'pending_nav',
  shares_scaled: 400_000,
  price_scaled: 0,
  fee_cents: 0,
  amount_cents: 200_000,
  note: '',
}

const dividendAdj: LedgerCashAdjustment = {
  id: 21,
  symbol: '600519',
  kind: 'dividend',
  adjust_date: '2026-01-10',
  amount_cents: 10_000,
  note: '年度分红',
  member_id: 2,
  member_name: '张三',
  created_at: '',
}

const couponAdj: LedgerCashAdjustment = {
  ...dividendAdj,
  id: 22,
  kind: 'coupon',
  adjust_date: '2026-01-11',
  amount_cents: 5_000,
  note: '债券票息',
}

const feeAdj: LedgerCashAdjustment = {
  ...dividendAdj,
  id: 23,
  kind: 'fee',
  adjust_date: '2026-01-12',
  amount_cents: 300,
  note: '账户管理费',
}

const taxAdj: LedgerCashAdjustment = {
  ...dividendAdj,
  id: 24,
  kind: 'tax',
  adjust_date: '2026-01-13',
  amount_cents: 200,
  note: '红利税',
}

const splitAdj: LedgerShareAdjustment = {
  id: 31,
  symbol: '600519',
  kind: 'split',
  adjust_date: '2026-01-15',
  ratio_from: 1,
  ratio_to: 2,
  note: '份额拆分',
  created_at: '',
}

const mergeAdj: LedgerShareAdjustment = {
  ...splitAdj,
  id: 32,
  kind: 'merge',
  ratio_from: 2,
  ratio_to: 1,
  note: '份额合并',
}

function mountDrawer(
  props: Partial<{
    open: boolean
    position: ReturnsPosition | null
    trades: LedgerTrade[]
    adjustments: LedgerCashAdjustment[]
    shareAdjustments: LedgerShareAdjustment[]
    hidden: boolean
  }> = {},
) {
  return mount(PositionTradesDrawer, {
    props: {
      open: props.open ?? true,
      position: props.position === undefined ? position : props.position,
      trades: props.trades ?? [buyTrade, sellTrade],
      adjustments: props.adjustments ?? [],
      shareAdjustments: props.shareAdjustments ?? [],
      hidden: props.hidden ?? false,
    },
  })
}

describe('PositionTradesDrawer.vue 标的交易明细', () => {
  it('按日期倒序展示交易，交易费用不进入时间线而汇总展示', () => {
    const wrapper = mountDrawer()
    expect(wrapper.find('[data-test="position-trades"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('贵州茅台')
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('600519')
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('张三')
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('共 2 笔')

    const feeTotal = wrapper.find('[data-test="position-fees-total"]')
    expect(feeTotal.exists()).toBe(true)
    expect(feeTotal.text()).toContain('费用合计')
    expect(feeTotal.text()).toContain('5.00 元')

    const rows = wrapper.findAll('[data-test="position-timeline-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('2026-02-06')
    expect(rows[0].text()).toContain('卖出')
    expect(rows[0].text()).toContain('待确认净值')
    expect(rows[0].text()).toContain('40 股')
    expect(rows[0].text()).toContain('2,000.00 元')

    expect(rows[1].text()).toContain('2026-01-05')
    expect(rows[1].text()).toContain('买入')
    expect(rows[1].text()).toContain('100 股')
    expect(rows[1].text()).toContain('@ 50 元')
    expect(rows[1].text()).toContain('5,000.00 元')
    expect(rows[1].text()).toContain('首次建仓')
    expect(rows[1].text()).not.toContain('费用')
  })

  it('合并分红、票息与份额拆分到时间线，费用和税只计入费用合计', () => {
    const wrapper = mountDrawer({
      adjustments: [dividendAdj, couponAdj, feeAdj, taxAdj],
      shareAdjustments: [splitAdj],
    })

    const feeTotal = wrapper.find('[data-test="position-fees-total"]')
    expect(feeTotal.text()).toContain('10.00 元')

    const rows = wrapper.findAll('[data-test="position-timeline-row"]')
    expect(rows).toHaveLength(5)
    expect(rows[0].text()).toContain('2026-02-06')
    expect(rows[1].text()).toContain('2026-01-15')
    expect(rows[1].text()).toContain('份额拆分')
    expect(rows[1].text()).toContain('1 份 → 2 份')
    expect(rows[2].text()).toContain('2026-01-11')
    expect(rows[2].text()).toContain('债券票息')
    expect(rows[2].text()).toContain('50.00 元')
    expect(rows[3].text()).toContain('2026-01-10')
    expect(rows[3].text()).toContain('现金分红')
    expect(rows[3].text()).toContain('100.00 元')
    expect(rows[3].text()).toContain('年度分红')
    expect(rows[4].text()).toContain('2026-01-05')

    const text = wrapper.text()
    expect(text).not.toContain('账户管理费')
    expect(text).not.toContain('红利税')
  })

  it('同一天的多笔交易按 id 倒序，交易优先于同日调整', () => {
    const wrapper = mountDrawer({
      trades: [
        { ...buyTrade, id: 1, trade_date: '2026-03-01', note: '早录' },
        { ...buyTrade, id: 2, trade_date: '2026-03-01', note: '晚录' },
      ],
      adjustments: [{ ...dividendAdj, id: 5, adjust_date: '2026-03-01', note: '同日分红' }],
    })
    const rows = wrapper.findAll('[data-test="position-timeline-row"]')
    expect(rows[0].text()).toContain('晚录')
    expect(rows[1].text()).toContain('早录')
    expect(rows[2].text()).toContain('同日分红')
  })

  it('份额合并显示合并标签与比例', () => {
    const wrapper = mountDrawer({ trades: [], shareAdjustments: [mergeAdj] })
    const rows = wrapper.findAll('[data-test="position-timeline-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('份额合并')
    expect(rows[0].text()).toContain('2 份 → 1 份')
    expect(rows[0].text()).toContain('份额合并')
    expect(wrapper.find('[data-test="position-fees-total"]').exists()).toBe(false)
  })

  it('无交易与调整时展示空状态', () => {
    const wrapper = mountDrawer({ trades: [], adjustments: [], shareAdjustments: [] })
    expect(wrapper.find('[data-test="position-trades-empty"]').text()).toBe('该标的暂无交易记录')
    expect(wrapper.find('[data-test="position-fees-total"]').exists()).toBe(false)
  })

  it('隐藏金额时数量、价格、金额与费用合计均打码', () => {
    const wrapper = mountDrawer({
      adjustments: [dividendAdj, feeAdj],
      shareAdjustments: [splitAdj],
      hidden: true,
    })
    const text = wrapper.text()
    expect(text).toContain('••••••')
    expect(text).not.toContain('5,000.00')
    expect(text).not.toContain('100.00')
    expect(text).not.toContain('5.00')
    expect(text).not.toContain('100 股')
    expect(text).toContain('2026-01-05')
    expect(wrapper.find('[data-test="position-fees-total"]').text()).toContain('••••••')
  })

  it('未归属成员显示为「我」，非持仓类别使用「份」', () => {
    const wrapper = mountDrawer({
      position: { ...position, kind: 'fund_otc', member_id: null, member_name: '' },
      trades: [buyTrade],
    })
    expect(wrapper.find('[data-test="position-trades-scope"]').text()).toContain('我')
    expect(wrapper.find('[data-test="position-timeline-row"]').text()).toContain('份')
  })

  it('关闭按钮与遮罩均触发 close', async () => {
    const wrapper = mountDrawer()
    await wrapper.find('[data-test="position-trades-close"]').trigger('click')
    await wrapper.find('[data-test="position-trades"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(2)
  })

  it('未打开时不渲染抽屉', () => {
    const wrapper = mountDrawer({ open: false })
    expect(wrapper.find('[data-test="position-trades"]').exists()).toBe(false)
  })
})
