<script setup lang="ts">
import { computed, ref } from 'vue'
import VChart from 'vue-echarts'
import { buildCashflowTrendOption, type CashflowTrendPoint } from './cashflowChartOptions'
import { ensureLedgerECharts } from './ledgerChartOptions'

ensureLedgerECharts()

const props = defineProps<{
  /** 跨年度各月份的收入、固定支出、房贷与被动收入（null 表示该月无数据）。 */
  points: CashflowTrendPoint[]
  /** 隐藏金额时坐标轴与提示框不展示真实金额。 */
  hidden?: boolean
  /** 是否展示可选房贷序列；默认关闭，仅展示收入与固定支出。 */
  showMortgage?: boolean
  /** 是否展示可选被动收入序列；默认关闭。 */
  showPassiveIncome?: boolean
  /** 「固定支出」曲线是否扣除房贷；默认包含房贷。 */
  excludeMortgageFromFixed?: boolean
  /** 全屏态撑满容器剩余高度，而非固定高度。 */
  fullscreen?: boolean
}>()

// vue-echarts 暴露底层实例，导出图片时直接取 canvas 数据（与桑基图一致）。
const chartRef = ref<{ getDataURL: (options: Record<string, unknown>) => string } | null>(null)
const option = computed(() =>
  buildCashflowTrendOption(props.points, {
    hidden: props.hidden,
    showMortgage: props.showMortgage === true,
    showPassiveIncome: props.showPassiveIncome === true,
    excludeMortgageFromFixed: props.excludeMortgageFromFixed === true,
  }),
)
const hasData = computed(() =>
  props.points.some(
    (point) =>
      (point.incomeCents ?? 0) > 0 ||
      (point.fixedExpenseCents ?? 0) > 0 ||
      (point.mortgageCents ?? 0) > 0 ||
      (point.passiveIncomeCents ?? 0) > 0,
  ),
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
  <div
    class="relative w-full"
    :class="fullscreen ? 'min-h-0 flex-1' : 'mt-4 h-[300px]'"
    data-test="cashflow-trend-chart"
  >
    <div
      v-if="!hasData"
      class="flex h-full items-center justify-center rounded-xl border border-dashed border-slate-200"
      data-test="cashflow-trend-empty"
    >
      <p class="text-xs text-ink-faint">还没有可对比的月度预算数据</p>
    </div>
    <VChart v-else ref="chartRef" class="h-full w-full" :option="option" autoresize />
  </div>
</template>
