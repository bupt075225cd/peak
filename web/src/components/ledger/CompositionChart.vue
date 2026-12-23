<script setup lang="ts">
import { computed, ref } from 'vue'
import VChart from 'vue-echarts'
import { buildSankeyOption, ensureLedgerECharts, type CompositionMode } from './ledgerChartOptions'
import type { LedgerSummaryView } from '../../api/ledger'

ensureLedgerECharts()

const props = defineProps<{
  view: LedgerSummaryView
  mode: CompositionMode
  loading?: boolean
  empty?: boolean
  /** 全屏态撑满容器剩余高度，而非固定高度。 */
  fullscreen?: boolean
}>()

// vue-echarts 暴露底层 ECharts 实例方法，导出图片时直接取 canvas 数据。
const chartRef = ref<{ getDataURL: (options: Record<string, unknown>) => string } | null>(null)
const option = computed(() => buildSankeyOption(props.view, props.mode))

function toDataURL(): string {
  if (!chartRef.value) return ''
  try {
    return chartRef.value.getDataURL({ type: 'png', pixelRatio: 2, backgroundColor: '#FFFFFF' })
  } catch (err) {
    console.error('导出图表失败', err)
    return ''
  }
}

defineExpose({ toDataURL })
</script>

<template>
  <div
    class="relative w-full"
    :class="fullscreen ? 'min-h-0 flex-1' : 'h-[620px]'"
    data-test="composition-chart"
  >
    <div v-if="loading" class="absolute inset-0 flex items-center justify-center rounded-xl bg-white/70">
      <div class="h-40 w-2/3 animate-pulse rounded-2xl bg-slate-100" />
    </div>
    <div
      v-else-if="empty"
      class="flex h-full flex-col items-center justify-center rounded-xl border border-dashed border-slate-200 bg-white text-center"
      data-test="composition-chart-empty"
    >
      <slot name="empty">
        <p class="text-sm text-ink-soft">还没有资产记录</p>
        <p class="mt-1 text-xs text-ink-faint">添加第一笔资产后，这里会画出资产组成。</p>
      </slot>
    </div>
    <VChart v-else ref="chartRef" class="h-full w-full" :option="option" autoresize />
  </div>
</template>
