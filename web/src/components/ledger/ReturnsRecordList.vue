<script setup lang="ts">
import { computed, ref } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { Pencil, Trash2, X } from 'lucide-vue-next'
import { formatCents, MONEY_MASK } from '../../utils/money'
import { formatScaled } from '../../utils/returns'
import type {
  LedgerCashAdjustment,
  LedgerCashFlow,
  LedgerShareAdjustment,
  LedgerTrade,
  LedgerValuation,
} from '../../api/ledger'

const props = defineProps<{
  open: boolean
  trades: LedgerTrade[]
  flows: LedgerCashFlow[]
  adjustments: LedgerCashAdjustment[]
  shareAdjustments: LedgerShareAdjustment[]
  valuations: LedgerValuation[]
  hidden: boolean
  loading: boolean
  /** 当前归属成员范围；为空表示全部成员。 */
  scopeLabel?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'delete-trade', id: number): void
  (e: 'edit-trade', id: number): void
  (e: 'delete-cashflow', id: number): void
  (e: 'delete-adjustment', id: number): void
  (e: 'delete-share-adjustment', id: number): void
  (e: 'delete-valuation', id: number): void
}>()

type Tab = 'trades' | 'flows' | 'others'
const tab = ref<Tab>('trades')

const KIND_LABEL: Record<string, string> = {
  dividend: '现金分红',
  coupon: '债券票息',
  fee: '费用',
  tax: '税费',
  other: '其他',
}

const REASON_LABEL: Record<string, string> = {
  missing_quote: '行情缺失',
  pending_nav: '净值未确认',
  special_asset: '特殊资产',
  other: '其他',
}

const tradeRows = computed(() => [...props.trades].reverse())
const flowRows = computed(() => [...props.flows].reverse())
const otherRows = computed(() => {
  const rows = [
    ...props.adjustments.map((item) => ({
      key: `adjust-${item.id}`,
      id: item.id,
      type: 'adjustment' as const,
      date: item.adjust_date,
      label: KIND_LABEL[item.kind] ?? item.kind,
      amount: item.amount_cny_cents ?? item.amount_cents,
      detail: '',
      note: item.note,
      memberName: item.member_name,
    })),
    ...props.shareAdjustments.map((item) => ({
      key: `share-${item.id}`,
      id: item.id,
      type: 'shareAdjustment' as const,
      date: item.adjust_date,
      label: item.kind === 'merge' ? '份额合并' : '份额拆分',
      amount: 0,
      detail: `${item.symbol} · ${item.ratio_from} 份 → ${item.ratio_to} 份`,
      note: item.note,
      memberName: '',
    })),
    ...props.valuations.map((item) => ({
      key: `valuation-${item.id}`,
      id: item.id,
      type: 'valuation' as const,
      date: item.value_date,
      label: `手工校准 · ${REASON_LABEL[item.reason ?? 'other']}`,
      amount: item.value_cents,
      detail: '',
      note: '',
      memberName: '',
    })),
  ]
  return rows.sort((a, b) => (a.date < b.date ? 1 : -1))
})

const money = (cents: number) => (props.hidden ? MONEY_MASK : formatCents(cents))

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <div v-if="open" class="fixed inset-0 z-50 flex justify-end bg-ink/40 backdrop-blur-sm" data-test="returns-record-list" @click.self="emit('close')">
    <aside class="flex h-full w-full max-w-md flex-col bg-white shadow-2xl animate-fade-up outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <header class="flex items-center justify-between border-b border-slate-100 px-5 py-4">
        <div>
          <h2 class="text-base font-semibold text-ink">管理记录</h2>
          <p v-if="scopeLabel" class="mt-0.5 text-xs text-ink-faint" data-test="records-scope">
            归属成员：{{ scopeLabel }}
          </p>
        </div>
        <button
          type="button"
          class="rounded-lg p-1.5 text-ink-faint transition-colors hover:bg-slate-100 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <div class="flex gap-2 px-5 pt-4">
        <button
          type="button"
          class="rounded-xl px-3 py-1.5 text-xs transition-colors cursor-pointer"
          :class="tab === 'trades' ? 'bg-ledger-ink text-white' : 'bg-slate-100 text-ink-soft'"
          data-test="records-tab-trades"
          @click="tab = 'trades'"
        >
          交易（{{ trades.length }}）
        </button>
        <button
          type="button"
          class="rounded-xl px-3 py-1.5 text-xs transition-colors cursor-pointer"
          :class="tab === 'flows' ? 'bg-ledger-ink text-white' : 'bg-slate-100 text-ink-soft'"
          data-test="records-tab-flows"
          @click="tab = 'flows'"
        >
          资金（{{ flows.length }}）
        </button>
        <button
          type="button"
          class="rounded-xl px-3 py-1.5 text-xs transition-colors cursor-pointer"
          :class="tab === 'others' ? 'bg-ledger-ink text-white' : 'bg-slate-100 text-ink-soft'"
          data-test="records-tab-others"
          @click="tab = 'others'"
        >
          其他（{{ otherRows.length }}）
        </button>
      </div>

      <div v-if="loading" class="flex-1 space-y-3 px-5 py-4">
        <div v-for="i in 5" :key="i" class="h-14 animate-pulse rounded-xl bg-slate-100" />
      </div>

      <div v-else-if="tab === 'trades'" class="flex-1 overflow-y-auto px-5 py-4">
        <p v-if="!tradeRows.length" class="py-10 text-center text-sm text-ink-faint" data-test="records-empty">
          还没有交易记录
        </p>
        <ul v-else class="divide-y divide-slate-100">
          <li v-for="row in tradeRows" :key="row.id" class="flex items-center justify-between gap-3 py-3">
            <div class="min-w-0">
              <p class="flex items-center gap-2 text-sm text-ink">
                {{ row.trade_date }}
                <span
                  class="rounded-full px-2 py-0.5 text-[11px]"
                  :class="row.direction === 'buy' ? 'bg-red-50 text-ledger-up' : 'bg-emerald-50 text-ledger-down'"
                >
                  {{ row.direction === 'buy' ? '买入' : '卖出' }}
                </span>
                <span v-if="row.status === 'pending_nav'" class="rounded-full bg-amber-50 px-2 py-0.5 text-[11px] text-amber-600">
                  待确认净值
                </span>
                <span
                  class="rounded-full px-2 py-0.5 text-[11px]"
                  :class="row.risk_type === 'stable' ? 'bg-emerald-50 text-emerald-600' : 'bg-indigo-50 text-indigo-600'"
                >
                  {{ row.risk_type === 'stable' ? '稳健' : '长期' }}
                </span>
                <span v-if="row.member_name" class="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] text-ink-soft">
                  {{ row.member_name }}
                </span>
              </p>
              <p class="mt-0.5 truncate text-xs text-ink-faint">
                {{ row.symbol }} · {{ formatScaled(row.shares_scaled) }}
                <template v-if="row.price_scaled"> @ {{ formatScaled(row.price_cny_scaled ?? row.price_scaled) }}</template>
                · {{ money(row.amount_cny_cents ?? row.amount_cents) }} 元
                <span v-if="row.note"> · {{ row.note }}</span>
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button
                type="button"
                class="rounded-lg p-2 text-ink-faint transition-colors hover:bg-slate-100 hover:text-ledger-ink cursor-pointer"
                :aria-label="`编辑 ${row.trade_date} 的交易`"
                :data-test="`edit-trade-${row.id}`"
                @click="emit('edit-trade', row.id)"
              >
                <Pencil class="h-4 w-4" />
              </button>
              <button
                type="button"
                class="rounded-lg p-2 text-ink-faint transition-colors hover:bg-red-50 hover:text-ledger-up cursor-pointer"
                :aria-label="`删除 ${row.trade_date} 的交易`"
                :data-test="`delete-trade-${row.id}`"
                @click="emit('delete-trade', row.id)"
              >
                <Trash2 class="h-4 w-4" />
              </button>
            </div>
          </li>
        </ul>
      </div>

      <div v-else-if="tab === 'flows'" class="flex-1 overflow-y-auto px-5 py-4">
        <p v-if="!flowRows.length" class="py-10 text-center text-sm text-ink-faint" data-test="records-empty">
          还没有资金流水
        </p>
        <ul v-else class="divide-y divide-slate-100">
          <li v-for="row in flowRows" :key="row.id" class="flex items-center justify-between gap-3 py-3">
            <div class="min-w-0">
              <p class="flex items-center gap-2 text-sm text-ink">
                {{ row.flow_date }}
                <span
                  class="rounded-full px-2 py-0.5 text-[11px]"
                  :class="row.direction === 'in' ? 'bg-red-50 text-ledger-up' : 'bg-emerald-50 text-ledger-down'"
                >
                  {{ row.direction === 'in' ? '投入' : '转出' }}
                </span>
                <span v-if="row.member_name" class="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] text-ink-soft">
                  {{ row.member_name }}
                </span>
              </p>
              <p class="mt-0.5 truncate text-xs text-ink-faint">
                {{ money(row.amount_cents) }} 元<span v-if="row.note"> · {{ row.note }}</span>
              </p>
            </div>
            <button
              type="button"
              class="rounded-lg p-2 text-ink-faint transition-colors hover:bg-red-50 hover:text-ledger-up cursor-pointer"
              :aria-label="`删除 ${row.flow_date} 的流水`"
              :data-test="`delete-cashflow-${row.id}`"
              @click="emit('delete-cashflow', row.id)"
            >
              <Trash2 class="h-4 w-4" />
            </button>
          </li>
        </ul>
      </div>

      <div v-else class="flex-1 overflow-y-auto px-5 py-4">
        <p v-if="!otherRows.length" class="py-10 text-center text-sm text-ink-faint" data-test="records-empty">
          还没有分红、份额调整或校准记录
        </p>
        <ul v-else class="divide-y divide-slate-100">
          <li v-for="row in otherRows" :key="row.key" class="flex items-center justify-between gap-3 py-3">
            <div class="min-w-0">
              <p class="flex items-center gap-2 text-sm text-ink">
                {{ row.date }}
                <span class="rounded-full bg-violet-50 px-2 py-0.5 text-[11px] text-violet-600">{{ row.label }}</span>
                <span v-if="row.memberName" class="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] text-ink-soft">
                  {{ row.memberName }}
                </span>
              </p>
              <p class="mt-0.5 truncate text-xs text-ink-faint">
                <template v-if="row.type === 'shareAdjustment'">{{ row.detail }}</template>
                <template v-else>{{ money(row.amount) }} 元</template>
                <span v-if="row.note"> · {{ row.note }}</span>
              </p>
            </div>
            <button
              type="button"
              class="rounded-lg p-2 text-ink-faint transition-colors hover:bg-red-50 hover:text-ledger-up cursor-pointer"
              :aria-label="`删除 ${row.date} 的记录`"
              :data-test="row.type === 'shareAdjustment' ? `delete-share-adjust-${row.id}` : `delete-other-${row.id}`"
              @click="
                row.type === 'adjustment'
                  ? emit('delete-adjustment', row.id)
                  : row.type === 'shareAdjustment'
                    ? emit('delete-share-adjustment', row.id)
                    : emit('delete-valuation', row.id)
              "
            >
              <Trash2 class="h-4 w-4" />
            </button>
          </li>
        </ul>
      </div>
    </aside>
  </div>
</template>
