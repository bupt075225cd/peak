import type { EChartsOption } from 'echarts'
import type { CashflowItem, CashflowSummary } from '../../api/ledger'
import { formatCents, formatPercent, formatWan, MONEY_MASK } from '../../utils/money'
import { formatWanAxis } from '../../utils/returns'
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

/** 按支出子类聚合项目的年度金额，金额大的在前。
 *  自定义支出（custom_expense）不按子类聚合：每个自定义项独立成组，名称取
 *  用户设置的项目名——kind_label 是服务端枚举通用名（“自定义支出”），
 *  不随项目改名更新，优先用它会把改名后的自定义项显示回通用名。 */
function groupExpenses(items: CashflowItem[]): ExpenseGroup[] {
  const map = new Map<string, ExpenseGroup>()
  for (const item of items) {
    if (item.direction !== 'expense' || item.annual_cents <= 0) continue
    const isCustom = item.kind === 'custom_expense'
    const key = isCustom ? `custom:${item.id}` : item.kind
    const label = isCustom ? item.name : item.kind_label || item.name
    const current = map.get(key)
    if (current) {
      current.value += item.annual_cents
      continue
    }
    map.set(key, {
      key,
      label,
      value: item.annual_cents,
    })
  }
  return [...map.values()].sort((a, b) => b.value - a.value)
}

/** 不足 1 万元按「元」展示（8000元），达到 1 万元用「万」（1.20万）。 */
function formatFlow(cents: number): string {
  return cents >= 1_000_000 ? formatWan(cents) : `${Math.round(cents / 100)}元`
}

/** 月度趋势点：横轴为月份（YYYY-MM），金额单位为分。 */
export interface CashflowTrendPoint {
  /** 月份 YYYY-MM */
  month: string
  /** 当月预估收入（分）；null 表示无数据。 */
  incomeCents: number | null
  /** 当月固定支出项预算总和（分）；null 表示无数据。 */
  fixedExpenseCents: number | null
  /** 当月房贷支出（分）；null 表示无数据。 */
  mortgageCents: number | null
  /** 当月被动收入（分）；null 表示无数据。 */
  passiveIncomeCents: number | null
}

const TREND_INCOME = '#4FAFC9'
const TREND_FIXED_EXPENSE = '#8A7FD1'
const TREND_MORTGAGE = '#E07A38'
const TREND_PASSIVE_INCOME = '#2F9E7E'

function monthToX(month: string): number | null {
  if (!/^\d{4}-\d{2}$/.test(month)) return null
  const year = Number(month.slice(0, 4))
  const monthNumber = Number(month.slice(5, 7))
  if (!Number.isFinite(year) || monthNumber < 1 || monthNumber > 12) return null
  return year + (monthNumber - 1) / 12
}

function xToMonthLabel(x: number): string {
  if (!Number.isFinite(x)) return ''
  const year = Math.floor(x + 1e-6)
  const month = Math.min(12, Math.max(1, Math.round((x - year) * 12) + 1))
  return `${year} 年 ${month} 月`
}

/**
 * 构建现金流趋势图：横轴刻度按年份展示，绘图数据点为各月收入、
 * 固定支出与可选房贷、被动收入（后两者默认不展示）。隐藏金额时保留曲线形状，
 * 但坐标轴与提示框金额显示占位符。
 *
 * excludeMortgageFromFixed 为 true 时，「固定支出」曲线扣除当月房贷
 * （下限 0，当月固定支出无数据仍为 null），便于观察不含房贷的固定支出走势。
 */
export function buildCashflowTrendOption(
  points: CashflowTrendPoint[],
  options: {
    hidden?: boolean
    showMortgage?: boolean
    showPassiveIncome?: boolean
    excludeMortgageFromFixed?: boolean
  } = {},
): EChartsOption {
  const hidden = options.hidden === true
  const showMortgage = options.showMortgage === true
  const showPassiveIncome = options.showPassiveIncome === true
  const excludeMortgage = options.excludeMortgageFromFixed === true
  const xs = points.map((point) => monthToX(point.month))
  const validXs = xs.filter((x): x is number => x !== null)
  const firstYear = validXs.length ? Math.floor(Math.min(...validXs) + 1e-6) : 0
  const lastYear = validXs.length ? Math.floor(Math.max(...validXs) + 1e-6) : 1
  const xData = (values: (number | null)[]) =>
    values.map((value, index) => [xs[index] ?? 0, value])
  const fixedData = excludeMortgage
    ? points.map((point) =>
        point.fixedExpenseCents === null
          ? null
          : Math.max(0, point.fixedExpenseCents - (point.mortgageCents ?? 0)),
      )
    : points.map((point) => point.fixedExpenseCents)
  const series = [
    {
      name: '收入',
      type: 'line' as const,
      smooth: true,
      connectNulls: true,
      showSymbol: false,
      data: xData(points.map((point) => point.incomeCents)),
      itemStyle: { color: TREND_INCOME },
      lineStyle: { width: 2, color: TREND_INCOME },
    },
    {
      name: '固定支出',
      type: 'line' as const,
      smooth: true,
      connectNulls: true,
      showSymbol: false,
      data: xData(fixedData),
      itemStyle: { color: TREND_FIXED_EXPENSE },
      lineStyle: { width: 2, color: TREND_FIXED_EXPENSE },
    },
  ]
  if (showMortgage) {
    series.push({
      name: '房贷',
      type: 'line' as const,
      smooth: true,
      connectNulls: true,
      showSymbol: false,
      data: xData(points.map((point) => point.mortgageCents)),
      itemStyle: { color: TREND_MORTGAGE },
      lineStyle: { width: 2, color: TREND_MORTGAGE },
    })
  }
  if (showPassiveIncome) {
    series.push({
      name: '被动收入',
      type: 'line' as const,
      smooth: true,
      connectNulls: true,
      showSymbol: false,
      data: xData(points.map((point) => point.passiveIncomeCents)),
      itemStyle: { color: TREND_PASSIVE_INCOME },
      lineStyle: { width: 2, color: TREND_PASSIVE_INCOME },
    })
  }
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
      formatter: (params: unknown) => {
        const list = (Array.isArray(params) ? params : [params]) as {
          axisValue?: string | number
          seriesName?: string
          value?: number | (number | null)[] | null
          color?: string
        }[]
        if (!list.length) return ''
        const firstValue = list[0]?.value
        const x = Array.isArray(firstValue)
          ? Number(firstValue[0])
          : Number(list[0]?.axisValue)
        const title = Number.isFinite(x) && x >= 1 ? xToMonthLabel(x) : String(list[0]?.axisValue ?? '')
        const rows = [`<div style="font-weight:600;margin-bottom:4px">${title}</div>`]
        for (const item of list) {
          const raw = Array.isArray(item.value) ? item.value[1] : item.value
          const text =
            typeof raw === 'number' && Number.isFinite(raw)
              ? hidden
                ? MONEY_MASK
                : `${formatCents(raw)} 元`
              : '—'
          rows.push(
            `<div><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${item.color ?? '#64748B'};margin-right:6px"></span>${item.seriesName ?? ''} ${text}</div>`,
          )
        }
        return rows.join('')
      },
    },
    xAxis: {
      type: 'value',
      min: validXs.length ? firstYear : undefined,
      max: validXs.length ? Math.max(...validXs) : undefined,
      interval: 1,
      axisLine: { lineStyle: { color: '#CBD5E1' } },
      axisTick: { show: false },
      axisPointer: {
        label: {
          formatter: (params) =>
            xToMonthLabel(Number((params as { value?: unknown }).value)),
        },
      },
      axisLabel: {
        color: '#64748B',
        formatter: (value: number) =>
          Math.abs(value - Math.round(value)) < 1e-6 &&
          Math.round(value) >= firstYear &&
          Math.round(value) <= lastYear
            ? String(Math.round(value))
            : '',
      },
    },
    yAxis: {
      type: 'value',
      axisLabel: {
        formatter: (value: number) => (hidden ? MONEY_MASK : formatWanAxis(value)),
        color: '#64748B',
      },
      splitLine: { lineStyle: { color: '#EDF0F3' } },
    },
    series,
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
