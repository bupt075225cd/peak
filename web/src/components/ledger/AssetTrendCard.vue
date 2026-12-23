<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { Check, ChevronDown } from 'lucide-vue-next'
import VChart from 'vue-echarts'
import ChartFullscreenButton from './ChartFullscreenButton.vue'
import { useChartFullscreen } from '../../composables/useChartFullscreen'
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
  cash: true,
  stable: true,
  long: true,
  fixed: true,
  other: true,
  liability: true,
})

const allPoints = computed(() => buildAssetTrendPoints(props.snapshots))
const points = computed(() => filterAssetTrendPoints(allPoints.value, range.value))
const rangeLabel = computed(() => RANGE_OPTIONS.find((item) => item.key === range.value)?.label ?? '记账以来')
const option = computed(() =>
  buildAssetTrendOption({ points: points.value, mode: mode.value, visible, hidden: props.hidden }),
)
const hasData = computed(() => points.value.length > 0)
const { fullscreen, toggleFullscreen } = useChartFullscreen()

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
    class="bg-white p-5 sm:p-7"
    :class="
      fullscreen
        ? 'fixed inset-0 z-[80] flex flex-col overflow-hidden'
        : 'rounded-3xl border border-slate-200/70 shadow-[0_20px_45px_-32px_rgba(30,42,68,0.4)]'
    "
    :role="fullscreen ? 'dialog' : undefined"
    :aria-modal="fullscreen ? 'true' : undefined"
    :aria-label="fullscreen ? '资产趋势全屏' : undefined"
    :data-fullscreen="fullscreen ? 'true' : 'false'"
    data-test="asset-trend"
  >
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div>
        <h2 class="text-base font-semibold text-ink">资产趋势</h2>
        <p class="mt-1 text-xs text-ink-faint">按月记录资产类型与负债变化，可切换时间范围与查看口径</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div class="relative">
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-sm text-ink-soft shadow-sm transition-colors hover:border-slate-300 hover:text-ledger-ink cursor-pointer"
            :aria-expanded="rangeOpen"
            data-test="asset-trend-range"
            @click="rangeOpen = !rangeOpen"
          >
            {{ rangeLabel }}
            <ChevronDown class="h-4 w-4" :class="rangeOpen ? 'rotate-180 transition-transform' : 'transition-transform'" />
          </button>
          <div
            v-if="rangeOpen"
            class="absolute right-0 top-full z-20 mt-1.5 w-32 overflow-hidden rounded-xl border border-slate-200/80 bg-white py-1 text-sm shadow-xl"
            data-test="asset-trend-range-menu"
          >
            <button
              v-for="item in RANGE_OPTIONS"
              :key="item.key"
              type="button"
              class="flex w-full items-center justify-between px-3 py-2 text-left transition-colors hover:bg-slate-50 cursor-pointer"
              :class="range === item.key ? 'font-medium text-ledger-ink' : 'text-ink-soft'"
              :data-test="`asset-trend-range-${item.key}`"
              @click="selectRange(item.key)"
            >
              {{ item.label }}
              <Check v-if="range === item.key" class="h-3.5 w-3.5 text-ledger-ink" />
            </button>
          </div>
        </div>

        <div
          v-if="hasData"
          class="inline-flex rounded-xl bg-slate-100 p-1"
          data-test="asset-trend-mode"
        >
          <button
            type="button"
            class="rounded-lg px-4 py-1.5 text-sm transition-colors cursor-pointer"
            :class="mode === 'all' ? 'bg-white font-medium text-ledger-ink shadow-sm' : 'text-ink-soft hover:text-ink'"
            :aria-pressed="mode === 'all'"
            data-test="asset-trend-mode-all"
            @click="mode = 'all'"
          >
            全部
          </button>
          <button
            type="button"
            class="rounded-lg px-4 py-1.5 text-sm transition-colors cursor-pointer"
            :class="mode === 'net' ? 'bg-white font-medium text-ledger-ink shadow-sm' : 'text-ink-soft hover:text-ink'"
            :aria-pressed="mode === 'net'"
            data-test="asset-trend-mode-net"
            @click="mode = 'net'"
          >
            净资产
          </button>
        </div>

        <ChartFullscreenButton
          v-if="hasData"
          :active="fullscreen"
          label="资产趋势图"
          test-id="asset-trend-fullscreen"
          @toggle="toggleFullscreen"
        />
      </div>
    </div>

    <div v-if="!hasData" class="mt-5">
      <div
        class="flex h-[260px] items-center justify-center rounded-2xl border border-dashed border-slate-200 bg-slate-50/40"
        data-test="asset-trend-empty"
      >
        <p class="text-xs text-ink-faint">更新资产后会自动生成月度快照，这里将展示资产变化趋势</p>
      </div>
    </div>

    <template v-else>
      <div
        v-if="mode === 'all'"
        class="mt-5 flex flex-wrap items-center gap-2"
        data-test="asset-trend-legend"
      >
        <button
          v-for="item in ASSET_TREND_CATEGORIES"
          :key="item.key"
          type="button"
          role="checkbox"
          :aria-checked="visible[item.key]"
          class="inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs transition-all cursor-pointer"
          :class="visible[item.key] ? 'border-slate-200 bg-white text-ink-soft shadow-sm' : 'border-dashed border-slate-200 bg-slate-50 text-ink-faint'"
          :data-test="`asset-trend-toggle-${item.key}`"
          @click="toggleCategory(item.key)"
        >
          <span
            class="flex h-4 w-4 items-center justify-center rounded"
            :style="{
              backgroundColor: visible[item.key] ? item.color : '#FFFFFF',
              border: visible[item.key] ? 'none' : `1px solid ${item.color}`,
            }"
          >
            <Check v-if="visible[item.key]" class="h-3 w-3 text-white" :stroke-width="3" />
          </span>
          {{ item.label }}
        </button>
      </div>

      <div
        class="relative mt-5 w-full"
        :class="fullscreen ? 'min-h-0 flex-1' : 'h-[280px] sm:h-[340px]'"
        data-test="asset-trend-chart"
      >
        <VChart class="h-full w-full" :option="option" autoresize />
      </div>
    </template>
  </section>
</template>
