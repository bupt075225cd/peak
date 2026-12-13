import type { EChartsOption } from 'echarts'
import type { CashflowItem, CashflowSummary } from '../../api/ledger'
import { formatCents, formatPercent, formatWan } from '../../utils/money'
import type { CompositionMode } from './ledgerChartOptions'

// 年度现金流桑基图，版式对齐产品参考图：
//
//   收入项 ─┐
//           ├→ 预估收入 ─┬→ 预估支出 ─→ 支出分类（两级：总额 → 分类）
//   储蓄补足 ┘            └────────────→ 年度结余（最右侧斜纹条）
//
// 「预估收入」「预估支出」各自标注在节点上方，不再合并成一个总量；
// 结余从预估收入直接引到最右侧，用斜纹条收口，与参考图一致。
// 支出大于收入时不画负值流带（桑基不支持负值），左侧多出「储蓄补足」来源补平缺口。

const INCOME_BAR = '#4FAFC9'
const INCOME_FLOW = '#CBE8F2'
const INCOME_LABEL = '#2E8FA8'
const EXPENSE_BAR = '#DE7A38'
const EXPENSE_FLOW = '#F6D2BC'
const EXPENSE_LABEL = '#B26530'
const EXPENSE_LEAF_BAR = '#EE7E56'
const EXPENSE_LEAF_LABEL = '#CF7038'
const BALANCE_BAR = '#D6EAE2'
const BALANCE_FLOW = '#C6E3D8'
const BALANCE_LABEL = '#2F7F6C'
const DEFICIT_COLOR = '#C9736E'

const LINK_OPACITY = 0.88

// 结余条用 45° 细斜纹填充，模拟参考图里的剖面条带。
const BALANCE_DECAL = {
  symbol: 'rect',
  symbolSize: 1,
  dashArrayX: [1, 0],
  dashArrayY: [2, 4],
  rotation: Math.PI / 4,
  color: '#3E9E7E',
}

// 列位固定：收入项 → 预估收入 → 预估支出 → 分类 / 结余。
const DEPTH_SOURCE = 0
const DEPTH_INCOME = 1
const DEPTH_EXPENSE = 2
const DEPTH_LEAF = 3

interface Decal {
  symbol: string
  symbolSize: number
  dashArrayX: number[]
  dashArrayY: number[]
  rotation: number
  color: string
}

interface FlowLabel {
  position: 'left' | 'right' | 'top'
  distance: number
  color: string
  fontSize: number
  fontWeight: number
  lineHeight?: number
}

interface FlowNode {
  name: string
  display: string
  value: number
  depth: number
  itemStyle: { color: string; decal?: Decal }
  label: FlowLabel
}

interface FlowLink {
  source: string
  target: string
  value: number
  lineStyle: { color: string; opacity: number }
}

interface ExpenseGroup {
  key: string
  label: string
  value: number
}

/** 按支出子类聚合项目的年度金额，金额大的在前。 */
function groupExpenses(items: CashflowItem[]): ExpenseGroup[] {
  const map = new Map<string, ExpenseGroup>()
  for (const item of items) {
    if (item.direction !== 'expense' || item.annual_cents <= 0) continue
    const current = map.get(item.kind)
    if (current) {
      current.value += item.annual_cents
      continue
    }
    map.set(item.kind, {
      key: item.kind,
      label: item.kind_label || item.name,
      value: item.annual_cents,
    })
  }
  return [...map.values()].sort((a, b) => b.value - a.value)
}

/** 不足 1 万元按「元」展示（8000元），达到 1 万元用「万」（1.20万）。 */
function formatFlow(cents: number): string {
  return cents >= 1_000_000 ? formatWan(cents) : `${Math.round(cents / 100)}元`
}

/** 历年趋势点：比率为 0~1，null 表示该年度缺少分母（收入或稳定支出为 0）。 */
export interface CashflowTrendPoint {
  year: string
  balanceRate: number | null
  financialFreedom: number | null
}

const TREND_BALANCE = '#4FAFC9'
const TREND_FREEDOM = '#EE7E56'

function percentValue(ratio: number | null): number | null {
  if (typeof ratio !== 'number' || !Number.isFinite(ratio)) return null
  return Math.round(ratio * 10_000) / 100
}

/** 构建历年结余率 / 财务自由度折线图：横轴年度，纵轴百分比。 */
export function buildCashflowTrendOption(points: CashflowTrendPoint[]): EChartsOption {
  const line = (name: string, color: string, values: (number | null)[]) => ({
    name,
    type: 'line' as const,
    smooth: true,
    connectNulls: true,
    symbolSize: 6,
    data: values,
    itemStyle: { color },
    lineStyle: { width: 2, color },
  })
  return {
    animation: false,
    grid: { left: 8, right: 16, top: 36, bottom: 8, containLabel: true },
    legend: {
      top: 0,
      icon: 'roundRect',
      itemWidth: 12,
      itemHeight: 6,
      textStyle: { color: '#64748B', fontSize: 12 },
    },
    tooltip: {
      trigger: 'axis',
      valueFormatter: (value) => (typeof value === 'number' ? `${value}%` : '—'),
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: points.map((point) => point.year),
      axisLine: { lineStyle: { color: '#CBD5E1' } },
      axisLabel: { color: '#64748B' },
    },
    yAxis: {
      type: 'value',
      axisLabel: { formatter: '{value}%', color: '#64748B' },
      splitLine: { lineStyle: { color: '#EDF0F3' } },
    },
    series: [
      line('结余率', TREND_BALANCE, points.map((point) => percentValue(point.balanceRate))),
      line('财务自由度', TREND_FREEDOM, points.map((point) => percentValue(point.financialFreedom))),
    ],
  }
}

const DONUT_SPENT = '#F08A55'
const DONUT_TRACK = '#EDF0F3'

/**
 * 构建预算执行圆环：已支出占预算的比例，超出部分按满环处理。
 *
 * 预算为 0 时只画灰色底环，避免除零与「已完成」的误导。
 */
export function buildCashflowDonutOption(budgetCents: number, spentCents: number): EChartsOption {
  const budget = Math.max(budgetCents, 0)
  const spent = Math.max(spentCents, 0)
  if (budget <= 0) {
    return {
      animation: false,
      series: [
        {
          type: 'pie',
          radius: ['70%', '86%'],
          silent: true,
          label: { show: false },
          data: [{ value: 1, itemStyle: { color: DONUT_TRACK } }],
        },
      ],
    }
  }
  const used = Math.min(spent, budget)
  return {
    animation: false,
    series: [
      {
        type: 'pie',
        radius: ['70%', '86%'],
        startAngle: 90,
        silent: true,
        label: { show: false },
        data: [
          { value: used, itemStyle: { color: DONUT_SPENT } },
          { value: Math.max(budget - used, 0), itemStyle: { color: DONUT_TRACK } },
        ],
      },
    ],
  }
}

/** 构建年度现金流桑基图配置。 */export function buildCashflowSankeyOption(summary: CashflowSummary, mode: CompositionMode): EChartsOption {
  const items = summary.items
  const incomeItems = items.filter((item) => item.direction === 'income' && item.annual_cents > 0)
  const expenseGroups = groupExpenses(items)

  const incomeTotal = summary.planned.income_cents
  const expenseTotal = summary.planned.expense_cents
  const deficit = Math.max(expenseTotal - incomeTotal, 0)
  const balance = Math.max(incomeTotal - expenseTotal, 0)
  // 比例以年度流入总额为分母（支出超收入时用支出总额），避免出现 >100%。
  const ratioBase = Math.max(incomeTotal, expenseTotal, 1)

  const nodes: FlowNode[] = []
  const links: FlowLink[] = []
  const used = new Set<string>()

  // ECharts 以节点名做键，重名会合并：先占用总额节点名，再给重名项目补序号。
  const uniqueName = (base: string): string => {
    let name = base
    let index = 2
    while (used.has(name)) {
      name = `${base} ${index}`
      index += 1
    }
    used.add(name)
    return name
  }

  const INCOME_TOTAL = uniqueName('预估收入')
  const EXPENSE_TOTAL = expenseTotal > 0 ? uniqueName('预估支出') : ''
  const BALANCE = balance > 0 ? uniqueName('年度结余') : ''
  const DEFICIT = deficit > 0 ? uniqueName('储蓄补足') : ''

  const valueText = (value: number): string => {
    if (mode === 'hidden') return ''
    return mode === 'ratio' ? formatPercent(value / ratioBase) : formatFlow(value)
  }

  /** 单行标签：名称 + 金额/比例。 */
  const singleLine = (name: string, value: number): string => {
    const text = valueText(value)
    return text ? `${name}  ${text}` : name
  }

  /** 总额节点标签：名称一行、金额一行，贴合参考图顶部标注。 */
  const stacked = (name: string, value: number): string => {
    const text = valueText(value)
    return text ? `${name}\n${text}` : name
  }

  const addNode = (
    name: string,
    display: string,
    value: number,
    depth: number,
    color: string,
    label: FlowLabel,
    decal?: Decal,
  ) => {
    nodes.push({
      name,
      display,
      value,
      depth,
      itemStyle: decal ? { color, decal } : { color },
      label,
    })
  }

  const sourceLabel: FlowLabel = { position: 'left', distance: 8, color: INCOME_LABEL, fontSize: 12.5, fontWeight: 500 }
  const leafLabel: FlowLabel = { position: 'right', distance: 10, color: EXPENSE_LEAF_LABEL, fontSize: 12.5, fontWeight: 500 }
  const totalLabel = (color: string): FlowLabel => ({
    position: 'top',
    distance: 10,
    color,
    fontSize: 13,
    fontWeight: 600,
    lineHeight: 18,
  })

  // 第一级：左侧收入项。
  for (const item of incomeItems) {
    const name = uniqueName(item.name)
    addNode(name, singleLine(name, item.annual_cents), item.annual_cents, DEPTH_SOURCE, INCOME_BAR, sourceLabel)
    links.push({
      source: name,
      target: INCOME_TOTAL,
      value: item.annual_cents,
      lineStyle: { color: INCOME_FLOW, opacity: LINK_OPACITY },
    })
  }
  if (DEFICIT) {
    addNode(
      DEFICIT,
      singleLine(DEFICIT, deficit),
      deficit,
      DEPTH_SOURCE,
      DEFICIT_COLOR,
      { ...sourceLabel, color: '#B4675F' },
    )
  }

  // 第二级：预估收入（顶部单独标注，不再与支出合并成一个总量）。
  addNode(
    INCOME_TOTAL,
    stacked(INCOME_TOTAL, incomeTotal),
    incomeTotal,
    DEPTH_INCOME,
    INCOME_BAR,
    totalLabel(INCOME_LABEL),
  )

  // 第三级：预估支出（支出侧的第一级）。
  if (EXPENSE_TOTAL) {
    addNode(
      EXPENSE_TOTAL,
      stacked(EXPENSE_TOTAL, expenseTotal),
      expenseTotal,
      DEPTH_EXPENSE,
      EXPENSE_BAR,
      totalLabel(EXPENSE_LABEL),
    )
    // 收入不足以覆盖支出时只画能覆盖的部分，缺口由「储蓄补足」承接。
    if (incomeTotal > 0) {
      links.push({
        source: INCOME_TOTAL,
        target: EXPENSE_TOTAL,
        value: Math.min(incomeTotal, expenseTotal),
        lineStyle: { color: EXPENSE_FLOW, opacity: LINK_OPACITY },
      })
    }
    if (DEFICIT) {
      links.push({
        source: DEFICIT,
        target: EXPENSE_TOTAL,
        value: deficit,
        lineStyle: { color: DEFICIT_COLOR, opacity: 0.5 },
      })
    }
  }

  // 第四级：支出分类（支出侧的第二级），挂在预估支出之后。
  if (EXPENSE_TOTAL) {
    for (const group of expenseGroups) {
      const name = uniqueName(group.label)
      addNode(name, singleLine(name, group.value), group.value, DEPTH_LEAF, EXPENSE_LEAF_BAR, leafLabel)
      links.push({
        source: EXPENSE_TOTAL,
        target: name,
        value: group.value,
        lineStyle: { color: EXPENSE_FLOW, opacity: LINK_OPACITY },
      })
    }
  }

  // 结余直接由预估收入引出，落到最右侧的斜纹条上（参考图样式）。
  if (BALANCE) {
    addNode(
      BALANCE,
      singleLine(BALANCE, balance),
      balance,
      DEPTH_LEAF,
      BALANCE_BAR,
      { ...leafLabel, color: BALANCE_LABEL, fontWeight: 600 },
      BALANCE_DECAL,
    )
    links.push({
      source: INCOME_TOTAL,
      target: BALANCE,
      value: balance,
      lineStyle: { color: BALANCE_FLOW, opacity: LINK_OPACITY },
    })
  }

  return {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'item',
      formatter: (params: unknown) => {
        const data = params as { dataType?: string; name?: string; value?: number }
        if (mode === 'hidden') return data.name ?? ''
        if (data.dataType === 'edge') return `${formatCents(data.value ?? 0)} 元`
        return `${data.name ?? ''}  ${formatCents(data.value ?? 0)} 元`
      },
    },
    series: [
      {
        type: 'sankey',
        left: 150,
        right: 170,
        top: 48,
        bottom: 28,
        nodeWidth: 14,
        nodeGap: 16,
        nodeAlign: 'justify',
        layoutIterations: 0,
        draggable: false,
        emphasis: { focus: 'adjacency' },
        label: {
          color: '#334155',
          fontSize: 12.5,
          formatter: (params: unknown) => {
            const data = (params as { data?: { display?: string; name?: string } }).data ?? {}
            return data.display ?? data.name ?? ''
          },
        },
        lineStyle: { color: 'target', opacity: LINK_OPACITY, curveness: 0.32 },
        data: nodes,
        links,
      },
    ],
  }
}
