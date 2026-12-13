import { describe, it, expect } from 'vitest'
import type { EChartsOption } from 'echarts'
import { buildCashflowDonutOption, buildCashflowSankeyOption, buildCashflowTrendOption } from './cashflowChartOptions'
import type { CashflowItem, CashflowSummary } from '../../api/ledger'

function item(overrides: Partial<CashflowItem>): CashflowItem {
  return {
    id: 1,
    year: '2026',
    direction: 'income',
    kind: 'salary',
    kind_label: '工资酬劳',
    icon: '💳',
    name: '工资',
    amount_cents: 1_000_000,
    frequency: 'yearly',
    frequency_label: '每年',
    annual_cents: 1_000_000,
    expense_type: '',
    expense_type_label: '',
    is_passive: false,
    sort_order: 0,
    version: 1,
    updated_at: '',
    ...overrides,
  }
}

function summary(income: number, expense: number, items: CashflowItem[]): CashflowSummary {
  return {
    year: '2026',
    items,
    planned: {
      income_cents: income,
      expense_cents: expense,
      balance_cents: income - expense,
      balance_rate: null,
      passive_income_cents: 0,
      stable_expense_cents: 0,
      financial_freedom: null,
    },
    months: [],
    entries: [],
  }
}

interface SeriesData {
  data: {
    name: string
    display: string
    value: number
    depth: number
    itemStyle: { color: string; decal?: Record<string, unknown> }
    label: { position: string }
  }[]
  links: { source: string; target: string; value: number }[]
}

function series(option: ReturnType<typeof buildCashflowSankeyOption>): SeriesData {
  return (option.series as unknown as SeriesData[])[0]
}

describe('buildCashflowSankeyOption', () => {
  it('收入与支出两个总额分开标注，支出按两级展开，结余在最右侧收口', () => {
    const data = series(
      buildCashflowSankeyOption(
        summary(2_000_000, 1_200_000, [
          item({ id: 1, name: '工资', annual_cents: 2_000_000 }),
          item({ id: 2, direction: 'expense', kind: 'mortgage', kind_label: '房贷', name: '房贷', annual_cents: 1_200_000 }),
        ]),
        'amount',
      ),
    )
    const names = data.data.map((node) => node.name)
    expect(names).toContain('预估收入')
    expect(names).toContain('预估支出')
    expect(names).not.toContain('总收入')
    expect(names).not.toContain('年度流入')

    // 支出侧两级：预估支出 → 分类。
    expect(data.links.find((link) => link.source === '预估收入' && link.target === '预估支出')?.value).toBe(1_200_000)
    expect(data.links.find((link) => link.source === '预估支出' && link.target === '房贷')?.value).toBe(1_200_000)

    // 结余由预估收入直接引出，落在最右列（depth 3）并用斜纹填充。
    const balance = data.data.find((node) => node.name === '年度结余')
    expect(balance?.value).toBe(800_000)
    expect(balance?.depth).toBe(3)
    expect(balance?.itemStyle.decal).toBeTruthy()
    expect(data.links.find((link) => link.source === '预估收入' && link.target === '年度结余')?.value).toBe(800_000)

    // 顶部两个总额分别展示名称与金额，不再合并成一个总量。
    expect(data.data.find((node) => node.name === '预估收入')?.display).toBe('预估收入\n2.00万')
    expect(data.data.find((node) => node.name === '预估支出')?.display).toBe('预估支出\n1.20万')
    expect(data.data.find((node) => node.name === '预估收入')?.label.position).toBe('top')
    expect(data.data.find((node) => node.name === '预估支出')?.label.position).toBe('top')
    expect(data.data.find((node) => node.name === '年度结余')?.display).toBe('年度结余  8000元')
  })

  it('支出大于收入时以「储蓄补足」补平，避免负值流带', () => {
    const data = series(
      buildCashflowSankeyOption(
        summary(1_000_000, 2_500_000, [
          item({ id: 1, name: '工资', annual_cents: 1_000_000 }),
          item({ id: 2, direction: 'expense', kind: 'mortgage', kind_label: '房贷', name: '房贷', annual_cents: 2_500_000 }),
        ]),
        'amount',
      ),
    )
    const names = data.data.map((node) => node.name)
    expect(names).toContain('储蓄补足')
    expect(names).toContain('预估支出')
    expect(names.some((name) => name.includes('年度结余'))).toBe(false)
    expect(data.links.find((link) => link.source === '储蓄补足' && link.target === '预估支出')?.value).toBe(1_500_000)
    expect(data.links.find((link) => link.source === '预估收入' && link.target === '预估支出')?.value).toBe(1_000_000)
  })

  it('按子类聚合支出，且同名项目补序号避免节点合并', () => {
    const data = series(
      buildCashflowSankeyOption(
        summary(3_000_000, 1_500_000, [
          item({ id: 1, name: '同名收入', annual_cents: 1_500_000 }),
          item({ id: 2, name: '同名收入', annual_cents: 1_500_000 }),
          item({ id: 3, direction: 'expense', kind: 'mortgage', kind_label: '房贷', name: '商贷', annual_cents: 500_000 }),
          item({ id: 4, direction: 'expense', kind: 'mortgage', kind_label: '房贷', name: '公积金', annual_cents: 1_000_000 }),
        ]),
        'amount',
      ),
    )
    const names = data.data.map((node) => node.name)
    expect(names).toContain('同名收入')
    expect(names).toContain('同名收入 2')
    // 同子类两笔房贷合并成一个分类节点。
    const mortgageNode = data.data.find((node) => node.name === '房贷')
    expect(mortgageNode?.value).toBe(1_500_000)
    expect(data.links.find((link) => link.source === '预估支出' && link.target === '房贷')).toBeTruthy()
  })

  it('比例模式按流入总额展示百分比，隐藏模式只保留名称', () => {
    const items = [
      item({ id: 1, name: '工资', annual_cents: 3_000_000 }),
      item({ id: 2, direction: 'expense', kind: 'mortgage', kind_label: '房贷', name: '房贷', annual_cents: 1_000_000 }),
    ]
    const ratio = series(buildCashflowSankeyOption(summary(3_000_000, 1_000_000, items), 'ratio'))
    expect(ratio.data.find((node) => node.name === '工资')?.display).toContain('100.00%')
    expect(ratio.data.find((node) => node.name === '预估收入')?.display).toBe('预估收入\n100.00%')

    const hidden = series(buildCashflowSankeyOption(summary(3_000_000, 1_000_000, items), 'hidden'))
    expect(hidden.data.find((node) => node.name === '工资')?.display).toBe('工资')
    expect(hidden.data.find((node) => node.name === '预估收入')?.display).toBe('预估收入')
  })

  it('只有支出没有收入时，缺口由储蓄补足承接，支出仍分两级展开', () => {
    const data = series(
      buildCashflowSankeyOption(
        summary(0, 500_000, [
          item({ id: 2, direction: 'expense', kind: 'insurance', kind_label: '保费', name: '保费', annual_cents: 500_000 }),
        ]),
        'amount',
      ),
    )
    const names = data.data.map((node) => node.name)
    expect(names).toContain('预估支出')
    expect(names).toContain('储蓄补足')
    expect(data.links.find((link) => link.source === '预估收入')).toBeUndefined()
    expect(data.links.find((link) => link.source === '储蓄补足')?.value).toBe(500_000)
    expect(data.links.find((link) => link.source === '预估支出' && link.target === '保费')?.value).toBe(500_000)
  })

  it('无数据时只有收入总额节点', () => {
    const data = series(buildCashflowSankeyOption(summary(0, 0, []), 'amount'))
    expect(data.data).toHaveLength(1)
    expect(data.data[0].name).toBe('预估收入')
    expect(data.links).toHaveLength(0)
  })
})

interface DonutSlice {
  value: number
  itemStyle: { color: string }
}

function donutData(option: EChartsOption): DonutSlice[] {
  const series = option.series as { data: DonutSlice[] }[]
  return series[0].data
}

describe('buildCashflowDonutOption', () => {
  it('按预算与已支出拆分圆环，超出预算按满环处理', () => {
    expect(donutData(buildCashflowDonutOption(100_000, 25_000))).toEqual([
      { value: 25_000, itemStyle: { color: '#F08A55' } },
      { value: 75_000, itemStyle: { color: '#EDF0F3' } },
    ])

    const over = donutData(buildCashflowDonutOption(100_000, 150_000))
    expect(over[0].value).toBe(100_000)
    expect(over[1].value).toBe(0)
  })

  it('预算为 0 时只画灰色底环', () => {
    expect(donutData(buildCashflowDonutOption(0, 0))).toEqual([
      { value: 1, itemStyle: { color: '#EDF0F3' } },
    ])
  })
})

describe('buildCashflowTrendOption', () => {
  it('横轴按年度、纵轴为百分比，缺失值保留为空点', () => {
    const option = buildCashflowTrendOption([
      { year: '2024', balanceRate: 0.5, financialFreedom: 0.25 },
      { year: '2025', balanceRate: null, financialFreedom: null },
      { year: '2026', balanceRate: 2 / 3, financialFreedom: null },
    ])
    const xAxis = option.xAxis as { data: string[] }
    expect(xAxis.data).toEqual(['2024', '2025', '2026'])

    const series = option.series as { name: string; data: (number | null)[] }[]
    expect(series.map((item) => item.name)).toEqual(['结余率', '财务自由度'])
    expect(series[0].data).toEqual([50, null, 66.67])
    expect(series[1].data).toEqual([25, null, null])
  })
})
