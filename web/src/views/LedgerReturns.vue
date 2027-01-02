<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChevronDown, Download, List, Plus, RefreshCw, TrendingUp } from 'lucide-vue-next'
import AssetDialog from '../components/ledger/AssetDialog.vue'
import CashAdjustmentDialog from '../components/ledger/CashAdjustmentDialog.vue'
import DividendReinvestmentDialog from '../components/ledger/DividendReinvestmentDialog.vue'
import ChartFullscreenButton from '../components/ledger/ChartFullscreenButton.vue'
import CashFlowDialog from '../components/ledger/CashFlowDialog.vue'
import CashOpeningDialog from '../components/ledger/CashOpeningDialog.vue'
import LedgerConfirmDialog from '../components/ledger/LedgerConfirmDialog.vue'
import HoldingsComposition from '../components/ledger/HoldingsComposition.vue'
import MemberScopePills from '../components/ledger/MemberScopePills.vue'
import PositionTradesDrawer from '../components/ledger/PositionTradesDrawer.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import ReturnsChart from '../components/ledger/ReturnsChart.vue'
import ReturnsRecordList from '../components/ledger/ReturnsRecordList.vue'
import ReturnsSummary from '../components/ledger/ReturnsSummary.vue'
import ShareAdjustmentDialog from '../components/ledger/ShareAdjustmentDialog.vue'
import TradeDialog from '../components/ledger/TradeDialog.vue'
import TradeEditDialog from '../components/ledger/TradeEditDialog.vue'
import ValuationDialog from '../components/ledger/ValuationDialog.vue'
import {
  createAsset,
  createCashAdjustment,
  createCashFlow,
  createDividendReinvestment,
  createMember,
  createShareAdjustment,
  createTrade,
  deleteCashAdjustment,
  deleteCashFlow,
  deleteShareAdjustment,
  deleteTrade,
  deleteValuation,
  errorMessage,
  getCashAccount,
  getMarketStatus,
  getReturns,
  listAssets,
  listCashAdjustments,
  listCashFlows,
  listShareAdjustments,
  listTrades,
  listValuations,
  refreshMarketQuotes,
  setCashAccount,
  updateAsset,
  updateTrade,
  upsertValuation,
  type AdjustReason,
  type AssetKind,
  type CashAccount,
  type CashAdjustmentInput,
  type CashFlowInput,
  type DividendReinvestmentInput,
  type LedgerCashAdjustment,
  type LedgerCashFlow,
  type LedgerReturns,
  type LedgerShareAdjustment,
  type LedgerTrade,
  type LedgerValuation,
  type ShareAdjustmentInput,
  type MarketStatus,
  type PortfolioAsset,
  type PortfolioAssetInput,
  type ReturnsPosition,
  type TradeInput,
  type TradeUpdateInput,
} from '../api/ledger'
import { useChartFullscreen } from '../composables/useChartFullscreen'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { todayISODate } from '../utils/returns'
import { composeReturnsImage } from '../utils/returnsImage'
import { saveChartImage } from '../utils/chartDownload'

const { meta, accepting, error: metaError, consentRequired, load, accept, visibleMembers, loadMembers } = useLedgerMeta()
const { hidden } = useLedgerPrivacy()

const view = ref<LedgerReturns | null>(null)
const assets = ref<PortfolioAsset[]>([])
const trades = ref<LedgerTrade[]>([])
const flows = ref<LedgerCashFlow[]>([])
const adjustments = ref<LedgerCashAdjustment[]>([])
const shareAdjustments = ref<LedgerShareAdjustment[]>([])
const valuations = ref<LedgerValuation[]>([])
const cash = ref<CashAccount | null>(null)
const status = ref<MarketStatus | null>(null)

const loading = ref(true)
const error = ref('')
const menuOpen = ref(false)
const refreshing = ref(false)

const tradeOpen = ref(false)
const editTrade = ref<LedgerTrade | null>(null)
const flowOpen = ref(false)
const assetOpen = ref(false)
const openingOpen = ref(false)
const cashAdjustOpen = ref(false)
const reinvestOpen = ref(false)
const shareAdjustOpen = ref(false)
const calibrationOpen = ref(false)
const listOpen = ref(false)
const selectedSymbol = ref('')
const selectedMember = ref('')
const selectedPosition = ref<ReturnsPosition | null>(null)

const saving = ref(false)
const dialogError = ref('')

const removeTarget = ref<{
  type: 'trade' | 'flow' | 'adjustment' | 'shareAdjustment' | 'valuation'
  id: number
  label: string
} | null>(null)
const removing = ref(false)
const removeError = ref('')

const exporting = ref(false)
const chartRef = ref<InstanceType<typeof ReturnsChart> | null>(null)
const { fullscreen: chartFullscreen, toggleFullscreen: toggleChartFullscreen } = useChartFullscreen()

const consentGate = computed(() => !!meta.value && consentRequired.value)
const hasData = computed(() => (view.value?.series.length ?? 0) > 0)
const hasOpening = computed(() => !!cash.value?.opening_date)
const pendingTrades = computed(() => view.value?.pending_trades ?? 0)
const missingDates = computed(() => view.value?.missing_dates ?? [])
const missingDateCount = computed(
  () => view.value?.missing_date_count ?? missingDates.value.length,
)
const missingRangeText = computed(() => {
  if (!missingDateCount.value) return ''
  const ranges = view.value?.missing_ranges ?? []
  if (!ranges.length) return `历史行情缺失 ${missingDateCount.value} 个交易日，缺失区间按成交价估算`
  const first = ranges[0]
  const span = first.start === first.end ? first.start : `${first.start} ~ ${first.end}`
  const extra = ranges.length > 1 ? ` 等 ${ranges.length} 段` : ''
  return `历史行情缺失 ${missingDateCount.value} 个交易日（${span}${extra}），缺失区间按成交价估算`
})
const assetOptions = computed(() => view.value?.asset_series ?? [])
// 归属成员下拉覆盖三类来源：家庭组内可见成员、历史记录中的归属快照、以及「我」。
// 这样即使某成员暂未记过交易，也能选择后看到其空口径页面。
const memberOptions = computed(() => {
  const options = new Map<string, string>()
  const add = (id: number | null | undefined, name: string | undefined) => {
    const key = id == null ? '0' : String(id)
    if (!options.has(key)) options.set(key, name || '我')
  }
  for (const member of visibleMembers.value) add(member.id, member.name)
  for (const item of trades.value) add(item.member_id, item.member_name)
  for (const item of flows.value) add(item.member_id, item.member_name)
  for (const item of adjustments.value) add(item.member_id, item.member_name)
  add(null, '我')
  return [...options.entries()].map(([key, label]) => ({ key, label }))
})
const returnsMemberOptions = computed(() => [
  { key: '', label: '全部', testId: 'returns-member-all' },
  ...memberOptions.value.map((item) => ({ key: item.key, label: item.label, testId: `returns-member-${item.key}` })),
])
const selectedMemberLabel = computed(
  () => memberOptions.value.find((item) => item.key === selectedMember.value)?.label ?? '',
)
// 记录明细与收益口径保持一致：选择成员后，期初现金与组合级手工校准不参与成员口径。
const scopedTrades = computed(() => filterByMember(trades.value))
const scopedFlows = computed(() => filterByMember(flows.value))
const scopedAdjustments = computed(() => filterByMember(adjustments.value))
// 份额合并/拆分作用于该标的全部持有份额，不按成员拆分，因此不受成员筛选影响。
const scopedShareAdjustments = computed(() => shareAdjustments.value)
const scopedValuations = computed(() => (selectedMember.value ? [] : valuations.value))

function filterByMember<T extends { member_id: number | null }>(items: T[]): T[] {
  if (!selectedMember.value) return items
  const id = Number(selectedMember.value)
  return items.filter((item) => (id === 0 ? item.member_id == null : item.member_id === id))
}
const positionSymbolCount = computed(
  () => new Set((view.value?.positions ?? []).map((item) => item.symbol)).size,
)
const visiblePositions = computed(() => {
  const items = view.value?.positions ?? []
  return selectedSymbol.value ? items.filter((item) => item.symbol === selectedSymbol.value) : items
})
const positionsEmptyText = computed(() =>
  selectedSymbol.value || selectedMember.value ? '当前筛选范围内没有持仓。' : '',
)
// 持仓行按「标的 × 归属成员」聚合，交易明细同样按这两个维度过滤。
const selectedPositionTrades = computed(() => {
  const position = selectedPosition.value
  if (!position) return []
  return scopedTrades.value.filter(
    (trade) =>
      trade.asset_id === position.asset_id &&
      (trade.member_id ?? null) === (position.member_id ?? null),
  )
})
// 现金调整按资产代码（无 asset_id）与归属成员匹配；份额调整作用于整个标的、不区分成员。
const selectedPositionAdjustments = computed(() => {
  const position = selectedPosition.value
  if (!position) return []
  const symbol = position.symbol.toUpperCase()
  return scopedAdjustments.value.filter(
    (item) =>
      item.symbol.toUpperCase() === symbol &&
      (item.member_id ?? null) === (position.member_id ?? null),
  )
})
const selectedPositionShareAdjustments = computed(() => {
  const position = selectedPosition.value
  if (!position) return []
  const symbol = position.symbol.toUpperCase()
  return shareAdjustments.value.filter((item) => item.symbol.toUpperCase() === symbol)
})
const selectedAsset = computed(
  () => assetOptions.value.find((item) => item.symbol === selectedSymbol.value) ?? null,
)
const summaryMetrics = computed(() => {
  const current = view.value
  if (!current) return null
  const asset = selectedAsset.value
  if (!asset) {
    return {
      assetCents: current.asset_cents,
      cumulativeReturnCents: current.cumulative_return_cents,
      mwr: current.mwr,
      twr: current.twr,
      annualized: current.annualized,
    }
  }
  return {
    assetCents: asset.value_cents,
    cumulativeReturnCents: asset.cumulative_return_cents,
    mwr: asset.mwr,
    twr: asset.twr,
    annualized: asset.annualized,
  }
})
const chartSeries = computed(() => selectedAsset.value?.series ?? view.value?.series ?? [])
const chartFlows = computed(() => (selectedAsset.value ? [] : (view.value?.flows ?? [])))
const chartScopeLabel = computed(() => {
  const scope = selectedAsset.value
    ? `${selectedAsset.value.name || selectedAsset.value.symbol} 累计收益`
    : '全部资产累计收益'
  return selectedMember.value ? `${selectedMemberLabel.value} · ${scope}` : scope
})
const removeMessage = computed(() =>
  removeTarget.value
    ? `删除「${removeTarget.value.label}」后，相关持仓、市值与收益会立即重算，且无法恢复。`
    : '',
)

onMounted(bootstrap)

async function bootstrap() {
  loading.value = true
  await load()
  if (metaError.value) error.value = metaError.value
  if (consentRequired.value) {
    loading.value = false
    return
  }
  await loadAll()
}

const memberParams = () =>
  selectedMember.value === '' ? {} : { member_id: Number(selectedMember.value) }

async function loadAll() {
  loading.value = true
  error.value = ''
  try {
    const [returns, assetList, tradeList, flowList, adjustList, shareAdjustList, valuationList, cashAccount, marketStatus] =
      await Promise.all([
        getReturns(memberParams()),
        listAssets(),
        listTrades(),
        listCashFlows(),
        listCashAdjustments(),
        listShareAdjustments(),
        listValuations(),
        getCashAccount(),
        getMarketStatus(),
      ])
    view.value = returns
    if (selectedSymbol.value && !(returns.asset_series ?? []).some((item) => item.symbol === selectedSymbol.value)) {
      selectedSymbol.value = ''
    }
    assets.value = assetList
    trades.value = tradeList
    flows.value = flowList
    adjustments.value = adjustList
    shareAdjustments.value = shareAdjustList
    valuations.value = valuationList
    cash.value = cashAccount
    status.value = marketStatus
    if (selectedMember.value && !memberOptions.value.some((item) => item.key === selectedMember.value)) {
      selectedMember.value = ''
    }
  } catch (err) {
    error.value = errorMessage(err, '加载收益数据失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

async function reloadReturns() {
  try {
    const returns = await getReturns(memberParams())
    view.value = returns
    if (selectedSymbol.value && !returns.asset_series.some((item) => item.symbol === selectedSymbol.value)) {
      selectedSymbol.value = ''
    }
  } catch (err) {
    error.value = errorMessage(err, '加载收益数据失败，请稍后重试')
  }
}

watch(selectedMember, () => {
  selectedPosition.value = null
  void reloadReturns()
})

async function handleAccept() {
  const ok = await accept()
  if (ok) await loadAll()
}

function onMenuKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') menuOpen.value = false
}

watch(menuOpen, (open) => {
  if (open) document.addEventListener('keydown', onMenuKeydown)
  else document.removeEventListener('keydown', onMenuKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onMenuKeydown)
})

function openMenu(next: 'trade' | 'flow' | 'asset' | 'opening' | 'cashAdjust' | 'reinvest' | 'shareAdjust' | 'calibration') {
  menuOpen.value = false
  dialogError.value = ''
  if (next === 'trade') tradeOpen.value = true
  if (next === 'flow') flowOpen.value = true
  if (next === 'asset') assetOpen.value = true
  if (next === 'opening') openingOpen.value = true
  if (next === 'cashAdjust') cashAdjustOpen.value = true
  if (next === 'reinvest') reinvestOpen.value = true
  if (next === 'shareAdjust') shareAdjustOpen.value = true
  if (next === 'calibration') calibrationOpen.value = true
}

async function run(action: () => Promise<unknown>, fallback: string) {
  saving.value = true
  dialogError.value = ''
  try {
    await action()
    await loadAll()
    return true
  } catch (err) {
    dialogError.value = errorMessage(err, fallback)
    return false
  } finally {
    saving.value = false
  }
}

async function submitTrade(input: TradeInput) {
  const ok = await run(() => createTrade(input), '保存交易失败，请稍后重试')
  if (ok) tradeOpen.value = false
}

function openEditTrade(id: number) {
  const row = trades.value.find((item) => item.id === id)
  if (!row) return
  dialogError.value = ''
  editTrade.value = row
}

function closeEditTrade() {
  editTrade.value = null
  dialogError.value = ''
}

async function submitTradeEdit(payload: { id: number; input: TradeUpdateInput }) {
  const ok = await run(() => updateTrade(payload.id, payload.input), '保存修改失败，请稍后重试')
  if (ok) editTrade.value = null
}

// 记一笔时可直接新增成员，随后刷新列表供选择（与添加资产的成员入口一致）。
async function createEntryMember(name: string) {
  dialogError.value = ''
  try {
    await createMember(name)
    await loadMembers()
  } catch (err) {
    dialogError.value = errorMessage(err, '添加成员失败，请稍后重试')
  }
}

async function submitFlow(input: CashFlowInput) {
  const ok = await run(() => createCashFlow(input), '保存资金流水失败，请稍后重试')
  if (ok) flowOpen.value = false
}

async function submitAsset(input: PortfolioAssetInput) {
  const ok = await run(() => createAsset(input), '添加资产失败，请稍后重试')
  if (ok) assetOpen.value = false
}

async function archiveAsset(id: number) {
  await run(() => updateAsset(id, { archived: true }), '归档资产失败，请稍后重试')
}

async function updateAssetKind(id: number, kind: AssetKind) {
  await run(() => updateAsset(id, { kind }), '修改资产类别失败，请稍后重试')
}

async function submitOpening(input: CashAccount) {
  const ok = await run(() => setCashAccount(input), '保存期初现金失败，请稍后重试')
  if (ok) openingOpen.value = false
}

async function submitCashAdjustment(input: CashAdjustmentInput) {
  const ok = await run(() => createCashAdjustment(input), '保存分红/费用失败，请稍后重试')
  if (ok) cashAdjustOpen.value = false
}

async function submitDividendReinvestment(input: DividendReinvestmentInput) {
  const ok = await run(() => createDividendReinvestment(input), '保存红利再投资失败，请稍后重试')
  if (ok) reinvestOpen.value = false
}

async function submitShareAdjustment(input: ShareAdjustmentInput) {
  const ok = await run(() => createShareAdjustment(input), '保存份额调整失败，请稍后重试')
  if (ok) shareAdjustOpen.value = false
}

async function submitCalibration(input: { value_date: string; value_cents: number; reason: AdjustReason }) {
  const ok = await run(() => upsertValuation(input), '保存校准失败，请稍后重试')
  if (ok) calibrationOpen.value = false
}

function askRemoveTrade(id: number) {
  const row = trades.value.find((item) => item.id === id)
  if (!row) return
  removeError.value = ''
  removeTarget.value = {
    type: 'trade',
    id,
    label: `${row.trade_date} ${row.symbol} ${row.direction === 'buy' ? '买入' : '卖出'}`,
  }
}

function askRemoveFlow(id: number) {
  const row = flows.value.find((item) => item.id === id)
  if (!row) return
  removeError.value = ''
  removeTarget.value = {
    type: 'flow',
    id,
    label: `${row.flow_date} 的${row.direction === 'in' ? '资金投入' : '资金转出'}`,
  }
}

function askRemoveAdjustment(id: number) {
  const row = adjustments.value.find((item) => item.id === id)
  if (!row) return
  removeError.value = ''
  removeTarget.value = { type: 'adjustment', id, label: `${row.adjust_date} 的现金调整` }
}

function askRemoveShareAdjustment(id: number) {
  const row = shareAdjustments.value.find((item) => item.id === id)
  if (!row) return
  removeError.value = ''
  const label = row.kind === 'merge' ? '份额合并' : '份额拆分'
  removeTarget.value = { type: 'shareAdjustment', id, label: `${row.adjust_date} ${row.symbol} 的${label}` }
}

function askRemoveValuation(id: number) {
  const row = valuations.value.find((item) => item.id === id)
  if (!row) return
  removeError.value = ''
  removeTarget.value = { type: 'valuation', id, label: `${row.value_date} 的手工校准` }
}

async function confirmRemove() {
  const target = removeTarget.value
  if (!target) return
  removing.value = true
  removeError.value = ''
  try {
    if (target.type === 'trade') await deleteTrade(target.id)
    else if (target.type === 'flow') await deleteCashFlow(target.id)
    else if (target.type === 'adjustment') await deleteCashAdjustment(target.id)
    else if (target.type === 'shareAdjustment') await deleteShareAdjustment(target.id)
    else await deleteValuation(target.id)
    removeTarget.value = null
    await loadAll()
  } catch (err) {
    removeError.value = errorMessage(err, '删除失败，请稍后重试')
  } finally {
    removing.value = false
  }
}

async function refreshQuotes() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await refreshMarketQuotes()
    await loadAll()
  } catch (err) {
    error.value = errorMessage(err, '行情刷新失败，请稍后重试')
  } finally {
    refreshing.value = false
  }
}

async function handleDownload() {
  if (!chartRef.value || exporting.value || !hasData.value) return
  const summary = summaryMetrics.value
  if (!summary) return
  exporting.value = true
  try {
    const failure = await saveChartImage({
      chart: chartRef.value,
      filename: `收益记录-${todayISODate()}.png`,
      logLabel: '导出收益图失败',
      beforeWatermark: (dataUrl) =>
        composeReturnsImage(dataUrl, {
          assetCents: summary.assetCents,
          cumulativeReturnCents: summary.cumulativeReturnCents,
          mwr: summary.mwr,
          twr: summary.twr,
          annualized: summary.annualized,
          hidden: hidden.value,
          scopeLabel: chartScopeLabel.value,
        }),
    })
    if (failure) error.value = failure
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-ledger-canvas">
    <div class="ledger-page">
      <header class="flex flex-wrap items-end justify-between gap-4">
        <div>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <h1 class="text-2xl font-semibold tracking-tight text-ink">投资收益</h1>
            <MemberScopePills
              :options="returnsMemberOptions"
              :active="selectedMember"
              aria-label="按归属成员筛选收益"
              test-id="returns-member-filter"
              class="flex-wrap"
              @select="selectedMember = $event"
            />
          </div>
          <p class="mt-1.5 text-sm text-ink-soft">记交易与资金，行情、市值与收益自动核算。</p>
        </div>
        <div class="relative flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2.5 text-sm font-semibold text-white shadow-md shadow-slate-500/20 transition-colors hover:bg-ledger-ink-dark cursor-pointer"
            aria-haspopup="menu"
            :aria-expanded="menuOpen"
            data-test="open-entry-menu"
            @click="menuOpen = !menuOpen"
          >
            <Plus class="h-4 w-4" />
            记一笔
            <ChevronDown class="h-3.5 w-3.5" />
          </button>
          <div v-if="menuOpen" class="fixed inset-0 z-40" data-test="entry-menu-backdrop" @click="menuOpen = false" />
          <div
            v-if="menuOpen"
            class="absolute right-0 top-full z-50 mt-2 w-48 overflow-hidden rounded-2xl border border-slate-100 bg-white shadow-xl"
            role="menu"
            data-test="entry-menu"
          >
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-trade" @click="openMenu('trade')">
              <TrendingUp class="h-4 w-4 text-ink-faint" /> 交易（买入/卖出）
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-cashflow" @click="openMenu('flow')">
              <List class="h-4 w-4 text-ink-faint" /> 资金进出
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-asset" @click="openMenu('asset')">
              <Plus class="h-4 w-4 text-ink-faint" /> 资产库
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-opening" @click="openMenu('opening')">
              <List class="h-4 w-4 text-ink-faint" /> {{ hasOpening ? '修正期初现金' : '设置期初现金' }}
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-cash-adjust" @click="openMenu('cashAdjust')">
              <List class="h-4 w-4 text-ink-faint" /> 分红 / 票息 / 费用
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-reinvest" @click="openMenu('reinvest')">
              <List class="h-4 w-4 text-ink-faint" /> 红利再投资
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-share-adjust" @click="openMenu('shareAdjust')">
              <List class="h-4 w-4 text-ink-faint" /> 份额合并 / 拆分
            </button>
            <button type="button" role="menuitem" class="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-ink hover:bg-slate-50 cursor-pointer" data-test="open-calibration" @click="openMenu('calibration')">
              <List class="h-4 w-4 text-ink-faint" /> 手工校准市值
            </button>
          </div>
          <button
            type="button"
            class="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-ledger-ink text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-slate-300 cursor-pointer"
            :disabled="exporting || !hasData"
            :aria-label="exporting ? '正在生成图片' : '下载收益图'"
            data-test="download-returns"
            @click="handleDownload"
          >
            <Download class="h-4 w-4" />
          </button>
        </div>
      </header>

      <div v-if="status" class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-ink-soft" data-test="returns-status">
        <span>
          行情更新至
          <strong class="font-medium text-ink">{{ status.last_quote_date || '暂无' }}</strong>
          <span class="text-ink-faint">（{{ status.provider }} · 覆盖 {{ status.coverage_percent.toFixed(0) }}%）</span>
        </span>
        <span v-if="pendingTrades" class="text-amber-600">{{ pendingTrades }} 笔待确认净值</span>
        <span v-if="missingDateCount" class="text-amber-600" data-test="returns-missing">
          {{ missingRangeText }}
        </span>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-ink-soft transition-colors hover:bg-white hover:text-ink disabled:opacity-50 cursor-pointer"
          :disabled="refreshing"
          data-test="returns-refresh"
          @click="refreshQuotes"
        >
          <RefreshCw class="h-3.5 w-3.5" :class="refreshing ? 'animate-spin' : ''" />
          {{ refreshing ? '更新中…' : '刷新行情' }}
        </button>
      </div>

      <p v-if="error" class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up" data-test="returns-error">
        {{ error }}
      </p>

      <div
        v-if="consentGate"
        class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-ledger-ink/15 bg-white px-5 py-4"
        data-test="returns-consent-banner"
      >
        <div>
          <p class="text-sm font-medium text-ink">记账前需要你单独同意敏感个人信息处理告知</p>
          <p class="mt-0.5 text-xs text-ink-faint">交易、持仓与现金流水同样加密存储，仅你本人可见。</p>
        </div>
        <button
          type="button"
          class="rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark cursor-pointer"
          @click="handleAccept"
        >
          阅读并同意
        </button>
      </div>

      <div v-if="loading" class="mt-6 space-y-4" data-test="returns-skeleton">
        <div class="h-56 animate-pulse rounded-2xl bg-ledger-mist/70" />
        <div class="h-[460px] animate-pulse rounded-2xl bg-white" />
      </div>

      <div v-else-if="view" class="mt-6 space-y-4">
        <ReturnsSummary
          v-if="summaryMetrics"
          :asset-cents="summaryMetrics.assetCents"
          :cumulative-return-cents="summaryMetrics.cumulativeReturnCents"
          :mwr="summaryMetrics.mwr"
          :twr="summaryMetrics.twr"
          :annualized="summaryMetrics.annualized"
          :hidden="hidden"
          :fx-rate-date="view.fx_rate_date ?? ''"
        />

        <section
          class="bg-white p-5"
          :class="
            chartFullscreen
              ? 'fixed inset-0 z-[80] flex flex-col overflow-hidden p-5 sm:p-6'
              : 'rounded-2xl border border-slate-200/70 shadow-[0_1px_2px_rgba(15,23,42,0.04)]'
          "
          :role="chartFullscreen ? 'dialog' : undefined"
          :aria-modal="chartFullscreen ? 'true' : undefined"
          :aria-label="chartFullscreen ? '累计收益图全屏' : undefined"
          :data-fullscreen="chartFullscreen ? 'true' : 'false'"
          data-test="returns-chart-card"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex flex-wrap items-center gap-4 text-xs text-ink-soft">
              <span class="inline-flex items-center gap-1.5">
                <span class="h-0.5 w-4 rounded-full bg-[#2E7BE6]" />
                {{ selectedMemberLabel ? `${selectedMemberLabel} · ` : '' }}{{ selectedAsset ? '资产累计收益' : '累计收益' }}
              </span>
              <template v-if="!selectedAsset">
                <span class="inline-flex items-center gap-1.5" data-test="returns-flow-legend">
                  <span class="h-2 w-2 rounded-full bg-[#D95C4A]" />
                  资金投入
                </span>
                <span class="inline-flex items-center gap-1.5">
                  <span class="h-2 w-2 rounded-full bg-[#3E9E7E]" />
                  资金转出
                </span>
              </template>
            </div>
            <div class="flex flex-wrap items-center gap-3 text-xs text-ink-soft">
              <label v-if="assetOptions.length" class="inline-flex items-center gap-1.5">
                <span class="text-ink-faint">展示</span>
                <select
                  v-model="selectedSymbol"
                  class="ledger-select-sm"
                  aria-label="选择收益曲线范围"
                  data-test="returns-asset-filter"
                >
                  <option value="">全部资产</option>
                  <option v-for="item in assetOptions" :key="item.symbol" :value="item.symbol">
                    {{ item.name || item.symbol }}
                  </option>
                </select>
              </label>
              <ChartFullscreenButton
                v-if="hasData"
                :active="chartFullscreen"
                label="累计收益图"
                test-id="returns-chart-fullscreen"
                @toggle="toggleChartFullscreen"
              />
              <button
                type="button"
                class="inline-flex items-center gap-1.5 rounded-xl bg-ledger-invest px-3.5 py-2 text-xs font-semibold text-white shadow-md shadow-slate-500/20 transition-colors hover:bg-[#8F87C4] cursor-pointer"
                data-test="open-records"
                @click="listOpen = true"
              >
                <List class="h-3.5 w-3.5" />
                管理记录
              </button>
            </div>
          </div>

          <ReturnsChart
            v-if="hasData"
            ref="chartRef"
            :series="chartSeries"
            :flows="chartFlows"
            :hidden="hidden"
            :fullscreen="chartFullscreen"
          />

          <div v-else class="flex flex-col items-center px-6 py-16 text-center" data-test="returns-empty">
            <p class="text-sm font-medium text-ink">还没有收益曲线</p>
            <p class="mt-2 max-w-lg text-xs leading-relaxed text-ink-soft">
              三步开始：添加资产 → 记一笔资金投入 → 记录买入交易，系统会按每日行情自动计算市值与收益。
            </p>
            <ul class="mt-4 space-y-1 text-xs text-ink-faint">
              <li>{{ assets.length ? '✓' : '①' }} 添加资产</li>
              <li>{{ trades.length ? '✓' : '②' }} 记录交易</li>
              <li>{{ hasOpening ? '✓' : '③' }} 设置期初现金（可选）</li>
            </ul>
            <div class="mt-5 flex flex-wrap justify-center gap-2">
              <button
                type="button"
                class="rounded-xl bg-ledger-ink px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark cursor-pointer"
                data-test="empty-add-flow"
                @click="openMenu('flow')"
              >
                记一笔资金投入
              </button>
              <button
                type="button"
                class="rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-sm text-ink transition-colors hover:border-ledger-ink cursor-pointer"
                data-test="empty-add-trade"
                @click="openMenu('trade')"
              >
                记录买入交易
              </button>
            </div>
          </div>
        </section>

        <HoldingsComposition
          :positions="visiblePositions"
          :assets="assets"
          :cash-cents="view.cash_cents"
          :hidden="hidden"
          :empty-text="positionsEmptyText"
          @select="selectedPosition = $event"
        />

        <footer class="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-slate-200/70 bg-white px-5 py-3.5">
          <p class="text-xs text-ink-soft" data-test="returns-stats">
            {{ view.days }} 天，{{ view.record_count }} 笔交易
            <span v-if="view.flow_count" class="text-ink-faint">· {{ view.flow_count }} 笔资金流水</span>
            <span v-if="positionSymbolCount" class="text-ink-faint">· 持有 {{ positionSymbolCount }} 个标的</span>
          </p>
          <p class="text-xs text-ink-faint">Peak 家庭账本 · 投资实证</p>
        </footer>
      </div>
    </div>

    <TradeDialog
      :open="tradeOpen"
      :assets="assets"
      :trades="trades"
      :members="visibleMembers"
      :saving="saving"
      :error="dialogError"
      @close="tradeOpen = false"
      @submit="submitTrade"
      @create-member="createEntryMember"
      @need-asset="tradeOpen = false; assetOpen = true"
    />
    <TradeEditDialog
      :open="!!editTrade"
      :trade="editTrade"
      :saving="saving"
      :error="dialogError"
      @close="closeEditTrade"
      @submit="submitTradeEdit"
    />
    <CashFlowDialog
      :open="flowOpen"
      :members="visibleMembers"
      :saving="saving"
      :error="dialogError"
      @close="flowOpen = false"
      @submit="submitFlow"
      @create-member="createEntryMember"
    />
    <AssetDialog
      :open="assetOpen"
      :assets="assets"
      :saving="saving"
      :error="dialogError"
      @close="assetOpen = false"
      @submit="submitAsset"
      @archive="archiveAsset"
      @update-kind="updateAssetKind"
    />
    <CashOpeningDialog
      :open="openingOpen"
      :saving="saving"
      :error="dialogError"
      :current="cash"
      @close="openingOpen = false"
      @submit="submitOpening"
    />
    <CashAdjustmentDialog
      :open="cashAdjustOpen"
      :assets="assets"
      :members="visibleMembers"
      :saving="saving"
      :error="dialogError"
      @close="cashAdjustOpen = false"
      @submit="submitCashAdjustment"
      @create-member="createEntryMember"
    />
    <DividendReinvestmentDialog
      :open="reinvestOpen"
      :assets="assets"
      :members="visibleMembers"
      :saving="saving"
      :error="dialogError"
      @close="reinvestOpen = false"
      @submit="submitDividendReinvestment"
      @create-member="createEntryMember"
    />
    <ShareAdjustmentDialog
      :open="shareAdjustOpen"
      :assets="assets"
      :saving="saving"
      :error="dialogError"
      @close="shareAdjustOpen = false"
      @submit="submitShareAdjustment"
    />
    <ValuationDialog
      :open="calibrationOpen"
      :saving="saving"
      :error="dialogError"
      :existing-dates="valuations.map((item) => item.value_date)"
      @close="calibrationOpen = false"
      @submit="submitCalibration"
    />
    <ReturnsRecordList
      :open="listOpen"
      :trades="scopedTrades"
      :flows="scopedFlows"
      :adjustments="scopedAdjustments"
      :share-adjustments="scopedShareAdjustments"
      :valuations="scopedValuations"
      :hidden="hidden"
      :loading="loading"
      :scope-label="selectedMemberLabel"
      @close="listOpen = false"
      @delete-trade="askRemoveTrade"
      @edit-trade="openEditTrade"
      @delete-cashflow="askRemoveFlow"
      @delete-adjustment="askRemoveAdjustment"
      @delete-share-adjustment="askRemoveShareAdjustment"
      @delete-valuation="askRemoveValuation"
    />
    <PositionTradesDrawer
      :open="!!selectedPosition"
      :position="selectedPosition"
      :trades="selectedPositionTrades"
      :adjustments="selectedPositionAdjustments"
      :share-adjustments="selectedPositionShareAdjustments"
      :hidden="hidden"
      @close="selectedPosition = null"
    />
    <LedgerConfirmDialog
      v-if="removeTarget"
      title="删除这条记录？"
      :message="removeMessage"
      confirm-text="确认删除"
      danger
      :busy="removing"
      :error="removeError"
      @close="removeTarget = null"
      @confirm="confirmRemove"
    />
    <PrivacyConsentDialog
      :open="consentGate"
      :version="meta?.consent_policy_version ?? ''"
      :saving="accepting"
      :error="metaError"
      @accept="handleAccept"
    />
  </div>
</template>
