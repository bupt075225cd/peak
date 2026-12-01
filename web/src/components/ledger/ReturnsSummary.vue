<script setup lang="ts">
import { computed } from 'vue'
import { Eye, EyeOff } from 'lucide-vue-next'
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
      <span class="rounded-full bg-white/60 px-3 py-1 text-xs text-ink-soft">投资理财口径</span>
    </div>

    <p
      class="relative mt-4 text-[42px] font-semibold leading-none tracking-tight text-ledger-ink tabular-nums"
      data-test="returns-asset"
    >
      {{ assetText }}
    </p>

    <dl class="relative mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="text-xs text-ink-soft">累计收益</dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="cumulativeTone" data-test="returns-cumulative">
          {{ cumulativeText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="text-xs text-ink-soft">时间加权收益率</dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="twrTone" data-test="returns-twr">
          {{ twrText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="text-xs text-ink-soft">资金加权收益率</dt>
        <dd class="mt-1 text-base font-semibold tabular-nums" :class="mwrTone" data-test="returns-mwr">
          {{ mwrText }}
        </dd>
      </div>
      <div class="rounded-xl bg-white/55 px-4 py-3">
        <dt class="text-xs text-ink-soft">年化收益率</dt>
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
