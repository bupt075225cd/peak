<template>
  <div class="relative shrink-0" :style="{ width: `${size}px`, height: `${size}px` }" data-test="budget-donut">
    <VChart :option="option" class="h-full w-full" autoresize />
    <div class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
      <span class="text-[11px] text-ink-soft">{{ label }}</span>
      <span class="mt-0.5 text-base font-semibold tracking-tight text-ink" :data-test="spentTest">{{ flowMoney(spentCents) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import VChart from 'vue-echarts'
import { ensureLedgerECharts } from './ledgerChartOptions'
import { buildCashflowDonutOption } from './cashflowChartOptions'
import { useLedgerPrivacy } from '../../composables/useLedgerPrivacy'

ensureLedgerECharts()

const props = withDefaults(
  defineProps<{
    label: string
    budgetCents: number
    spentCents: number
    /** 圆环直径（像素）。 */
    size?: number
    /** 金额文本的 data-test，便于页面测试定位。 */
    spentTest?: string
  }>(),
  { size: 112 },
)

const { flowMoney } = useLedgerPrivacy()
const option = computed(() => buildCashflowDonutOption(props.budgetCents, props.spentCents))
</script>
