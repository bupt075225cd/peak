<script setup lang="ts">
import { computed, ref } from 'vue'
import { X } from 'lucide-vue-next'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { formatCents, MONEY_MASK } from '../../utils/money'
import { formatScaled, shareUnit } from '../../utils/returns'
import type {
  LedgerCashAdjustment,
  LedgerShareAdjustment,
  LedgerTrade,
  ReturnsPosition,
} from '../../api/ledger'

const props = withDefaults(
  defineProps<{
    open: boolean
    position: ReturnsPosition | null
    trades: LedgerTrade[]
    /** 已按当前标的与归属成员过滤的现金调整（分红/票息/费用/税/其他）。 */
    adjustments?: LedgerCashAdjustment[]
    /** 已按当前标的过滤的份额合并/拆分。 */
    shareAdjustments?: LedgerShareAdjustment[]
    hidden: boolean
  }>(),
  {
    adjustments: () => [],
    shareAdjustments: () => [],
  },
)

const emit = defineEmits<{
  (e: 'close'): void
}>()

type TimelineKind = 'trade' | 'adjustment' | 'shareAdjustment'

interface TimelineItem {
  key: string
  date: string
  kind: TimelineKind
  sortRank: number
  id: number
  badge: string
  badgeClass: string
  detail: string
  amount: string
  pending: boolean
  note: string
}

const CASH_LABEL: Record<string, string> = {
  dividend: '现金分红',
  coupon: '债券票息',
  other: '其他',
}

const isFeeKind = (kind: string) => kind === 'fee' || kind === 'tax'

const memberLabel = computed(() => props.position?.member_name || '我')
const unit = computed(() => (props.position ? shareUnit(props.position.kind) : '份'))
const money = (cents: number) => (props.hidden ? MONEY_MASK : formatCents(cents))
const scaled = (value: number) => (props.hidden ? MONEY_MASK : formatScaled(value))

// 费用（交易费用 + 费用/税费调整）只汇总展示，不进入时间线。
const feeTotalCents = computed(() => {
  let total = 0
  for (const trade of props.trades) total += trade.fee_cny_cents ?? trade.fee_cents
  for (const adjustment of props.adjustments) {
    if (isFeeKind(adjustment.kind)) total += adjustment.amount_cny_cents ?? adjustment.amount_cents
  }
  return total
})

const timeline = computed<TimelineItem[]>(() => {
  const items: TimelineItem[] = []
  for (const row of props.trades) {
    items.push({
      key: `trade-${row.id}`,
      date: row.trade_date,
      kind: 'trade',
      sortRank: 3,
      id: row.id,
      badge: row.direction === 'buy' ? '买入' : '卖出',
      badgeClass:
        row.direction === 'buy' ? 'bg-red-50 text-ledger-up' : 'bg-emerald-50 text-ledger-down',
      detail: `${scaled(row.shares_scaled)} ${unit.value}${row.price_scaled ? ` @ ${scaled(row.price_cny_scaled ?? row.price_scaled)} 元` : ''}`,
      amount: `${money(row.amount_cny_cents ?? row.amount_cents)} 元`,
      pending: row.status === 'pending_nav',
      note: row.note,
    })
  }
  for (const row of props.adjustments) {
    if (isFeeKind(row.kind)) continue
    items.push({
      key: `adjust-${row.id}`,
      date: row.adjust_date,
      kind: 'adjustment',
      sortRank: 2,
      id: row.id,
      badge: CASH_LABEL[row.kind] ?? row.kind,
      badgeClass: 'bg-emerald-50 text-emerald-700',
      detail: '',
      amount: `${money(row.amount_cny_cents ?? row.amount_cents)} 元`,
      pending: false,
      note: row.note,
    })
  }
  for (const row of props.shareAdjustments) {
    items.push({
      key: `share-${row.id}`,
      date: row.adjust_date,
      kind: 'shareAdjustment',
      sortRank: 1,
      id: row.id,
      badge: row.kind === 'merge' ? '份额合并' : '份额拆分',
      badgeClass: 'bg-violet-50 text-violet-600',
      detail: `${row.ratio_from} 份 → ${row.ratio_to} 份`,
      amount: '',
      pending: false,
      note: row.note,
    })
  }
  return items.sort((a, b) => {
    if (a.date !== b.date) return a.date < b.date ? 1 : -1
    return b.sortRank - a.sortRank || b.id - a.id
  })
})

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open && position"
    class="fixed inset-0 z-50 flex justify-end bg-ink/40 backdrop-blur-sm"
    data-test="position-trades"
    @click.self="emit('close')"
  >
    <aside
      ref="panelRef"
      class="flex h-full w-full max-w-md flex-col bg-white shadow-2xl animate-fade-up outline-none"
      role="dialog"
      aria-modal="true"
      tabindex="-1"
    >
      <header class="flex items-start justify-between gap-3 border-b border-slate-100 px-5 py-4">
        <div class="min-w-0">
          <h2 class="text-base font-semibold text-ink">交易明细</h2>
          <p class="mt-0.5 truncate text-xs text-ink-faint" data-test="position-trades-scope">
            <span class="text-ink-soft">{{ position.name || position.symbol }}</span>
            · {{ position.symbol }} · {{ memberLabel }}
            <span v-if="timeline.length">· 共 {{ timeline.length }} 笔</span>
          </p>
        </div>
        <button
          type="button"
          class="shrink-0 rounded-lg p-1.5 text-ink-faint transition-colors hover:bg-slate-100 cursor-pointer"
          aria-label="关闭"
          data-test="position-trades-close"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <div class="flex-1 overflow-y-auto px-5 py-4">
        <div
          v-if="feeTotalCents > 0"
          class="mb-3 flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5"
          data-test="position-fees-total"
        >
          <span class="text-xs text-ink-soft">费用合计</span>
          <span class="text-sm font-medium tabular-nums text-ink">{{ money(feeTotalCents) }} 元</span>
        </div>

        <p
          v-if="!timeline.length"
          class="py-10 text-center text-sm text-ink-faint"
          data-test="position-trades-empty"
        >
          该标的暂无交易记录
        </p>
        <ul v-else class="divide-y divide-slate-100">
          <li
            v-for="row in timeline"
            :key="row.key"
            class="py-3"
            data-test="position-timeline-row"
            :data-kind="row.kind"
          >
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0">
                <p class="flex flex-wrap items-center gap-2 text-sm text-ink">
                  <span class="tabular-nums">{{ row.date }}</span>
                  <span class="rounded-full px-2 py-0.5 text-[11px]" :class="row.badgeClass">
                    {{ row.badge }}
                  </span>
                  <span
                    v-if="row.pending"
                    class="rounded-full bg-amber-50 px-2 py-0.5 text-[11px] text-amber-600"
                  >
                    待确认净值
                  </span>
                </p>
                <p v-if="row.detail" class="mt-0.5 text-xs text-ink-faint">{{ row.detail }}</p>
              </div>
              <p v-if="row.amount" class="shrink-0 text-right text-sm font-medium tabular-nums text-ink">
                {{ row.amount }}
              </p>
            </div>
            <p v-if="row.note" class="mt-1 truncate text-xs text-ink-faint">{{ row.note }}</p>
          </li>
        </ul>
      </div>
    </aside>
  </div>
</template>
