<script setup lang="ts">
import { computed, ref } from 'vue'
import VChart from 'vue-echarts'
import { buildCashflowSankeyOption } from './cashflowChartOptions'
import { ensureLedgerECharts, type CompositionMode } from './ledgerChartOptions'
import type { CashflowSummary } from '../../api/ledger'

ensureLedgerECharts()

const props = defineProps<{
  summary: CashflowSummary
  mode: CompositionMode
  loading?: boolean
  /** 全屏态撑满容器剩余高度，而非固定高度。 */
  fullscreen?: boolean
}>()

// vue-echarts 暴露底层实例，导出图片时直接取 canvas 数据（与资产组成图一致）。
const chartRef = ref<{ getDataURL: (options: Record<string, unknown>) => string } | null>(null)
const option = computed(() => buildCashflowSankeyOption(props.summary, props.mode))
const hasFlow = computed(
  () => props.summary.planned.income_cents > 0 || props.summary.planned.expense_cents > 0,
)

function toDataURL(): string {
  if (!chartRef.value) return ''
  try {
    return chartRef.value.getDataURL({ type: 'png', pixelRatio: 2, backgroundColor: '#FFFFFF' })
  } catch (err) {
    console.error('导出现金流图失败', err)
    return ''
  }
}

defineExpose({ toDataURL })
</script>

<template>
  <div
    class="relative w-full"
    :class="fullscreen ? 'min-h-0 flex-1' : 'h-[460px]'"
    data-test="cashflow-sankey"
  >
    <div v-if="loading" class="absolute inset-0 flex items-center justify-center rounded-xl bg-white/70">
      <div class="h-40 w-2/3 animate-pulse rounded-2xl bg-slate-100" />
    </div>
    <div
      v-else-if="!hasFlow"
      class="flex h-full flex-col items-center justify-center rounded-xl border border-dashed border-slate-200 text-center"
      data-test="cashflow-sankey-empty"
    >
      <slot name="empty">
        <p class="text-sm text-ink-soft">还没有收入或支出预算</p>
        <p class="mt-1 text-xs text-ink-faint">先在设置页添加项目，这里会画出年度现金流。</p>
      </slot>
    </div>
    <VChart v-else ref="chartRef" class="h-full w-full" :option="option" autoresize />
  </div>
</template>
