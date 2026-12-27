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
    expect(data.data.find((node) => node.name === '预估收入')?.display).toBe('预估收入\n20,000元')
    expect(data.data.find((node) => node.name === '预估支出')?.display).toBe('预估支出\n12,000元')
    expect(data.data.find((node) => node.name === '预估收入')?.label.position).toBe('top')
    expect(data.data.find((node) => node.name === '预估支出')?.label.position).toBe('top')
    expect(data.data.find((node) => node.name === '年度结余')?.display).toBe('年度结余  8,000元')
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

  it('自定义支出按项目名独立成组，改名后显示新名称且互不合并', () => {
    const data = series(
      buildCashflowSankeyOption(
        summary(3_000_000, 2_000_000, [
          item({ id: 1, name: '工资', annual_cents: 3_000_000 }),
          // 改名后的自定义支出：应显示项目名而不是枚举名「自定义支出」。
          item({
            id: 2,
            direction: 'expense',
            kind: 'custom_expense',
            kind_label: '自定义支出',
            name: '提前还贷',
            annual_cents: 1_200_000,
          }),
          item({
            id: 3,
            direction: 'expense',
            kind: 'custom_expense',
            kind_label: '自定义支出',
            name: '旅行',
            annual_cents: 800_000,
          }),
        ]),
        'amount',
      ),
    )
    const names = data.data.map((node) => node.name)
    expect(names).toContain('提前还贷')
    expect(names).toContain('旅行')
    expect(names).not.toContain('自定义支出')
    expect(data.links.find((link) => link.source === '预估支出' && link.target === '提前还贷')?.value).toBe(1_200_000)
    expect(data.links.find((link) => link.source === '预估支出' && link.target === '旅行')?.value).toBe(800_000)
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
  it('横轴刻度按年份、数据点按月份，默认只展示收入与固定支出折线', () => {
    const option = buildCashflowTrendOption([
      { month: '2026-01', incomeCents: 500_000, fixedExpenseCents: 300_000, mortgageCents: 200_000, passiveIncomeCents: 100_000 },
      { month: '2026-02', incomeCents: null, fixedExpenseCents: 0, mortgageCents: null, passiveIncomeCents: null },
      { month: '2026-03', incomeCents: 600_000, fixedExpenseCents: null, mortgageCents: 150_000, passiveIncomeCents: 120_000 },
    ])
    const xAxis = option.xAxis as {
      type: string
      min: number
      max: number
      interval: number
      axisLabel: { formatter: (value: number) => string }
    }
    expect(xAxis.type).toBe('value')
    expect(xAxis.min).toBe(2026)
    expect(xAxis.max).toBeCloseTo(2026 + 2 / 12)
    expect(xAxis.interval).toBe(1)
    expect(xAxis.axisLabel.formatter(2026)).toBe('2026')
    expect(xAxis.axisLabel.formatter(2027)).toBe('')

    const series = option.series as {
      name: string
      type: string
      smooth?: boolean
      showSymbol?: boolean
      data: [number, number | null][]
    }[]
    expect(series.map((item) => item.name)).toEqual(['收入', '固定支出'])
    expect(series.every((item) => item.type === 'line')).toBe(true)
    expect(series.every((item) => item.smooth === true)).toBe(true)
    expect(series.every((item) => item.showSymbol === false)).toBe(true)
    expect(series[0].data.map((point) => point[1])).toEqual([500_000, null, 600_000])
    expect(series[0].data.map((point) => point[0])).toEqual([2026, 2026 + 1 / 12, 2026 + 2 / 12])
    expect(series[1].data.map((point) => point[1])).toEqual([300_000, 0, null])
  })

  it('房贷为可选指标，启用后才展示房贷折线', () => {
    const points = [
      { month: '2026-01', incomeCents: 500_000, fixedExpenseCents: 300_000, mortgageCents: 200_000, passiveIncomeCents: 100_000 },
      { month: '2026-02', incomeCents: 500_000, fixedExpenseCents: 300_000, mortgageCents: null, passiveIncomeCents: null },
    ]
    expect((buildCashflowTrendOption(points).series as { name: string }[]).map((item) => item.name)).toEqual([
      '收入',
      '固定支出',
    ])
    const option = buildCashflowTrendOption(points, { showMortgage: true })
    const series = option.series as { name: string; data: [number, number | null][] }[]
    expect(series.map((item) => item.name)).toEqual(['收入', '固定支出', '房贷'])
    expect(series[2].data.map((point) => point[1])).toEqual([200_000, null])
  })

  it('被动收入为可选指标，启用后才展示被动收入折线', () => {
    const points = [
      { month: '2026-01', incomeCents: 500_000, fixedExpenseCents: 300_000, mortgageCents: 200_000, passiveIncomeCents: 100_000 },
      { month: '2026-02', incomeCents: 500_000, fixedExpenseCents: 300_000, mortgageCents: null, passiveIncomeCents: null },
    ]
    expect((buildCashflowTrendOption(points).series as { name: string }[]).map((item) => item.name)).toEqual([
      '收入',
      '固定支出',
    ])
    const option = buildCashflowTrendOption(points, { showPassiveIncome: true })
    const series = option.series as { name: string; data: [number, number | null][] }[]
    expect(series.map((item) => item.name)).toEqual(['收入', '固定支出', '被动收入'])
    expect(series[2].data.map((point) => point[1])).toEqual([100_000, null])

    const both = buildCashflowTrendOption(points, { showMortgage: true, showPassiveIncome: true })
    expect((both.series as { name: string }[]).map((item) => item.name)).toEqual([
      '收入',
      '固定支出',
      '房贷',
      '被动收入',
    ])
  })

  it('固定支出排除房贷：固定支出曲线扣除当月房贷且下限为 0，无数据仍为 null', () => {
    const points = [
      { month: '2026-01', incomeCents: 500_000, fixedExpenseCents: 300_000, mortgageCents: 200_000, passiveIncomeCents: null },
      { month: '2026-02', incomeCents: 500_000, fixedExpenseCents: 150_000, mortgageCents: 200_000, passiveIncomeCents: null },
      { month: '2026-03', incomeCents: 500_000, fixedExpenseCents: null, mortgageCents: 100_000, passiveIncomeCents: null },
    ]
    const option = buildCashflowTrendOption(points, { excludeMortgageFromFixed: true })
    const series = option.series as { name: string; data: [number, number | null][] }[]
    expect(series.map((item) => item.name)).toEqual(['收入', '固定支出'])
    // 300_000-200_000=100_000；150_000-200_000 下限截为 0；无固定支出仍为 null。
    expect(series[1].data.map((point) => point[1])).toEqual([100_000, 0, null])

    // 不开启时保持原值，开关不影响房贷曲线本身。
    const baseline = buildCashflowTrendOption(points, { showMortgage: true })
    const baseSeries = baseline.series as { name: string; data: [number, number | null][] }[]
    expect(baseSeries[1].data.map((point) => point[1])).toEqual([300_000, 150_000, null])
    expect(baseSeries[2].data.map((point) => point[1])).toEqual([200_000, 200_000, 100_000])

    const combined = buildCashflowTrendOption(points, {
      showMortgage: true,
      excludeMortgageFromFixed: true,
    })
    const combinedSeries = combined.series as { name: string; data: [number, number | null][] }[]
    expect(combinedSeries.map((item) => item.name)).toEqual(['收入', '固定支出', '房贷'])
    expect(combinedSeries[1].data.map((point) => point[1])).toEqual([100_000, 0, null])
    expect(combinedSeries[2].data.map((point) => point[1])).toEqual([200_000, 200_000, 100_000])
  })

  it('隐藏金额时提示框与纵轴显示占位符', () => {
    const option = buildCashflowTrendOption(
      [{ month: '2026-01', incomeCents: 600_000, fixedExpenseCents: 300_000, mortgageCents: 100_000, passiveIncomeCents: 50_000 }],
      { hidden: true, showMortgage: true, showPassiveIncome: true },
    )
    const tooltip = option.tooltip as { formatter: (params: unknown) => string }
    const html = tooltip.formatter([
      { value: [2026, 600_000], seriesName: '收入', color: '#4FAFC9' },
      { value: [2026, 300_000], seriesName: '固定支出', color: '#8A7FD1' },
      { value: [2026, 100_000], seriesName: '房贷', color: '#E07A38' },
      { value: [2026, 50_000], seriesName: '被动收入', color: '#2F9E7E' },
    ])
    expect(html).toContain('2026 年 1 月')
    expect(html).toContain('房贷')
    expect(html).toContain('被动收入')
    expect(html).toContain('••••••')
    expect(html).not.toContain('6,000.00')

    const yAxis = option.yAxis as { axisLabel?: { formatter?: (value: number) => string } }
    expect(yAxis.axisLabel?.formatter?.(600_000)).toBe('••••••')
  })
})
