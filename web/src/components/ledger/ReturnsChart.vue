<script setup lang="ts">
import { computed, ref } from 'vue'
import VChart from 'vue-echarts'
import { buildReturnsChartOption, ensureReturnsECharts } from './returnsChartOptions'
import type { ReturnsFlowMark, ReturnsPoint } from '../../api/ledger'

ensureReturnsECharts()

const props = defineProps<{
  series: ReturnsPoint[]
  flows: ReturnsFlowMark[]
  hidden: boolean
  /** 全屏态撑满容器剩余高度，而非固定高度。 */
  fullscreen?: boolean
}>()

// vue-echarts 暴露底层实例方法，导出图片时直接取 canvas 数据。
const chartRef = ref<{ getDataURL: (options: Record<string, unknown>) => string } | null>(null)
const option = computed(() => buildReturnsChartOption(props.series, props.flows, props.hidden))

function toDataURL(): string {
  if (!chartRef.value) return ''
  try {
    return chartRef.value.getDataURL({ type: 'png', pixelRatio: 2, backgroundColor: '#FFFFFF' })
  } catch (err) {
    console.error('导出收益图失败', err)
    return ''
  }
}

defineExpose({ toDataURL })
</script>

<template>
  <div
    class="relative w-full"
    :class="fullscreen ? 'min-h-0 flex-1' : 'h-[420px]'"
    data-test="returns-chart"
  >
    <VChart ref="chartRef" class="h-full w-full" :option="option" autoresize />
  </div>
</template>
