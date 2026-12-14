<script setup lang="ts">
import { computed } from 'vue'
import { Eye, EyeOff } from 'lucide-vue-next'
import MetricHelp from './MetricHelp.vue'
import { formatCents, MONEY_MASK } from '../../utils/money'
import { formatSignedCents, formatSignedPercent, toneOf } from '../../utils/returns'

const props = defineProps<{
  assetCents: number
  cumulativeReturnCents: number
  mwr: number | null
  /** 时间加权收益率（可选，用于区分「选股能力」与「资金进出」影响）。 */
  twr?: number | null
  annualized: number | null
  hidden: boolean
  hasForeign: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-hidden'): void
}>()

type MetricKey = 'cumulative' | 'twr' | 'mwr' | 'annualized'

interface MetricHelpContent {
  label: string
  formula: string
  desc: string
}

// 四项指标的算法说明：公式保持短句，描述解释口径与使用边界。
const METRIC_HELP: Record<MetricKey, MetricHelpContent> = {
  cumulative: {
    label: '累计收益',
    formula: '当前市值 − 本金基数',
    desc: '本金基数 = 期初现金 + 资金投入 − 资金转出。买卖、分红、费用都体现在市值里，不会重复改变本金；从最早一条记录起累计计算。',
  },
  twr: {
    label: '时间加权收益率',
    formula: '∏(1 + 日收益率) − 1',
    desc: '日收益率 =（当日市值 − 当日净流入）÷ 前一日市值 − 1。剔除资金进出的时点影响，衡量资产本身的表现；从最早记录算起。',
  },
  mwr: {
    label: '资金加权收益率',
    formula: 'XIRR(按时间排列的资金投入、转出与期末市值)',
    desc: '把每笔资金投入、转出按发生时间计入，反映实际投入资金的赚钱效率；结果是区间累计收益率，不是年化值。',
  },
  annualized: {
    label: '年化收益率',
    formula: '(1 + 资金加权收益率)^(365 ÷ 区间天数) − 1',
    desc: '把区间收益折算成一年。区间越短数值越夸张，仅用于横向比较，不代表未来收益。',
  },
}

const assetText = computed(() => (props.hidden ? MONEY_MASK : formatCents(props.assetCents)))
const cumulativeText = computed(() =>
  props.hidden ? MONEY_MASK : formatSignedCents(props.cumulativeReturnCents),
)
const mwrText = computed(() => (props.hidden && props.mwr != null ? MONEY_MASK : formatSignedPercent(props.mwr)))
const twrText = computed(() => (props.hidden && props.twr != null ? MONEY_MASK : formatSignedPercent(props.twr ?? null)))
const annualizedText = computed(() =>
  props.hidden && props.annualized != null ? MONEY_MASK : formatSignedPercent(props.annualized),
)

const TONE_CLASS: Record<'up' | 'down' | 'flat', string> = {
  up: 'text-ledger-up',
  down: 'text-ledger-down',
  flat: 'text-ink',
}

const cumulativeTone = computed(() => TONE_CLASS[props.hidden ? 'flat' : toneOf(props.cumulativeReturnCents)])
const mwrTone = computed(() => TONE_CLASS[props.hidden ? 'flat' : toneOf(props.mwr)])
const annualizedTone = computed(() => TONE_CLASS[props.hidden ? 'flat' : toneOf(props.annualized)])
const twrTone = computed(() => TONE_CLASS[props.hidden ? 'flat' : toneOf(props.twr ?? null)])
</script>

<template>
  <section
    class="relative overflow-hidden rounded-2xl border border-white/70 bg-gradient-to-br from-ledger-mist to-ledger-haze p-6 shadow-[0_10px_30px_-18px_rgba(30,42,68,0.45)]"
  >
    <div class="pointer-events-none absolute -right-16 -top-24 h-56 w-56 rounded-full bg-white/45 blur-2xl" />

    <div class="relative flex items-start justify-between gap-4">
      <div class="flex items-center gap-2">
        <h2 class="text-sm font-medium text-ink-soft">资产金额（元）</h2>
        <button
          type="button"
          class="rounded-lg p-1.5 text-ink-faint transition-colors hover:bg-white/70 hover:text-ink-soft cursor-pointer"
          :aria-label="hidden ? '显示金额' : '隐藏金额'"
          data-test="returns-eye"
          @click="emit('toggle-hidden')"
        >
          <EyeOff v-if="hidden" class="h-4 w-4" />
          <Eye v-else class="h-4 w-4" />
        </button>
      </div>
    </div>

    <p
      class="relative mt-4 text-[42px] font-semibold leading-none tracking-tight text-ledger-ink tabular-nums"
      data-test="returns-asset"
    >
      {{ assetText }}
    </p>

    <dl class="relative mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          累计收益
          <MetricHelp
            test-key="cumulative"
            label="累计收益"
            :formula="METRIC_HELP.cumulative.formula"
            :desc="METRIC_HELP.cumulative.desc"
          />
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="cumulativeTone" data-test="returns-cumulative">
          {{ cumulativeText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          时间加权收益率
          <MetricHelp
            test-key="twr"
            label="时间加权收益率"
            :formula="METRIC_HELP.twr.formula"
            :desc="METRIC_HELP.twr.desc"
            align="right"
          />
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="twrTone" data-test="returns-twr">
          {{ twrText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          资金加权收益率
          <MetricHelp
            test-key="mwr"
            label="资金加权收益率"
            :formula="METRIC_HELP.mwr.formula"
            :desc="METRIC_HELP.mwr.desc"
          />
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="mwrTone" data-test="returns-mwr">
          {{ mwrText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          年化收益率
          <MetricHelp
            test-key="annualized"
            label="年化收益率"
            :formula="METRIC_HELP.annualized.formula"
            :desc="METRIC_HELP.annualized.desc"
            align="right"
          />
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="annualizedTone" data-test="returns-annualized">
          {{ annualizedText }}
        </dd>
      </div>
    </dl>

    <p v-if="hasForeign" class="relative mt-3 text-xs text-ink-faint">
      含外币条目：组合市值按录入币种面值计入，未做汇率换算。
    </p>
  </section>
</template>
