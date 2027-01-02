import { http } from './index'

// 统一响应结构（复用 api/index 的 axios 实例与拦截器）。
interface ApiResponse<T = unknown> {
  code: number
  message: string
  data?: T
}

// 账本分类：敏感字段一律由服务端加密，前端只见枚举 key。
export type LedgerCategory = 'liquid' | 'fixed' | 'investment' | 'receivable' | 'liability'
export type RiskType = 'cash' | 'stable' | 'long' | 'fixed' | 'none'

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
  /** 类别说明（标记资产时的选择卡片文案）。 */
  description?: string
}

export interface LedgerInsuranceCategoryMeta {
  key: string
  label: string
}

export interface LedgerInsuranceFrequencyMeta {
  key: string
  label: string
  /** 每年缴费次数（年度=1、季度=4、月度=12）。 */
  months: number
}

/** 保单分类与缴费频率枚举。 */
export interface LedgerInsuranceMeta {
  categories: LedgerInsuranceCategoryMeta[]
  frequencies: LedgerInsuranceFrequencyMeta[]
}

export interface LedgerCurrencyMeta {
  key: string
  label: string
  symbol: string
}

/** 现金流方向：收入 / 支出。 */
export type CashflowDirection = 'income' | 'expense'
/** 收支频率：每年 / 每季 / 每月。 */
export type CashflowFrequency = 'yearly' | 'quarterly' | 'monthly'
/** 支出类型：稳定 / 弹性 / 其他（仅分类展示，不参与预算执行率）。 */
export type CashflowExpenseType = 'stable' | 'flexible' | 'other'

export interface CashflowFrequencyMeta {
  key: CashflowFrequency
  label: string
  /** 每年发生次数（yearly=1、quarterly=4、monthly=12）。 */
  months: number
}

export interface CashflowKindMeta {
  key: string
  label: string
  icon: string
  default_frequency: CashflowFrequency
  /** 支出子类的默认类型；收入为空串。 */
  default_expense_type: CashflowExpenseType | ''
  /** 自定义收入可勾选「计入被动收入」。 */
  allows_passive: boolean
  /** 预置收入子类是否默认计入被动收入（收租为 true）。 */
  default_passive: boolean
}

export interface CashflowExpenseTypeMeta {
  key: CashflowExpenseType
  label: string
  description: string
}

/** 现金流枚举与预置项（与后端 CashflowMeta 一一对应）。 */
export interface CashflowMeta {
  frequencies: CashflowFrequencyMeta[]
  income_kinds: CashflowKindMeta[]
  expense_kinds: CashflowKindMeta[]
  expense_types: CashflowExpenseTypeMeta[]
}

export interface LedgerMeta {
  categories: LedgerCategoryMeta[]
  /** 年度现金流枚举；老版本服务端可能不返回。 */
  cashflow?: CashflowMeta
  risk_types: LedgerRiskMeta[]
  currencies: LedgerCurrencyMeta[]
  /** 保单枚举；老版本服务端可能不返回。 */
  insurance?: LedgerInsuranceMeta
  consent_policy_version: string
  consent_required: boolean
}

export interface LedgerItem {
  id: number
  name: string
  category: LedgerCategory
  sub_type: string
  amount_cents: number
  /** 服务端按汇率折算后的人民币金额（分）；列表接口返回，其他场景缺省。 */
  amount_cny_cents?: number
  currency: string
  risk_type: RiskType
  member_id: number | null
  member_name: string
  note: string
  version: number
  updated_at: string
  /** 自动核算生成的只读条目（投资理财）。 */
  read_only?: boolean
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
  /** 四笔钱分桶：活钱 / 稳健 / 长期按资产类型标记汇总，保险按保单每年保费汇总。 */
  money_buckets?: LedgerMoneyBucket[]
  total_asset_cents: number
  total_liability_cents: number
  net_asset_cents: number
  item_count: number
  /** 家庭保单件数与每年保费合计；老版本服务端可能不返回。 */
  insurance_policy_count?: number
  insurance_annual_premium_cents?: number
  updated_at: string
  has_foreign: boolean
  /** 本次汇总使用的最新汇率日期（含外币时返回）。 */
  fx_rate_date?: string
  consent_required: boolean
}

/** 四笔钱分桶键：前三项沿用资产类型标记，保险按保单汇总。 */
export type MoneyBucketKey = 'cash' | 'stable' | 'long' | 'insurance'

export interface LedgerMoneyBucket {
  key: MoneyBucketKey | string
  label: string
  amount_cents: number
  count: number
}

export interface LedgerItemList {
  items: LedgerItem[]
  total: number
  sum_cents: number
  category_counts: Partial<Record<LedgerCategory, number>>
  has_foreign?: boolean
  /** 本次合计使用的最新汇率日期（含外币时返回）。 */
  fx_rate_date?: string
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

/** 快照明细键：新版按资产类型分桶（活钱/稳健/长期/固定/其他/负债），兼容旧版资产分类键。 */
export type SnapshotBreakdownCategory = LedgerCategory | 'cash' | 'stable' | 'long' | 'other'

export interface SnapshotBreakdown {
  category: SnapshotBreakdownCategory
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
  /** 更新时间 YYYY-MM-DD；缺省为当前时间，可回填历史日期。 */
  updated_at?: string
}

/** 家庭保险保单：名称、保险公司、被保险人、保额与缴费金额均为服务端密文。 */
export interface InsurancePolicy {
  id: number
  name: string
  company: string
  member_id: number | null
  insured_name: string
  category: string
  category_label: string
  frequency: string
  frequency_label: string
  /** 每期缴费金额（分）。 */
  amount_cents: number
  /** 按缴费频率折算的每年保费（分）。 */
  annual_premium_cents: number
  /** 保额（分）。 */
  coverage_cents: number
  version: number
  updated_at: string
}

export interface InsurancePolicyInput {
  name: string
  company: string
  member_id: number | null
  category: string
  frequency: string
  amount_cents: number
  coverage_cents: number
}

/** 年度现金流预算项：名称与金额密文存储，年度金额由服务端派生。 */
export interface CashflowItem {
  id: number
  /** 预算所属年度（YYYY）。 */
  year: string
  direction: CashflowDirection
  kind: string
  kind_label: string
  icon: string
  name: string
  /** 每期金额（分）。 */
  amount_cents: number
  frequency: CashflowFrequency
  frequency_label: string
  /** 每期金额折算的年度金额（分）。 */
  annual_cents: number
  expense_type: CashflowExpenseType | ''
  expense_type_label: string
  is_passive: boolean
  sort_order: number
  version: number
  updated_at: string
}

export interface CashflowItemInput {
  /** 预算所属年度（YYYY）；省略由服务端默认当前年度，更新时不可修改。 */
  year?: string
  direction: CashflowDirection
  kind: string
  name: string
  amount_cents: number
  frequency: CashflowFrequency
  expense_type: CashflowExpenseType | ''
  is_passive: boolean
}

/** 年度预估与派生指标；分母为 0 时比率为 null。 */
export interface CashflowPlanned {
  income_cents: number
  expense_cents: number
  balance_cents: number
  /** 结余率 = 结余 ÷ 收入。 */
  balance_rate: number | null
  passive_income_cents: number
  stable_expense_cents: number
  /** 财务自由度 = 被动收入 ÷ 固定支出。 */
  financial_freedom: number | null
}

/** 某月计划（年度均摊）与实际记录。 */
export interface CashflowMonth {
  /** YYYY-MM */
  month: string
  planned_income_cents: number
  planned_expense_cents: number
  actual_income_cents: number
  actual_expense_cents: number
  recorded: boolean
}

/** 项目级月度收支记录：收入每月一条（可修正），支出可逐笔记录。 */
export interface CashflowEntry {
  id: number
  item_id: number
  direction: CashflowDirection
  /** YYYY-MM */
  month: string
  amount_cents: number
  note: string
  version: number
  updated_at: string
}

export interface CashflowIncomeMonthItem {
  item_id: number
  /** 0 表示按该月 0 元记录，覆盖预算兜底。 */
  amount_cents: number
}

export interface CashflowIncomeMonthInput {
  items: CashflowIncomeMonthItem[]
}

export interface CashflowExpenseMonthItem {
  item_id: number
  /** 0 表示按该月 0 元记录，覆盖预算兜底。 */
  amount_cents: number
}

export interface CashflowExpenseMonthInput {
  items: CashflowExpenseMonthItem[]
}

export interface CashflowEntryInput {
  /** YYYY-MM */
  month: string
  amount_cents: number
  note?: string
  version?: number
}

export interface CashflowSummary {
  year: string
  items: CashflowItem[]
  planned: CashflowPlanned
  months: CashflowMonth[]
  entries: CashflowEntry[]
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
    has_foreign: payload?.has_foreign ?? false,
    fx_rate_date: payload?.fx_rate_date ?? '',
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

// ── 家庭保险保单 ──────────────────────────────────────────

export async function listInsurancePolicies(): Promise<InsurancePolicy[]> {
  const { data } = await http.get<ApiResponse<{ items: InsurancePolicy[] }>>('/ledger/insurance/policies')
  return data.data?.items ?? []
}

export async function createInsurancePolicy(input: InsurancePolicyInput): Promise<InsurancePolicy> {
  const { data } = await http.post<ApiResponse<InsurancePolicy>>('/ledger/insurance/policies', input)
  return data.data as InsurancePolicy
}

export async function updateInsurancePolicy(
  id: number,
  input: InsurancePolicyInput,
  version: number,
): Promise<InsurancePolicy> {
  const { data } = await http.put<ApiResponse<InsurancePolicy>>(`/ledger/insurance/policies/${id}`, {
    ...input,
    version,
  })
  return data.data as InsurancePolicy
}

export async function deleteInsurancePolicy(id: number): Promise<void> {
  await http.delete(`/ledger/insurance/policies/${id}`)
}

// ── 年度现金流（预算 + 月度追踪）───────────────────────────

/** 取某年度的预算项、预估指标、12 个月计划/实际与项目级月度记录。 */
export async function getCashflow(year: string): Promise<CashflowSummary> {
  const { data } = await http.get<ApiResponse<CashflowSummary>>('/ledger/cashflow', { params: { year } })
  const payload = data.data as CashflowSummary
  return {
    year: payload?.year ?? year,
    items: payload?.items ?? [],
    planned: payload.planned,
    months: payload?.months ?? [],
    entries: payload?.entries ?? [],
  }
}

export async function createCashflowItem(input: CashflowItemInput): Promise<CashflowItem> {
  const { data } = await http.post<ApiResponse<CashflowItem>>('/ledger/cashflow/items', input)
  return data.data as CashflowItem
}

export async function updateCashflowItem(
  id: number,
  input: CashflowItemInput,
  version: number,
): Promise<CashflowItem> {
  const { data } = await http.put<ApiResponse<CashflowItem>>(`/ledger/cashflow/items/${id}`, {
    ...input,
    version,
  })
  return data.data as CashflowItem
}

export async function deleteCashflowItem(id: number): Promise<void> {
  await http.delete(`/ledger/cashflow/items/${id}`)
}

/** 按传入顺序重排预算项（服务端会重算行 MAC）。 */
export async function reorderCashflowItems(ids: number[]): Promise<void> {
  await http.put('/ledger/cashflow/order', { ids })
}

/** 一次保存某月各收入项目的金额（收入追踪弹层）。 */
export async function saveCashflowIncomeMonth(
  month: string,
  input: CashflowIncomeMonthInput,
): Promise<CashflowEntry[]> {
  const { data } = await http.put<ApiResponse<{ entries: CashflowEntry[] }>>(
    `/ledger/cashflow/months/${month}/income`,
    input,
  )
  return data.data?.entries ?? []
}

/** 一次保存某月各支出项目的金额（支出追踪弹层）。 */
export async function saveCashflowExpenseMonth(
  month: string,
  input: CashflowExpenseMonthInput,
): Promise<CashflowEntry[]> {
  const { data } = await http.put<ApiResponse<{ entries: CashflowEntry[] }>>(
    `/ledger/cashflow/months/${month}/expense`,
    input,
  )
  return data.data?.entries ?? []
}

/** 为某个支出项目新增一笔月度记录。 */
export async function createCashflowEntry(itemId: number, input: CashflowEntryInput): Promise<CashflowEntry> {
  const { data } = await http.post<ApiResponse<CashflowEntry>>(`/ledger/cashflow/items/${itemId}/entries`, input)
  return data.data as CashflowEntry
}

/** 修正一笔月度记录（乐观锁）。 */
export async function updateCashflowEntry(
  id: number,
  input: CashflowEntryInput & { version: number },
): Promise<CashflowEntry> {
  const { data } = await http.put<ApiResponse<CashflowEntry>>(`/ledger/cashflow/entries/${id}`, input)
  return data.data as CashflowEntry
}

/** 删除一笔月度记录。 */
export async function deleteCashflowEntry(id: number): Promise<void> {
  await http.delete(`/ledger/cashflow/entries/${id}`)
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

export async function listSnapshots(year: string = 'all'): Promise<LedgerSnapshot[]> {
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
/** 交易类型：用于资产组成的稳健/长期分桶。 */
export type TradeRiskType = 'long' | 'stable'

/** 交易视图：数量与价格为 1e4 定点整数，金额为分。 */
export interface LedgerTrade {
  id: number
  asset_id: number
  symbol: string
  name: string
  trade_date: string
  direction: TradeDirection
  status: TradeStatus
  risk_type: TradeRiskType
  shares_scaled: number
  price_scaled: number
  fee_cents: number
  amount_cents: number
  /** 列表展示用的人民币折算值（外币交易按交易日汇率折算）。 */
  amount_cny_cents?: number
  fee_cny_cents?: number
  price_cny_scaled?: number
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
  risk_type?: TradeRiskType
  /** 场外基金「按当日净值成交」：价格留空，待确认。 */
  unknown_price?: boolean
  member_id?: number | null
}

/** 修改交易：只允许调整类型与备注。 */
export interface TradeUpdateInput {
  risk_type?: TradeRiskType
  note?: string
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
  /** 列表展示用的人民币折算值（外币调整按发生日汇率折算）。 */
  amount_cny_cents?: number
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

export type ShareAdjustKind = 'merge' | 'split'

export interface LedgerShareAdjustment {
  id: number
  symbol: string
  kind: ShareAdjustKind
  adjust_date: string
  /** 每 ratio_from 份旧份额折算为 ratio_to 份新份额。 */
  ratio_from: number
  ratio_to: number
  note: string
  created_at: string
}

export interface ShareAdjustmentInput {
  symbol: string
  kind: ShareAdjustKind
  adjust_date: string
  ratio_from: number
  ratio_to: number
  note?: string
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
  risk_type?: TradeRiskType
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

export interface MissingRange {
  start: string
  end: string
  count: number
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
  /** 历史折算使用的最新汇率日期（含外币时返回）。 */
  fx_rate_date?: string
  series: ReturnsPoint[]
  flows: ReturnsFlowMark[]
  positions: ReturnsPosition[]
  /** 有交易资产的累计收益曲线，用于切换单资产展示。 */
  asset_series: AssetReturnsSeries[]
  last_quote_date: string
  missing_dates: string[]
  missing_ranges: MissingRange[]
  missing_date_count: number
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
    missing_ranges: payload?.missing_ranges ?? [],
    missing_date_count: payload?.missing_date_count ?? (payload?.missing_dates?.length ?? 0),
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
  input: { kind?: AssetKind; alias?: string; archived?: boolean },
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

/** 修改交易类型与备注（其余字段不可改）。 */
export async function updateTrade(id: number, input: TradeUpdateInput): Promise<LedgerTrade> {
  const { data } = await http.patch<ApiResponse<LedgerTrade>>(`/ledger/portfolio/trades/${id}`, input)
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

// ── 红利再投资 ────────────────────────────────────────────

export interface DividendReinvestmentInput {
  symbol: string
  adjust_date: string
  shares_scaled: number
  /** 留空或 0 时由后端按确认日（或之前最近可得）单位净值自动解析。 */
  price_scaled?: number
  note?: string
  member_id?: number | null
}

export interface LedgerDividendReinvestment {
  adjustment: LedgerCashAdjustment
  trade: LedgerTrade
  price_scaled: number
  price_date: string
  amount_cents: number
}

export async function createDividendReinvestment(
  input: DividendReinvestmentInput,
): Promise<LedgerDividendReinvestment> {
  const { data } = await http.post<ApiResponse<LedgerDividendReinvestment>>(
    '/ledger/portfolio/dividend-reinvestments',
    input,
  )
  return data.data as LedgerDividendReinvestment
}

// ── 份额调整（基金份额合并/拆分）─────────────────────────

export async function listShareAdjustments(): Promise<LedgerShareAdjustment[]> {
  const { data } = await http.get<ApiResponse<{ items: LedgerShareAdjustment[] }>>(
    '/ledger/portfolio/share-adjustments',
  )
  return data.data?.items ?? []
}

export async function createShareAdjustment(input: ShareAdjustmentInput): Promise<LedgerShareAdjustment> {
  const { data } = await http.post<ApiResponse<LedgerShareAdjustment>>('/ledger/portfolio/share-adjustments', input)
  return data.data as LedgerShareAdjustment
}

export async function deleteShareAdjustment(id: number): Promise<void> {
  await http.delete(`/ledger/portfolio/share-adjustments/${id}`)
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

/** 加密导出信封的格式标识（与后端 security.ExportEnvelopeFormat 一致）。 */
const EXPORT_ENVELOPE_FORMAT = 'peak-ledger-export-encrypted'

/**
 * 判断导出文件内容是否为口令加密信封（只检查格式头，不做解密）。
 * 历史明文导出文件返回 false，可直接导入。
 */
export function isEncryptedExportFile(raw: string): boolean {
  try {
    const parsed: unknown = JSON.parse(raw)
    return (
      typeof parsed === 'object' &&
      parsed !== null &&
      (parsed as { format?: unknown }).format === EXPORT_ENVELOPE_FORMAT
    )
  } catch {
    return false
  }
}

/** 全量导出：需新鲜令牌，口令经请求体传入（不进 URL），服务端返回口令加密的信封文件流。 */
export async function exportLedger(passphrase: string): Promise<{ blob: Blob; filename: string }> {
  const response = await http.post(
    '/ledger/privacy/export',
    { passphrase },
    { responseType: 'blob', timeout: 60000 },
  )
  return {
    blob: response.data as Blob,
    filename: parseFilename(response.headers['content-disposition']) ?? '家庭资产账本导出.json',
  }
}

export type LedgerImportMode = 'replace' | 'merge'

export interface LedgerImportResult {
  mode: LedgerImportMode
  items: number
  members: number
  snapshots: number
  valuations: number
  cash_flows: number
  cashflow_items: number
  cashflow_entries: number
  insurance_policies?: number
  cashflow_auto_records?: number
  portfolio_assets?: number
  trades?: number
  cash_accounts?: number
  cash_adjustments?: number
  share_adjustments?: number
}

/**
 * 从导出的 JSON 文件文本恢复账本：需新鲜令牌，服务端重新加密后写入。
 * 加密信封文件需携带导出时设置的口令；口令放请求体（payload 内嵌文件内容），
 * 避免经 URL/访问日志泄露。覆盖模式会清空导出范围内的现有数据（含投资组合
 * 资产、交易、期初现金、现金调整与全部历史快照）。
 */
export async function importLedger(
  raw: string,
  passphrase: string,
  mode: LedgerImportMode = 'replace',
): Promise<LedgerImportResult> {
  let payload: unknown
  try {
    payload = JSON.parse(raw)
  } catch {
    throw { response: { status: 400, data: { message: '导入文件不是有效的 JSON 文件' } } }
  }
  const { data } = await http.post<ApiResponse<LedgerImportResult>>(
    '/ledger/privacy/import',
    { passphrase, payload },
    { params: { mode }, timeout: 60000 },
  )
  return data.data as LedgerImportResult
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

/** 取保存类错误消息：409 统一提示并发修改冲突，其余回退业务文案。 */
export function mutationErrorMessage(
  error: unknown,
  fallback = '保存失败，请稍后重试',
  conflict = '该条目已在其他窗口被修改，请关闭后重新打开再编辑',
): string {
  const status = (error as { response?: { status?: number } })?.response?.status
  return status === 409 ? conflict : errorMessage(error, fallback)
}
