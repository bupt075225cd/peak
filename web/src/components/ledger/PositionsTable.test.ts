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

function mountTable(hidden = false) {
  return mount(PositionsTable, {
    props: { positions, cashCents: 123_400, hidden },
  })
}

describe('PositionsTable.vue 持仓明细', () => {
  it('未归属成员显示为「我」，而不是「未归属」', () => {
    const wrapper = mountTable()
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['我', '张三'])
  })

  it('可按归属成员筛选持仓', async () => {
    const wrapper = mountTable()
    const filter = wrapper.find('[data-test="positions-member-filter"]')

    expect(filter.findAll('option').map((item) => item.text())).toEqual(['全部成员', '我', '张三'])

    await filter.setValue('1')
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['张三'])
  })

  it('隐藏金额时仍展示成员归属', () => {
    const wrapper = mountTable(true)
    expect(wrapper.find('[data-test="position-shares"]').text()).toContain('••••••')
    expect(wrapper.findAll('[data-test="position-member"]').map((item) => item.text())).toEqual(['我', '张三'])
  })
})
