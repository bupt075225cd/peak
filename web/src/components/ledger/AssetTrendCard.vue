<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { Check, ChevronDown } from 'lucide-vue-next'
import VChart from 'vue-echarts'
import type { LedgerSnapshot } from '../../api/ledger'
import { ensureLedgerECharts } from './ledgerChartOptions'
import {
  ASSET_TREND_CATEGORIES,
  buildAssetTrendOption,
  buildAssetTrendPoints,
  filterAssetTrendPoints,
  type AssetTrendCategory,
  type AssetTrendMode,
  type AssetTrendRange,
} from './assetTrendChartOptions'

ensureLedgerECharts()

const props = defineProps<{
  snapshots: LedgerSnapshot[]
  hidden: boolean
}>()

const RANGE_OPTIONS: { key: AssetTrendRange; label: string }[] = [
  { key: 'all', label: '记账以来' },
  { key: '1y', label: '近一年' },
  { key: '6m', label: '近半年' },
]

const range = ref<AssetTrendRange>('all')
const rangeOpen = ref(false)
const mode = ref<AssetTrendMode>('all')
const visible = reactive<Record<AssetTrendCategory, boolean>>({
  liquid: true,
  investment: true,
  fixed: true,
  receivable: true,
  liability: true,
})

const allPoints = computed(() => buildAssetTrendPoints(props.snapshots))
const points = computed(() => filterAssetTrendPoints(allPoints.value, range.value))
const rangeLabel = computed(() => RANGE_OPTIONS.find((item) => item.key === range.value)?.label ?? '记账以来')
const option = computed(() =>
  buildAssetTrendOption({ points: points.value, mode: mode.value, visible, hidden: props.hidden }),
)
const hasData = computed(() => points.value.length > 0)

function selectRange(next: AssetTrendRange) {
  range.value = next
  rangeOpen.value = false
}

function toggleCategory(key: AssetTrendCategory) {
  visible[key] = !visible[key]
}
</script>

<template>
  <section
    class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_10px_30px_-24px_rgba(30,42,68,0.35)] sm:p-6"
    data-test="asset-trend"
  >
    <div class="flex items-center justify-between gap-3">
      <h2 class="text-base font-semibold text-ink">资产趋势</h2>
      <div class="relative">
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-sm text-ink-soft transition-colors hover:bg-slate-50 hover:text-ink cursor-pointer"
          :aria-expanded="rangeOpen"
          data-test="asset-trend-range"
          @click="rangeOpen = !rangeOpen"
        >
          {{ rangeLabel }}
          <ChevronDown class="h-4 w-4" />
        </button>
        <div
          v-if="rangeOpen"
          class="absolute right-0 top-full z-20 mt-1 w-28 overflow-hidden rounded-xl border border-slate-200/80 bg-white py-1 text-sm shadow-lg"
          data-test="asset-trend-range-menu"
        >
          <button
            v-for="item in RANGE_OPTIONS"
            :key="item.key"
            type="button"
            class="block w-full px-3 py-2 text-left transition-colors hover:bg-slate-50 cursor-pointer"
            :class="range === item.key ? 'font-medium text-ledger-ink' : 'text-ink-soft'"
            :data-test="`asset-trend-range-${item.key}`"
            @click="selectRange(item.key)"
          >
            {{ item.label }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="!hasData" class="mt-4">
      <div
        class="flex h-[260px] items-center justify-center rounded-xl border border-dashed border-slate-200"
        data-test="asset-trend-empty"
      >
        <p class="text-xs text-ink-faint">更新资产后会自动生成月度快照，这里将展示资产变化趋势</p>
      </div>
    </div>

    <template v-else>
      <div
        v-if="mode === 'all'"
        class="mt-4 flex flex-wrap items-center justify-center gap-x-5 gap-y-2"
        data-test="asset-trend-legend"
      >
        <button
          v-for="item in ASSET_TREND_CATEGORIES"
          :key="item.key"
          type="button"
          role="checkbox"
          :aria-checked="visible[item.key]"
          class="inline-flex items-center gap-1.5 text-xs transition-opacity cursor-pointer"
          :class="visible[item.key] ? 'text-ink-soft' : 'text-ink-faint opacity-60'"
          :data-test="`asset-trend-toggle-${item.key}`"
          @click="toggleCategory(item.key)"
        >
          <span
            class="flex h-4 w-4 items-center justify-center rounded"
            :style="{
              backgroundColor: visible[item.key] ? item.color : '#FFFFFF',
              borderColor: item.color,
            }"
            :class="visible[item.key] ? '' : 'border'"
          >
            <Check v-if="visible[item.key]" class="h-3 w-3 text-white" :stroke-width="3" />
          </span>
          {{ item.label }}
        </button>
      </div>

      <div class="relative mt-4 h-[300px] w-full" data-test="asset-trend-chart">
        <VChart class="h-full w-full" :option="option" autoresize />
      </div>

      <div class="mt-4 grid grid-cols-2 overflow-hidden rounded-lg border border-slate-200 text-sm" data-test="asset-trend-mode">
        <button
          type="button"
          class="py-2 transition-colors cursor-pointer"
          :class="mode === 'all' ? 'bg-white font-medium text-[#2E7BE6]' : 'bg-slate-50 text-ink-soft hover:text-ink'"
          :aria-pressed="mode === 'all'"
          data-test="asset-trend-mode-all"
          @click="mode = 'all'"
        >
          全部
        </button>
        <button
          type="button"
          class="border-l border-slate-200 py-2 transition-colors cursor-pointer"
          :class="mode === 'net' ? 'bg-white font-medium text-[#2E7BE6]' : 'bg-slate-50 text-ink-soft hover:text-ink'"
          :aria-pressed="mode === 'net'"
          data-test="asset-trend-mode-net"
          @click="mode = 'net'"
        >
          净资产
        </button>
      </div>
    </template>
  </section>
</template>
