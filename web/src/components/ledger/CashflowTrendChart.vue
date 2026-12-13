<script setup lang="ts">
import { computed, ref } from 'vue'
import VChart from 'vue-echarts'
import { buildCashflowTrendOption, type CashflowTrendPoint } from './cashflowChartOptions'
import { ensureLedgerECharts } from './ledgerChartOptions'

ensureLedgerECharts()

const props = defineProps<{
  /** 各年度的结余率与财务自由度（比率，null 表示该年度无数据）。 */
  points: CashflowTrendPoint[]
}>()

// vue-echarts 暴露底层实例，导出图片时直接取 canvas 数据（与桑基图一致）。
const chartRef = ref<{ getDataURL: (options: Record<string, unknown>) => string } | null>(null)
const option = computed(() => buildCashflowTrendOption(props.points))
const hasData = computed(() =>
  props.points.some((point) => point.balanceRate !== null || point.financialFreedom !== null),
)

function toDataURL(): string {
  if (!chartRef.value) return ''
  try {
    return chartRef.value.getDataURL({ type: 'png', pixelRatio: 2, backgroundColor: '#FFFFFF' })
  } catch (err) {
    console.error('导出年度趋势图失败', err)
    return ''
  }
}

defineExpose({ toDataURL })
</script>

<template>
  <div class="relative mt-4 h-[300px] w-full" data-test="cashflow-trend-chart">
    <div
      v-if="!hasData"
      class="flex h-full items-center justify-center rounded-xl border border-dashed border-slate-200"
      data-test="cashflow-trend-empty"
    >
      <p class="text-xs text-ink-faint">这几个年度还没有可对比的预算数据</p>
    </div>
    <VChart v-else ref="chartRef" class="h-full w-full" :option="option" autoresize />
  </div>
</template>
