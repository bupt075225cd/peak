// 持仓构成分类与聚合（纯函数，便于单测）。
//
// 后端资产类别只区分 stock / etf / fund_otc / bond / cash，
// 收益页按产品口径归为五类：指数型基金、债券型基金、货币型基金、混合型基金、股票。
// 基金细分类型依据基金全称/别名关键词推断，未知场外基金归入混合型基金。

export type HoldingCategoryKey = 'index_fund' | 'bond_fund' | 'money_fund' | 'mixed_fund' | 'stock'

export interface HoldingCategoryMeta {
  key: HoldingCategoryKey
  label: string
  color: string
}

/** 固定展示顺序与配色，饼图、图例和明细保持一致。 */
export const HOLDING_CATEGORIES: readonly HoldingCategoryMeta[] = [
  { key: 'index_fund', label: '指数型基金', color: '#4C5BB4' },
  { key: 'bond_fund', label: '债券型基金', color: '#3E9E7E' },
  { key: 'money_fund', label: '货币型基金', color: '#E9A66B' },
  { key: 'mixed_fund', label: '混合型基金', color: '#A9A3D4' },
  { key: 'stock', label: '股票', color: '#D95C4A' },
] as const

const CATEGORY_BY_KEY = new Map(HOLDING_CATEGORIES.map((item) => [item.key, item] as const))

export interface HoldingCompositionInput {
  kind: string
  /** 基金全称、用户别名等，用于识别细分类型。 */
  name?: string
  /** 持仓市值（分）。 */
  valueCents: number
}

export interface HoldingCompositionSlice extends HoldingCategoryMeta {
  valueCents: number
  /** 占全部持仓市值的比例；总市值为 0 时为 0。 */
  ratio: number
  /** 该分类下市值大于 0 的持仓行数。 */
  count: number
}

const MONEY_RE = /货币|现金|理财/
const BOND_RE = /债/
const MIXED_RE = /混合|灵活配置|平衡|偏债|偏股|配置型/
const INDEX_RE = /指数|ETF|LOF|联接|中证|沪深|上证|深证|创业板|科创|红利|恒生|纳斯达克|标普|国证/

/** 把单条持仓归类到五类之一。 */
export function classifyHolding(kind: string, name = ''): HoldingCategoryKey {
  if (kind === 'stock') return 'stock'
  if (kind === 'bond') return 'bond_fund'
  if (kind === 'cash') return 'money_fund'
  const text = name.toUpperCase()
  if (MONEY_RE.test(text)) return 'money_fund'
  if (BOND_RE.test(text)) return 'bond_fund'
  if (MIXED_RE.test(text)) return 'mixed_fund'
  if (INDEX_RE.test(text)) return 'index_fund'
  // 场内 ETF 绝大多数为指数基金；未识别关键词的场外基金按混合型归集。
  return kind === 'etf' ? 'index_fund' : 'mixed_fund'
}

/** 聚合持仓市值到固定顺序的五类，返回全部分类（含 0 值分类）。 */
export function buildHoldingComposition(items: HoldingCompositionInput[]): HoldingCompositionSlice[] {
  const totals = new Map<HoldingCategoryKey, { valueCents: number; count: number }>()
  let totalCents = 0
  for (const item of items) {
    const value = Number.isFinite(item.valueCents) ? Math.max(item.valueCents, 0) : 0
    const key = classifyHolding(item.kind, item.name)
    const current = totals.get(key) ?? { valueCents: 0, count: 0 }
    current.valueCents += value
    if (value > 0) {
      current.count += 1
      totalCents += value
    }
    totals.set(key, current)
  }
  return HOLDING_CATEGORIES.map((meta) => {
    const current = totals.get(meta.key) ?? { valueCents: 0, count: 0 }
    return {
      ...(CATEGORY_BY_KEY.get(meta.key) ?? meta),
      valueCents: current.valueCents,
      ratio: totalCents > 0 ? current.valueCents / totalCents : 0,
      count: current.count,
    }
  })
}
