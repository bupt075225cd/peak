<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown } from 'lucide-vue-next'
import VChart from 'vue-echarts'
import PositionsTable from './PositionsTable.vue'
import { buildHoldingsPieOption, ensureHoldingsECharts } from './holdingsChartOptions'
import {
  buildHoldingComposition,
  type HoldingCompositionSlice,
} from '../../utils/holdingsComposition'
import { formatCents, formatPercent, MONEY_MASK } from '../../utils/money'
import type { PortfolioAsset, ReturnsPosition } from '../../api/ledger'

ensureHoldingsECharts()

const props = defineProps<{
  positions: ReturnsPosition[]
  assets?: PortfolioAsset[]
  cashCents: number
  hidden: boolean
  /** 无持仓时的提示；由页面按当前筛选范围传入。 */
  emptyText?: string
}>()

const emit = defineEmits<{
  (e: 'select', position: ReturnsPosition): void
}>()

const expanded = ref(false)

const assetBySymbol = computed(
  () => new Map((props.assets ?? []).map((asset) => [asset.symbol, asset] as const)),
)
// 分类同时参考字典全称、用户别名与持仓名称，避免自定义别名丢失基金类型关键词。
const slices = computed(() =>
  buildHoldingComposition(
    props.positions.map((row) => {
      const asset = assetBySymbol.value.get(row.symbol)
      const name = [asset?.name, asset?.alias, row.name].filter(Boolean).join(' ')
      return { kind: row.kind, name, valueCents: row.value_cents }
    }),
  ),
)
const totalCents = computed(() => slices.value.reduce((sum, item) => sum + item.valueCents, 0))
const visibleSlices = computed(() => slices.value.filter((item) => item.valueCents > 0))
const hasComposition = computed(() => visibleSlices.value.length > 0 && totalCents.value > 0)
const emptyHint = computed(() => props.emptyText || '当前筛选范围内没有持仓。')
const pieOption = computed(() => buildHoldingsPieOption(slices.value, props.hidden))
const totalText = computed(() => (props.hidden ? MONEY_MASK : formatCents(totalCents.value)))

function ratioText(slice: HoldingCompositionSlice): string {
  return props.hidden ? MONEY_MASK : formatPercent(slice.ratio)
}

function amountText(cents: number): string {
  return props.hidden ? MONEY_MASK : formatCents(cents)
}
</script>

<template>
  <div class="space-y-4" data-test="holdings-composition">
    <section
      class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-sm font-semibold text-ink">持仓构成</h2>
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-medium text-ink transition-colors hover:border-ledger-ink cursor-pointer"
          :aria-expanded="expanded"
          data-test="toggle-holdings-detail"
          @click="expanded = !expanded"
        >
          {{ expanded ? '收起详细数据' : '查看详细数据' }}
          <ChevronDown
            class="h-3.5 w-3.5 transition-transform"
            :class="expanded ? 'rotate-180' : ''"
            aria-hidden="true"
          />
        </button>
      </div>

      <p
        v-if="!hasComposition"
        class="py-8 text-center text-sm text-ink-faint"
        data-test="holdings-composition-empty"
      >
        {{ emptyHint }}
      </p>

      <div
        v-else
        class="mt-4 grid items-center gap-5 sm:grid-cols-[minmax(0,240px)_minmax(0,1fr)]"
      >
        <div class="relative mx-auto h-[220px] w-full max-w-[240px]" data-test="holdings-chart">
          <VChart class="h-full w-full" :option="pieOption" autoresize />
          <div class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
            <span class="text-[11px] text-ink-faint">持仓市值</span>
            <span
              class="mt-0.5 text-sm font-semibold tabular-nums text-ink"
              data-test="holdings-total"
            >
              {{ totalText }}
            </span>
          </div>
        </div>

        <ul class="space-y-1.5" data-test="holdings-legend">
          <li
            v-for="slice in visibleSlices"
            :key="slice.key"
            class="flex items-center justify-between gap-3 rounded-xl bg-slate-50/70 px-3 py-2"
            :data-test="`holdings-legend-${slice.key}`"
          >
            <span class="flex items-center gap-2 text-sm text-ink">
              <span
                class="h-2.5 w-2.5 shrink-0 rounded-full"
                :style="{ backgroundColor: slice.color }"
                aria-hidden="true"
              />
              {{ slice.label }}
            </span>
            <span class="flex items-center gap-3 text-xs tabular-nums text-ink-soft">
              <span class="min-w-[52px] text-right">{{ ratioText(slice) }}</span>
              <span class="min-w-[80px] text-right">{{ amountText(slice.valueCents) }}</span>
            </span>
          </li>
        </ul>
      </div>
    </section>

    <div v-if="expanded" data-test="holdings-detail">
      <PositionsTable
        :positions="positions"
        :cash-cents="cashCents"
        :hidden="hidden"
        :empty-text="emptyText"
        @select="emit('select', $event)"
      />
    </div>
  </div>
</template>
