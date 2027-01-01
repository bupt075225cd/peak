<script setup lang="ts">
import { computed } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import { formatCents, MONEY_MASK } from '../../utils/money'
import { formatScaled } from '../../utils/returns'
import { formatSignedCents, toneOf } from '../../utils/returns'
import type { ReturnsPosition } from '../../api/ledger'

const props = defineProps<{
  positions: ReturnsPosition[]
  cashCents: number
  hidden: boolean
  /** 无持仓时的提示；由页面按当前筛选范围传入。 */
  emptyText?: string
}>()

const emit = defineEmits<{
  (e: 'select', position: ReturnsPosition): void
}>()

const TONE_CLASS: Record<'up' | 'down' | 'flat', string> = {
  up: 'text-ledger-up',
  down: 'text-ledger-down',
  flat: 'text-ink',
}

const rowKey = (row: ReturnsPosition) => `${row.asset_id}-${row.member_id ?? 'none'}`
const emptyHint = computed(() => props.emptyText || '还没有持仓，记一笔交易后自动计算。')

const unitOf = (kind: string) => (kind === 'bond' ? '张' : kind === 'stock' ? '股' : '份')
const cashText = computed(() => (props.hidden ? MONEY_MASK : formatCents(props.cashCents)))
const money = (cents: number) => (props.hidden ? MONEY_MASK : formatCents(cents))
const signed = (cents: number) => (props.hidden ? MONEY_MASK : formatSignedCents(cents))
const scaled = (value: number) => (props.hidden ? MONEY_MASK : formatScaled(value))
</script>

<template>
  <section class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]" data-test="returns-positions">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-sm font-semibold text-ink">持仓明细</h2>
      <p class="text-xs text-ink-faint">
        现金 <span class="tabular-nums text-ink-soft" data-test="returns-cash">{{ cashText }}</span> 元
      </p>
    </div>

    <p v-if="!positions.length" class="py-8 text-center text-sm text-ink-faint" data-test="positions-empty">
      {{ emptyHint }}
    </p>

    <div v-else class="mt-3 overflow-x-auto">
      <table class="w-full min-w-[660px] text-sm">
        <thead>
          <tr class="text-xs text-ink-faint">
            <th class="py-2 text-left font-normal">标的</th>
            <th class="py-2 text-left font-normal">归属</th>
            <th class="py-2 text-right font-normal">持有</th>
            <th class="py-2 text-right font-normal">成本</th>
            <th class="py-2 text-right font-normal">现价</th>
            <th class="py-2 text-right font-normal">市值</th>
            <th class="py-2 text-right font-normal">浮动盈亏</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr
            v-for="row in positions"
            :key="rowKey(row)"
            class="cursor-pointer transition-colors hover:bg-slate-50/70 focus:bg-slate-50 focus:outline-none"
            tabindex="0"
            role="button"
            :aria-label="`查看 ${row.name || row.symbol} ${row.member_name || '我'} 的交易明细`"
            data-test="position-row"
            @click="emit('select', row)"
            @keydown.enter="emit('select', row)"
            @keydown.space.prevent="emit('select', row)"
          >
            <td class="py-2.5">
              <p class="flex items-center gap-1 text-ink">
                {{ row.name || row.symbol }}
                <ChevronRight class="h-3.5 w-3.5 shrink-0 text-ink-faint" aria-hidden="true" />
              </p>
              <p class="text-[11px] text-ink-faint">
                {{ row.symbol }}
                <span v-if="row.price_date" :class="row.stale_days > 2 ? 'text-amber-600' : ''">
                  · {{ row.price_date }}<template v-if="row.stale_days > 2">（前值）</template>
                </span>
              </p>
            </td>
            <td class="py-2.5">
              <span
                v-if="row.member_name"
                class="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] text-ink-soft"
                data-test="position-member"
              >
                {{ row.member_name }}
              </span>
              <span v-else class="text-[11px] text-ink-faint" data-test="position-member">我</span>
            </td>
            <td class="py-2.5 text-right tabular-nums text-ink-soft" data-test="position-shares">
              {{ scaled(row.shares_scaled) }} {{ unitOf(row.kind) }}
            </td>
            <td class="py-2.5 text-right tabular-nums text-ink-soft">{{ money(row.cost_cents) }}</td>
            <td class="py-2.5 text-right tabular-nums text-ink-soft" data-test="position-price">
              {{ row.price_scaled ? scaled(row.price_scaled) : '—' }}
            </td>
            <td class="py-2.5 text-right tabular-nums text-ink">{{ money(row.value_cents) }}</td>
            <td class="py-2.5 text-right tabular-nums" :class="TONE_CLASS[hidden ? 'flat' : toneOf(row.pnl_cents)]">
              {{ signed(row.pnl_cents) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
