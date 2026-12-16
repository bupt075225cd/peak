<script setup lang="ts">
import { computed } from 'vue'
import { Eye, EyeOff, ShieldCheck } from 'lucide-vue-next'
import type { LedgerSummaryView } from '../../api/ledger'
import { debtRatio, formatCents, formatDate, formatPercent, MONEY_MASK } from '../../utils/money'

const props = defineProps<{
  view: LedgerSummaryView
  // 全量总资产：主金额可能排除固定资产，净资产与负债率仍按全部资产口径算。
  fullTotalAssetCents: number
  updatedAt: string
  hasForeign: boolean
  hidden: boolean
}>()

const emit = defineEmits<{
  (e: 'update:excludeFixed', value: boolean): void
  (e: 'toggle-hidden'): void
}>()

// 排除固定资产时主金额是「总资产 - 固定资产」，标题同步改成「资产汇总」。
const totalText = computed(() => (props.hidden ? MONEY_MASK : formatCents(props.view.totalAssetCents)))
const netAssetCents = computed(() => props.fullTotalAssetCents - props.view.totalLiabilityCents)
const netText = computed(() => (props.hidden ? MONEY_MASK : formatCents(netAssetCents.value)))
const ratio = computed(() => debtRatio(props.view.totalLiabilityCents, props.fullTotalAssetCents))
const ratioText = computed(() => (props.hidden ? MONEY_MASK : formatPercent(ratio.value)))
const ratioWidth = computed(() => {
  if (props.hidden) return '0%'
  return `${Math.min(Math.round(ratio.value * 100), 100)}%`
})
</script>

<template>
  <section
    class="relative flex h-full flex-col overflow-hidden rounded-3xl border border-white/10 bg-gradient-to-br from-[#1E2A44] via-[#26375C] to-[#3C4179] p-6 text-white shadow-[0_24px_55px_-26px_rgba(30,42,68,0.75)] sm:p-7"
    data-test="summary-card"
  >
    <div class="pointer-events-none absolute -right-20 -top-24 h-64 w-64 rounded-full bg-[#A9A3D4]/25 blur-3xl" />
    <div class="pointer-events-none absolute -bottom-24 -left-16 h-56 w-56 rounded-full bg-[#63C6A5]/10 blur-3xl" />

    <div class="relative flex items-start justify-between gap-4">
      <div class="flex items-center gap-1.5">
        <h2 class="text-sm font-medium text-white/75" data-test="ledger-total-title">
          {{ view.excludeFixed ? '资产汇总' : '总资产（元）' }}
        </h2>
        <button
          type="button"
          class="rounded-lg p-1.5 text-white/65 transition-colors hover:bg-white/10 hover:text-white cursor-pointer"
          :aria-label="hidden ? '显示金额' : '隐藏金额'"
          data-test="ledger-eye"
          @click="emit('toggle-hidden')"
        >
          <EyeOff v-if="hidden" class="h-4 w-4" />
          <Eye v-else class="h-4 w-4" />
        </button>
      </div>

      <div class="flex items-center gap-2">
        <span class="text-xs text-white/65">排除固定资产</span>
        <button
          type="button"
          role="switch"
          :aria-checked="view.excludeFixed"
          class="relative h-6 w-11 rounded-full transition-colors duration-200 cursor-pointer"
          :class="view.excludeFixed ? 'bg-white' : 'bg-white/20 ring-1 ring-inset ring-white/20'"
          data-test="exclude-fixed"
          @click="emit('update:excludeFixed', !view.excludeFixed)"
        >
          <span
            class="absolute top-0.5 h-5 w-5 rounded-full shadow transition-all duration-200"
            :class="view.excludeFixed ? 'left-[22px] bg-ledger-ink' : 'left-0.5 bg-white'"
          />
        </button>
      </div>
    </div>

    <div class="relative mt-6">
      <p
        class="text-[34px] font-semibold leading-none tracking-tight text-white tabular-nums transition-opacity sm:text-[40px] xl:text-[44px]"
        data-test="ledger-total"
      >
        {{ totalText }}
      </p>
      <p class="mt-3.5 flex flex-wrap items-center gap-2 text-xs text-white/50">
        <span>{{ formatDate(updatedAt) }} 更新</span>
        <span v-if="hasForeign" class="rounded-full bg-white/10 px-2.5 py-0.5 text-[11px] text-white/75 ring-1 ring-inset ring-white/10">
          含外币，按面值计入
        </span>
      </p>
    </div>

    <div class="relative mt-auto pt-6">
      <div class="grid grid-cols-2 gap-3 border-t border-white/10 pt-5">
        <div class="rounded-2xl bg-white/[0.07] p-4 ring-1 ring-inset ring-white/10">
          <p class="text-xs text-white/60">净资产</p>
          <p
            class="mt-1.5 text-xl font-semibold tabular-nums"
            :class="netAssetCents < 0 && !hidden ? 'text-[#FFB3A8]' : 'text-white'"
            data-test="ledger-net"
          >
            {{ netText }}
          </p>
        </div>
        <div class="rounded-2xl bg-white/[0.07] p-4 ring-1 ring-inset ring-white/10">
          <p class="text-xs text-white/60">负债率</p>
          <p
            class="mt-1.5 text-xl font-semibold tabular-nums"
            :class="ratio > 0.6 ? 'text-[#FFB3A8]' : 'text-[#8FE0C9]'"
          >
            {{ ratioText }}
          </p>
          <div class="mt-2.5 h-1.5 overflow-hidden rounded-full bg-white/15">
            <div
              class="h-full rounded-full transition-all duration-500"
              :style="{ width: ratioWidth, backgroundColor: ratio > 0.6 ? '#FFB3A8' : '#8FE0C9' }"
            />
          </div>
        </div>
      </div>

      <p class="mt-5 inline-flex items-center gap-1.5 rounded-full bg-white/[0.08] px-3 py-1.5 text-[11px] text-white/70 ring-1 ring-inset ring-white/10">
        <ShieldCheck class="h-3.5 w-3.5 text-[#8FE0C9]" />
        金额已加密存储，仅你本人可见
      </p>
    </div>
  </section>
</template>
