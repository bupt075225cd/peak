<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { formatCents, MONEY_MASK } from '../../utils/money'
import { formatScaled } from '../../utils/returns'
import { formatSignedCents, toneOf } from '../../utils/returns'
import type { ReturnsPosition } from '../../api/ledger'

const props = defineProps<{
  positions: ReturnsPosition[]
  cashCents: number
  hidden: boolean
}>()

const TONE_CLASS: Record<'up' | 'down' | 'flat', string> = {
  up: 'text-ledger-up',
  down: 'text-ledger-down',
  flat: 'text-ink',
}

const memberFilter = ref('')
const memberKeyOf = (row: ReturnsPosition) => (row.member_id == null ? 'none' : String(row.member_id))
const rowKey = (row: ReturnsPosition) => `${row.asset_id}-${row.member_id ?? 'none'}`
const memberOptions = computed(() => {
  const options = new Map<string, string>()
  for (const row of props.positions) {
    const key = memberKeyOf(row)
    if (!options.has(key)) options.set(key, row.member_name || '未归属')
  }
  return [...options.entries()].map(([key, label]) => ({ key, label }))
})
watch(memberOptions, (options) => {
  if (memberFilter.value && !options.some((item) => item.key === memberFilter.value)) {
    memberFilter.value = ''
  }
})
const rows = computed(() =>
  memberFilter.value
    ? props.positions.filter((row) => memberKeyOf(row) === memberFilter.value)
    : props.positions,
)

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
      <div class="flex flex-wrap items-center gap-3">
        <label v-if="positions.length" class="flex items-center gap-1.5 text-xs text-ink-faint">
          归属成员
          <select
            v-model="memberFilter"
            class="rounded-lg border border-slate-200 bg-white px-2 py-1 text-xs text-ink-soft"
            data-test="positions-member-filter"
          >
            <option value="">全部成员</option>
            <option v-for="item in memberOptions" :key="item.key" :value="item.key">{{ item.label }}</option>
          </select>
        </label>
        <p class="text-xs text-ink-faint">
          现金 <span class="tabular-nums text-ink-soft" data-test="returns-cash">{{ cashText }}</span> 元
        </p>
      </div>
    </div>

    <p v-if="!positions.length" class="py-8 text-center text-sm text-ink-faint" data-test="positions-empty">
      还没有持仓，记一笔交易后自动计算。
    </p>

    <p v-else-if="!rows.length" class="py-8 text-center text-sm text-ink-faint" data-test="positions-filter-empty">
      该成员当前没有持仓。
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
          <tr v-for="row in rows" :key="rowKey(row)">
            <td class="py-2.5">
              <p class="text-ink">{{ row.name || row.symbol }}</p>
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
              <span v-else class="text-[11px] text-ink-faint" data-test="position-member">未归属</span>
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
