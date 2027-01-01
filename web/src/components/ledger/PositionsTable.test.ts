import { mount } from '@vue/test-utils'
import { describe, it, expect } from 'vitest'
import PositionsTable from './PositionsTable.vue'
import type { ReturnsPosition } from '../../api/ledger'

const base: ReturnsPosition = {
  asset_id: 1,
  symbol: '600519',
  name: '贵州茅台',
  kind: 'stock',
  member_id: null,
  member_name: '',
  shares_scaled: 600_000,
  cost_cents: 300_000,
  price_scaled: 1_500_000,
  price_date: '2026-11-22',
  value_cents: 900_000,
  pnl_cents: 600_000,
  stale_days: 0,
}

const positions: ReturnsPosition[] = [
  base,
  { ...base, member_id: 1, member_name: '张三', shares_scaled: 400_000, cost_cents: 200_000 },
]

function mountTable(props: { positions?: ReturnsPosition[]; hidden?: boolean; emptyText?: string } = {}) {
  return mount(PositionsTable, {
    props: {
      positions: props.positions ?? positions,
      cashCents: 123_400,
      hidden: props.hidden ?? false,
      emptyText: props.emptyText,
    },
  })
}

describe('PositionsTable.vue 持仓明细', () => {
  it('未归属成员显示为「我」，而不是「未归属」', () => {
    const wrapper = mountTable()
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['我', '张三'])
  })

  it('隐藏金额时仍展示成员归属', () => {
    const wrapper = mountTable({ hidden: true })
    expect(wrapper.find('[data-test="position-shares"]').text()).toContain('••••••')
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['我', '张三'])
  })

  it('空状态使用页面传入的筛选提示', () => {
    const wrapper = mountTable({ positions: [], emptyText: '当前筛选范围内没有持仓。' })
    expect(wrapper.find('[data-test="positions-empty"]').text()).toBe('当前筛选范围内没有持仓。')
  })

  it('点击持仓行触发 select，携带标的与归属成员', async () => {
    const wrapper = mountTable()
    const rows = wrapper.findAll('[data-test="position-row"]')
    expect(rows).toHaveLength(2)

    await rows[1].trigger('click')
    expect(wrapper.emitted('select')).toEqual([[positions[1]]])
  })

  it('持仓行支持键盘回车与空格查看交易明细', async () => {
    const wrapper = mountTable()
    const row = wrapper.findAll('[data-test="position-row"]')[0]

    await row.trigger('keydown.enter')
    await row.trigger('keydown.space')
    expect(wrapper.emitted('select')).toEqual([[base], [base]])
  })
})
