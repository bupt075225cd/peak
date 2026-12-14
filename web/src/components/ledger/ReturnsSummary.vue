<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Eye, EyeOff, HelpCircle, X } from 'lucide-vue-next'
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

interface MetricHelp {
  label: string
  formula: string
  desc: string
}

// 四项指标的算法说明：公式保持短句，描述解释口径与使用边界。
const METRIC_HELP: Record<MetricKey, MetricHelp> = {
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

const helpKey = ref<MetricKey | null>(null)
const help = computed(() => (helpKey.value ? METRIC_HELP[helpKey.value] : null))

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') helpKey.value = null
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))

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
          <button
            type="button"
            class="-mr-1 -mt-1 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-white/70 hover:text-ink-soft cursor-pointer"
            aria-label="累计收益计算方法"
            data-test="help-cumulative"
            @click="helpKey = 'cumulative'"
          >
            <HelpCircle class="h-3.5 w-3.5" />
          </button>
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="cumulativeTone" data-test="returns-cumulative">
          {{ cumulativeText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          时间加权收益率
          <button
            type="button"
            class="-mr-1 -mt-1 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-white/70 hover:text-ink-soft cursor-pointer"
            aria-label="时间加权收益率计算方法"
            data-test="help-twr"
            @click="helpKey = 'twr'"
          >
            <HelpCircle class="h-3.5 w-3.5" />
          </button>
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="twrTone" data-test="returns-twr">
          {{ twrText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          资金加权收益率
          <button
            type="button"
            class="-mr-1 -mt-1 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-white/70 hover:text-ink-soft cursor-pointer"
            aria-label="资金加权收益率计算方法"
            data-test="help-mwr"
            @click="helpKey = 'mwr'"
          >
            <HelpCircle class="h-3.5 w-3.5" />
          </button>
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="mwrTone" data-test="returns-mwr">
          {{ mwrText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="flex items-start justify-between gap-1 text-xs text-ink-soft">
          年化收益率
          <button
            type="button"
            class="-mr-1 -mt-1 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-white/70 hover:text-ink-soft cursor-pointer"
            aria-label="年化收益率计算方法"
            data-test="help-annualized"
            @click="helpKey = 'annualized'"
          >
            <HelpCircle class="h-3.5 w-3.5" />
          </button>
        </dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="annualizedTone" data-test="returns-annualized">
          {{ annualizedText }}
        </dd>
      </div>
    </dl>

    <div
      v-if="help"
      class="fixed inset-0 z-50 flex items-center justify-center bg-ink/40 px-5 backdrop-blur-sm"
      data-test="metric-help"
      @click.self="helpKey = null"
    >
      <div role="dialog" aria-modal="true" :aria-label="`${help.label}计算方法`" class="w-full max-w-sm rounded-2xl bg-white p-5 shadow-2xl">
        <div class="flex items-start justify-between gap-3">
          <h3 class="text-base font-semibold text-ink" data-test="metric-help-title">{{ help.label }}</h3>
          <button
            type="button"
            class="-mr-1 -mt-1 flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-slate-100 hover:text-ink cursor-pointer"
            aria-label="关闭"
            data-test="metric-help-close"
            @click="helpKey = null"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <p class="mt-4 rounded-xl bg-slate-50 px-3 py-2.5 text-xs text-ink" data-test="metric-help-formula">
          {{ help.formula }}
        </p>
        <p class="mt-3 text-xs leading-relaxed text-ink-soft" data-test="metric-help-desc">{{ help.desc }}</p>
      </div>
    </div>

    <p v-if="hasForeign" class="relative mt-3 text-xs text-ink-faint">
      含外币条目：组合市值按录入币种面值计入，未做汇率换算。
    </p>
  </section>
</template>
