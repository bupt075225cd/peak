import { http } from './index'

// 统一响应结构（复用 api/index 的 axios 实例与拦截器）。
interface ApiResponse<T = unknown> {
  code: number
  message: string
  data?: T
}

// 账本分类：敏感字段一律由服务端加密，前端只见枚举 key。
export type LedgerCategory = 'liquid' | 'fixed' | 'investment' | 'receivable' | 'liability'
export type RiskType = 'cash' | 'stable' | 'long' | 'none'

export interface LedgerSubTypeMeta {
  key: string
  label: string
  icon: string
  is_fixed: boolean
}

export interface LedgerCategoryMeta {
  key: LedgerCategory
  label: string
  kind: 'asset' | 'liability'
  color: string
  sub_types: LedgerSubTypeMeta[]
  /** 分类口径说明（更新流程的「什么是{分类}」与子类弹层顶部文案）。 */
  description: string
}

export interface LedgerRiskMeta {
  key: RiskType
  label: string
}

export interface LedgerCurrencyMeta {
  key: string
  label: string
  symbol: string
}

/** 年度收支大类：固定支出 / 固定收入。 */
export type IncomeCategory = 'fixed_expense' | 'fixed_income'
/** 收支类型。 */
export type IncomeDirection = 'expense' | 'income'

export interface LedgerIncomeSubTypeMeta {
  key: string
  label: string
  /** 被动收入（利息、分红、租金等），用于财务自由度。 */
  is_passive: boolean
}

export interface LedgerIncomeCategoryMeta {
  key: IncomeCategory
  label: string
  direction: IncomeDirection
  color: string
  description: string
  sub_types: LedgerIncomeSubTypeMeta[]
}

export interface LedgerMeta {
  categories: LedgerCategoryMeta[]
  /** 年度收支分类；老版本服务端可能不返回。 */
  income_categories?: LedgerIncomeCategoryMeta[]
  risk_types: LedgerRiskMeta[]
  currencies: LedgerCurrencyMeta[]
  consent_policy_version: string
  consent_required: boolean
}

export interface LedgerItem {
  id: number
  name: string
  category: LedgerCategory
  sub_type: string
  amount_cents: number
  currency: string
  risk_type: RiskType
  member_id: number | null
  member_name: string
  note: string
  version: number
  updated_at: string
}

export interface LedgerSummaryChild {
  key: string
  label: string
  amount_cents: number
  count: number
  is_fixed: boolean
}

export interface LedgerSummaryGroup {
  category: LedgerCategory
  label: string
  kind: 'asset' | 'liability'
  color: string
  amount_cents: number
  count: number
  children: LedgerSummaryChild[]
}

export interface LedgerSummary {
  groups: LedgerSummaryGroup[]
  total_asset_cents: number
  total_liability_cents: number
  net_asset_cents: number
  item_count: number
  updated_at: string
  has_foreign: boolean
  consent_required: boolean
}

export interface LedgerItemList {
  items: LedgerItem[]
  total: number
  sum_cents: number
  category_counts: Partial<Record<LedgerCategory, number>>
}

export interface LedgerMember {
  id: number
  name: string
  sort_order: number
  /** 是否在家庭资产记账的成员入口中显示（关闭后仍保留成员与名下条目）。 */
  visible: boolean
}

/**
 * 汇总范围：'' 为全部；'self' 为未归属任何成员的条目（总览里的「我」）；
 * 其余为成员 ID 字符串。
 */
export type MemberScope = '' | 'self' | `${number}`

export interface SnapshotBreakdown {
  category: LedgerCategory
  label: string
  amount_cents: number
  count: number
}

export interface SnapshotPayload {
  total_asset_cents: number
  total_liability_cents: number
  net_asset_cents: number
  breakdown: SnapshotBreakdown[]
}

export interface LedgerSnapshot {
  period: string
  payload: SnapshotPayload
  updated_at: string
}

export interface LedgerConsent {
  policy_version: string
  required: boolean
  consented_at: string | null
}

export interface LedgerDeletion {
  status: 'none' | 'pending' | 'cancelled' | 'completed'
  requested_at: string | null
  execute_after: string | null
  days_left: number
}

export interface LedgerItemInput {
  name: string
  category: LedgerCategory
  sub_type: string
  amount_cents: number
  currency: string
  risk_type: RiskType
  member_id: number | null
  note: string
}

/** 年度收支流水（金额与备注由服务端加密存储）。 */
export interface LedgerIncomeEntry {
  id: number
  year: string
  occur_date: string
  direction: IncomeDirection
  category: IncomeCategory
  category_label: string
  sub_type: string
  sub_type_label: string
  amount_cents: number
  note: string
  version: number
  updated_at: string
}

export interface LedgerIncomeInput {
  occur_date: string
  direction: IncomeDirection
  category: IncomeCategory
  sub_type: string
  amount_cents: number
  note: string
}

export interface IncomeBreakdownItem {
  category: IncomeCategory
  sub_type: string
  label: string
  direction: IncomeDirection
  amount_cents: number
  count: number
  is_passive: boolean
}

/** 年度收支汇总：比率以小数返回，分母为 0 时为 null。 */
export interface LedgerIncomeSummary {
  year: string
  total_income_cents: number
  total_expense_cents: number
  fixed_expense_cents: number
  passive_income_cents: number
  balance_cents: number
  fixed_expense_ratio: number | null
  surplus_ratio: number | null
  financial_freedom: number | null
  entry_count: number
  breakdown: IncomeBreakdownItem[]
  entries: LedgerIncomeEntry[]
}

/** 总览视图：排除固定资产后在客户端重算，0 网络请求。 */
export interface LedgerSummaryView {
  groups: LedgerSummaryGroup[]
  totalAssetCents: number
  totalLiabilityCents: number
  netAssetCents: number
  itemCount: number
  excludeFixed: boolean
}

export interface LedgerItemQuery {
  category?: string
  keyword?: string
  offset?: number
  limit?: number
}

// ── 元数据与聚合 ──────────────────────────────────────────

export async function getMeta(): Promise<LedgerMeta> {
  const { data } = await http.get<ApiResponse<LedgerMeta>>('/ledger/meta')
  return data.data as LedgerMeta
}

/** 按成员范围取汇总；筛选在服务端解密后完成，前端无需聚合密文。 */
export async function getSummary(scope: MemberScope = ''): Promise<LedgerSummary> {
  const { data } =
    scope === ''
      ? await http.get<ApiResponse<LedgerSummary>>('/ledger/summary')
      : await http.get<ApiResponse<LedgerSummary>>('/ledger/summary', { params: { member_id: scope } })
  return data.data as LedgerSummary
}

/**
 * 按「是否排除固定资产」构建总览视图。
 *
 * 固定资产整类剔除（含房产、汽车等自用实物），负债不受影响；
 * 排除后负债率可能超过 100%，按实际值展示、不做截断。
 */
export function buildSummaryView(summary: LedgerSummary, excludeFixed: boolean): LedgerSummaryView {
  const groups = summary.groups.filter((g) => !(excludeFixed && g.category === 'fixed'))
  let totalAssetCents = 0
  let totalLiabilityCents = 0
  let itemCount = 0
  for (const group of groups) {
    if (group.kind === 'liability') totalLiabilityCents += group.amount_cents
    else totalAssetCents += group.amount_cents
    itemCount += group.count
  }
  return {
    groups,
    totalAssetCents,
    totalLiabilityCents,
    netAssetCents: totalAssetCents - totalLiabilityCents,
    itemCount,
    excludeFixed,
  }
}

// ── 条目 ──────────────────────────────────────────────────

export async function listItems(query: LedgerItemQuery = {}): Promise<LedgerItemList> {
  const params: Record<string, string | number> = {
    offset: query.offset ?? 0,
    limit: query.limit ?? 20,
  }
  if (query.category) params.category = query.category
  if (query.keyword?.trim()) params.keyword = query.keyword.trim()
  const { data } = await http.get<ApiResponse<LedgerItemList>>('/ledger/items', { params })
  const payload = data.data
  return {
    items: payload?.items ?? [],
    total: payload?.total ?? 0,
    sum_cents: payload?.sum_cents ?? 0,
    category_counts: payload?.category_counts ?? {},
  }
}

export async function createItem(input: LedgerItemInput): Promise<LedgerItem> {
  const { data } = await http.post<ApiResponse<LedgerItem>>('/ledger/items', input)
  return data.data as LedgerItem
}

export async function updateItem(id: number, input: LedgerItemInput, version: number): Promise<LedgerItem> {
  const { data } = await http.put<ApiResponse<LedgerItem>>(`/ledger/items/${id}`, { ...input, version })
  return data.data as LedgerItem
}

export async function deleteItem(id: number): Promise<void> {
  await http.delete(`/ledger/items/${id}`)
}

// ── 年度收支（家庭利润表）─────────────────────────────────

/** 按年度取收支流水与利润表指标。 */
export async function getIncome(year: string): Promise<LedgerIncomeSummary> {
  const { data } = await http.get<ApiResponse<LedgerIncomeSummary>>('/ledger/income', { params: { year } })
  const payload = data.data as LedgerIncomeSummary
  return {
    ...payload,
    breakdown: payload?.breakdown ?? [],
    entries: payload?.entries ?? [],
    fixed_expense_ratio: payload?.fixed_expense_ratio ?? null,
    surplus_ratio: payload?.surplus_ratio ?? null,
    financial_freedom: payload?.financial_freedom ?? null,
  }
}

export async function createIncomeEntry(input: LedgerIncomeInput): Promise<LedgerIncomeEntry> {
  const { data } = await http.post<ApiResponse<LedgerIncomeEntry>>('/ledger/income/entries', input)
  return data.data as LedgerIncomeEntry
}

export async function updateIncomeEntry(
  id: number,
  input: LedgerIncomeInput,
  version: number,
): Promise<LedgerIncomeEntry> {
  const { data } = await http.put<ApiResponse<LedgerIncomeEntry>>(`/ledger/income/entries/${id}`, {
    ...input,
    version,
  })
  return data.data as LedgerIncomeEntry
}

export async function deleteIncomeEntry(id: number): Promise<void> {
  await http.delete(`/ledger/income/entries/${id}`)
}

// ── 成员 ──────────────────────────────────────────────────

export async function listMembers(): Promise<LedgerMember[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerMember[] }>>('/ledger/members')
  return data.data?.items ?? []
}

export async function createMember(name: string, visible = true): Promise<LedgerMember> {
  const { data } = await http.post<ApiResponse<LedgerMember>>('/ledger/members', { name, visible })
  return data.data as LedgerMember
}

/** 修改成员昵称与「是否在记账中显示」；仅传需要变更的字段。 */
export async function updateMember(
  id: number,
  patch: { name?: string; visible?: boolean },
): Promise<LedgerMember> {
  const { data } = await http.put<ApiResponse<LedgerMember>>(`/ledger/members/${id}`, patch)
  return data.data as LedgerMember
}

export async function renameMember(id: number, name: string): Promise<LedgerMember> {
  return updateMember(id, { name })
}

export async function deleteMember(id: number): Promise<void> {
  await http.delete(`/ledger/members/${id}`)
}

// ── 月度快照 ──────────────────────────────────────────────

export async function listSnapshots(year: string): Promise<LedgerSnapshot[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerSnapshot[] }>>('/ledger/snapshots', {
    params: { year },
  })
  return data.data?.items ?? []
}

// ── 收益：自动化资产核算（资产库 / 交易 / 现金 / 行情）──────

/** 资金流向：in = 投入（计入本金），out = 转出（冲减本金）。 */
export type FlowDirection = 'in' | 'out'

/** 资产类别：决定计价方式与数量精度。 */
export type AssetKind = 'stock' | 'etf' | 'fund_otc' | 'bond' | 'cash'

/** 资产字典命中项（代码搜索）。 */
export interface MarketSymbolHit {
  symbol: string
  name: string
  kind: AssetKind
  market: string
  currency: string
}

export interface PortfolioAsset {
  id: number
  symbol: string
  /** 字典名称（无字典时等于别名）。 */
  name: string
  alias: string
  kind: AssetKind
  kind_label: string
  market: string
  currency: string
  archived: boolean
  created_at: string
}

export interface PortfolioAssetInput {
  symbol: string
  alias?: string
  kind?: AssetKind
  market?: string
  currency?: string
}

export type TradeDirection = 'buy' | 'sell'
/** confirmed = 已确认；pending_nav = 场外基金未知价申购，待 T+1 净值确认。 */
export type TradeStatus = 'confirmed' | 'pending_nav'

/** 交易视图：数量与价格为 1e4 定点整数，金额为分。 */
export interface LedgerTrade {
  id: number
  asset_id: number
  symbol: string
  name: string
  trade_date: string
  direction: TradeDirection
  status: TradeStatus
  shares_scaled: number
  price_scaled: number
  fee_cents: number
  amount_cents: number
  note: string
  /** 归属成员；null 表示本人。 */
  member_id: number | null
  /** 成员昵称快照（删除成员后仍展示历史归属）。 */
  member_name: string
  created_at: string
}

export interface TradeInput {
  asset_id: number
  trade_date: string
  direction: TradeDirection
  shares_scaled: number
  price_scaled?: number
  fee_cents?: number
  note?: string
  /** 场外基金「按当日净值成交」：价格留空，待确认。 */
  unknown_price?: boolean
  member_id?: number | null
}

export interface CashAccount {
  currency: string
  opening_date: string
  opening_cents: number
}

export type CashAdjustKind = 'dividend' | 'coupon' | 'fee' | 'tax' | 'other'

export interface LedgerCashAdjustment {
  id: number
  symbol: string
  kind: CashAdjustKind
  adjust_date: string
  amount_cents: number
  note: string
  member_id: number | null
  member_name: string
  created_at: string
}

export interface CashAdjustmentInput {
  symbol?: string
  kind: CashAdjustKind
  adjust_date: string
  amount_cents: number
  note?: string
  member_id?: number | null
}

/** 手工校准原因（行情缺失/特殊资产兜底）。 */
export type AdjustReason = 'missing_quote' | 'pending_nav' | 'special_asset' | 'other'

export interface LedgerValuation {
  id: number
  value_date: string
  value_cents: number
  reason?: AdjustReason
  updated_at: string
}

export interface LedgerCashFlow {
  id: number
  flow_date: string
  direction: FlowDirection
  amount_cents: number
  note: string
  member_id: number | null
  member_name: string
  created_at: string
}

export interface ReturnsPoint {
  date: string
  value_cents: number
  cumulative_return_cents: number
}

/** 曲线上的资金进出标记（只带方向与当日累计收益，不带金额）。 */
export interface ReturnsFlowMark {
  date: string
  direction: FlowDirection
  cumulative_return_cents: number
}

/** 期末持仓（数量 1e4 定点，金额单位分）。同一标的按成员拆行，member_id 为空表示「我」（未归属）。 */
export interface ReturnsPosition {
  asset_id: number
  symbol: string
  name: string
  kind: AssetKind
  member_id: number | null
  member_name: string
  shares_scaled: number
  cost_cents: number
  price_scaled: number
  price_date: string
  value_cents: number
  pnl_cents: number
  stale_days: number
}

/** 单个资产的累计收益曲线（value 为持仓市值，cumulative 为含已实现/分红的累计收益）。 */
export interface AssetReturnsSeries {
  symbol: string
  name: string
  kind: AssetKind
  cumulative_return_cents: number
  /** 期末持仓市值。 */
  value_cents: number
  /** 资产自身口径的收益率；数据不足时为空。 */
  mwr: number | null
  annualized: number | null
  twr: number | null
  /** 资产首个估值日至最后一个估值日的天数（含首尾）。 */
  days: number
  series: ReturnsPoint[]
}

export interface LedgerReturns {
  scope: 'investment'
  asset_cents: number
  cash_cents: number
  cumulative_return_cents: number
  /** 累计资金加权收益率（小数）；数据不足时为空。 */
  mwr: number | null
  annualized: number | null
  /** 时间加权收益率（小数）；数据不足时为空。 */
  twr: number | null
  first_date: string
  last_date: string
  days: number
  record_count: number
  flow_count: number
  pending_trades: number
  has_foreign: boolean
  series: ReturnsPoint[]
  flows: ReturnsFlowMark[]
  positions: ReturnsPosition[]
  /** 有交易资产的累计收益曲线，用于切换单资产展示。 */
  asset_series: AssetReturnsSeries[]
  last_quote_date: string
  missing_dates: string[]
  override_dates: string[]
  quote_provider: string
}

/** 行情覆盖状态（收益页顶部状态条）。 */
export interface MarketStatus {
  provider: string
  last_quote_date: string
  tracked_symbols: number
  coverage_percent: number
  missing_dates: string[]
}

export interface ValuationInput {
  value_date: string
  value_cents: number
  reason?: AdjustReason
}

export interface CashFlowInput {
  flow_date: string
  direction: FlowDirection
  amount_cents: number
  note: string
  member_id?: number | null
}

/** 收益页聚合：指标 + 累计收益序列 + 资金进出标记 + 持仓。 */
export async function getReturns(params?: {
  from?: string
  to?: string
  /** 归属成员筛选：省略表示全部，0 表示「我」（未归属）。 */
  member_id?: number
}): Promise<LedgerReturns> {
  const { data } = await http.get<ApiResponse<LedgerReturns>>('/ledger/returns', { params })
  const payload = data.data as LedgerReturns
  return {
    ...payload,
    series: payload?.series ?? [],
    flows: payload?.flows ?? [],
    positions: payload?.positions ?? [],
    asset_series: (payload?.asset_series ?? []).map((item) => {
      const last = item.series?.[item.series.length - 1]
      return {
        ...item,
        value_cents: item.value_cents ?? last?.value_cents ?? 0,
        mwr: item.mwr ?? null,
        annualized: item.annualized ?? null,
        twr: item.twr ?? null,
        days: item.days ?? 0,
      }
    }),
    missing_dates: payload?.missing_dates ?? [],
    override_dates: payload?.override_dates ?? [],
  }
}

// ── 资产库 ────────────────────────────────────────────────

export async function searchMarketSymbols(keyword: string): Promise<MarketSymbolHit[]> {
  const { data } = await http.get<ApiResponse<{ items: MarketSymbolHit[] }>>('/ledger/market-symbols', {
    params: { q: keyword },
  })
  return data.data?.items ?? []
}

export async function listAssets(): Promise<PortfolioAsset[]> {
  const { data } = await http.get<ApiResponse<{ items: PortfolioAsset[] }>>('/ledger/portfolio/assets')
  return data.data?.items ?? []
}

export async function createAsset(input: PortfolioAssetInput): Promise<PortfolioAsset> {
  const { data } = await http.post<ApiResponse<PortfolioAsset>>('/ledger/portfolio/assets', input)
  return data.data as PortfolioAsset
}

export async function updateAsset(
  id: number,
  input: { alias?: string; archived?: boolean },
): Promise<PortfolioAsset> {
  const { data } = await http.patch<ApiResponse<PortfolioAsset>>(`/ledger/portfolio/assets/${id}`, input)
  return data.data as PortfolioAsset
}

// ── 交易 ──────────────────────────────────────────────────

export async function listTrades(): Promise<LedgerTrade[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerTrade[] }>>('/ledger/portfolio/trades')
  return data.data?.items ?? []
}

export async function createTrade(input: TradeInput): Promise<LedgerTrade> {
  const { data } = await http.post<ApiResponse<LedgerTrade>>('/ledger/portfolio/trades', input)
  return data.data as LedgerTrade
}

/** 回填场外基金净值（pending_nav → confirmed）。 */
export async function confirmTradeNAV(id: number, priceScaled: number): Promise<LedgerTrade> {
  const { data } = await http.post<ApiResponse<LedgerTrade>>(`/ledger/portfolio/trades/${id}/confirm`, {
    price_scaled: priceScaled,
  })
  return data.data as LedgerTrade
}

export async function deleteTrade(id: number): Promise<void> {
  await http.delete(`/ledger/portfolio/trades/${id}`)
}

// ── 现金 ──────────────────────────────────────────────────

export async function getCashAccount(): Promise<CashAccount> {
  const { data } = await http.get<ApiResponse<CashAccount>>('/ledger/portfolio/cash')
  return (data.data ?? { currency: 'CNY', opening_date: '', opening_cents: 0 }) as CashAccount
}

export async function setCashAccount(input: CashAccount): Promise<CashAccount> {
  const { data } = await http.put<ApiResponse<CashAccount>>('/ledger/portfolio/cash', input)
  return data.data as CashAccount
}

export async function listCashAdjustments(): Promise<LedgerCashAdjustment[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerCashAdjustment[] }>>(
    '/ledger/portfolio/cash-adjustments',
  )
  return data.data?.items ?? []
}

export async function createCashAdjustment(input: CashAdjustmentInput): Promise<LedgerCashAdjustment> {
  const { data } = await http.post<ApiResponse<LedgerCashAdjustment>>('/ledger/portfolio/cash-adjustments', input)
  return data.data as LedgerCashAdjustment
}

export async function deleteCashAdjustment(id: number): Promise<void> {
  await http.delete(`/ledger/portfolio/cash-adjustments/${id}`)
}

// ── 手工校准 ──────────────────────────────────────────────

export async function listValuations(): Promise<LedgerValuation[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerValuation[] }>>('/ledger/portfolio/adjustments')
  return data.data?.items ?? []
}

/** 记录/覆盖某日组合市值校准值（同日重复提交即覆盖）。 */
export async function upsertValuation(input: ValuationInput): Promise<LedgerValuation> {
  const { data } = await http.post<ApiResponse<LedgerValuation>>('/ledger/portfolio/adjustments', input)
  return data.data as LedgerValuation
}

export async function deleteValuation(id: number): Promise<void> {
  await http.delete(`/ledger/portfolio/adjustments/${id}`)
}

// ── 资金流水与行情 ────────────────────────────────────────

export async function listCashFlows(): Promise<LedgerCashFlow[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerCashFlow[] }>>('/ledger/portfolio/cash-flows')
  return data.data?.items ?? []
}

export async function createCashFlow(input: CashFlowInput): Promise<LedgerCashFlow> {
  const { data } = await http.post<ApiResponse<LedgerCashFlow>>('/ledger/portfolio/cash-flows', input)
  return data.data as LedgerCashFlow
}

export async function deleteCashFlow(id: number): Promise<void> {
  await http.delete(`/ledger/portfolio/cash-flows/${id}`)
}

export async function getMarketStatus(): Promise<MarketStatus> {
  const { data } = await http.get<ApiResponse<MarketStatus>>('/ledger/marketdata/status')
  return data.data as MarketStatus
}

/** 手动刷新行情（服务端异步抓取，返回本次覆盖的标的数）。 */
export async function refreshMarketQuotes(): Promise<{ refreshed: number; status: MarketStatus }> {
  const { data } = await http.post<ApiResponse<{ refreshed: number; status: MarketStatus }>>(
    '/ledger/marketdata/refresh',
  )
  return data.data as { refreshed: number; status: MarketStatus }
}

// ── 隐私：同意 / 导出 / 注销 ──────────────────────────────

export async function getConsent(): Promise<LedgerConsent> {
  const { data } = await http.get<ApiResponse<LedgerConsent>>('/ledger/privacy/consent')
  return data.data as LedgerConsent
}

export async function acceptConsent(policyVersion: string): Promise<LedgerConsent> {
  const { data } = await http.post<ApiResponse<LedgerConsent>>('/ledger/privacy/consent', {
    policy_version: policyVersion,
  })
  return data.data as LedgerConsent
}

/** 全量导出：需新鲜令牌，服务端以文件流返回。 */
export async function exportLedger(): Promise<{ blob: Blob; filename: string }> {
  const response = await http.get('/ledger/privacy/export', { responseType: 'blob', timeout: 60000 })
  return {
    blob: response.data as Blob,
    filename: parseFilename(response.headers['content-disposition']) ?? '家庭资产账本导出.json',
  }
}

export function parseFilename(disposition?: string): string | null {
  if (!disposition) return null
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(disposition)
  if (utf8?.[1]) {
    try {
      return decodeURIComponent(utf8[1])
    } catch {
      return null
    }
  }
  const ascii = /filename="?([^";]+)"?/i.exec(disposition)
  return ascii?.[1] ?? null
}

export async function getDeletion(): Promise<LedgerDeletion> {
  const { data } = await http.get<ApiResponse<LedgerDeletion>>('/ledger/privacy/deletion')
  return data.data as LedgerDeletion
}

export async function requestDeletion(): Promise<LedgerDeletion> {
  const { data } = await http.post<ApiResponse<LedgerDeletion>>('/ledger/privacy/deletion')
  return data.data as LedgerDeletion
}

export async function cancelDeletion(): Promise<LedgerDeletion> {
  const { data } = await http.delete<ApiResponse<LedgerDeletion>>('/ledger/privacy/deletion')
  return data.data as LedgerDeletion
}

export async function purgeNow(): Promise<void> {
  await http.post('/ledger/privacy/deletion/purge')
}

/** 判断错误是否为「需要重认证」（428 / 业务码 1007）。 */
export function isReauthRequired(error: unknown): boolean {
  const status = (error as { response?: { status?: number } })?.response?.status
  return status === 428
}

/** 取业务错误消息，回退到通用文案。 */
export function errorMessage(error: unknown, fallback = '操作失败，请稍后重试'): string {
  const data = (error as { response?: { data?: { message?: string } } })?.response?.data
  return data?.message || fallback
}
