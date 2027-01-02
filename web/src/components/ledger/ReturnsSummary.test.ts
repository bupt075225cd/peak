import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ReturnsSummary from './ReturnsSummary.vue'

describe('ReturnsSummary.vue', () => {
  it('外币折算时展示汇率日期且不提示按面值计入', () => {
    const wrapper = mount(ReturnsSummary, {
      props: {
        assetCents: 1_000_000,
        cumulativeReturnCents: 100_000,
        mwr: 0.1,
        twr: 0.12,
        annualized: 0.2,
        hidden: false,
        fxRateDate: '2026-12-31',
      },
    })
    expect(wrapper.find('[data-test="returns-fx-date"]').text()).toContain('2026-12-31')
    expect(wrapper.text()).not.toContain('按面值')
    expect(wrapper.text()).not.toContain('未做汇率换算')
  })

  it('无外币时不展示汇率说明', () => {
    const wrapper = mount(ReturnsSummary, {
      props: {
        assetCents: 1_000_000,
        cumulativeReturnCents: 100_000,
        mwr: null,
        twr: null,
        annualized: null,
        hidden: false,
      },
    })
    expect(wrapper.find('[data-test="returns-fx-date"]').exists()).toBe(false)
  })
})
