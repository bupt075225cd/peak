<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ChevronRight, Shield } from 'lucide-vue-next'
import type { LedgerMoneyBucket } from '../../api/ledger'
import { formatCents, formatPercent, MONEY_MASK, share } from '../../utils/money'
import MetricHelp from './MetricHelp.vue'

// 四笔钱配置：活钱 / 稳健 / 长期三根期限柱 + 保险保障行。
const props = withDefaults(
  defineProps<{
    buckets: LedgerMoneyBucket[]
    hidden: boolean
    totalAssetCents?: number
  }>(),
  { totalAssetCents: 0 },
)

interface BucketConfig {
  key: 'cash' | 'stable' | 'long'
  label: string
  color: string
  range: string
  desc: string
}

const BUCKET_CONFIGS: BucketConfig[] = [
  {
    key: 'cash',
    label: '活钱',
    color: '#E58B8B',
    range: '1 年以内',
    desc: '用于打理零花钱，应对日常开支充当备用金。这笔钱随时可能会被用到，因此安全性高，能够随用随取，比起收益要更为重要。通常选择方便取用的货币基金，如余额宝、朝朝宝等。',
  },
  {
    key: 'stable',
    label: '稳健',
    color: '#55B4D0',
    range: '1~5 年',
    desc: '用于打理未来 1~3 年内有具体用途的钱，比如买车、买房、旅游等。根据要用到的时间搭配好合适的产品，同时愿意承受一定波动，换取比「活钱」稍高的收益。适合偏好稳健投资，风险承受能力中等的人。通常选择债券基金、稳健组合等。',
  },
  {
    key: 'long',
    label: '长期',
    color: '#5B61AC',
    range: '5 年以上',
    desc: '留好保险、活钱和稳健要用的钱，就可以将剩下的部分进行长期投资，以满足自己的长期用钱需要，比如养老、子女教育等。用 5 年以上的闲置资金进行投资，力争高收益。通常选择指数基金等。',
  },
]

const INSURANCE_TAGS = ['意外', '医疗', '重疾', '寿险']

const bucketMap = computed(() => {
  const map = new Map<string, LedgerMoneyBucket>()
  for (const bucket of props.buckets) map.set(bucket.key, bucket)
  return map
})

function amountOf(key: string): number {
  return bucketMap.value.get(key)?.amount_cents ?? 0
}

const columns = computed(() => BUCKET_CONFIGS.map((config) => ({ ...config, amount: amountOf(config.key) })))
const maxAmount = computed(() => Math.max(...columns.value.map((column) => column.amount), 0))
const insuranceAmount = computed(() => amountOf('insurance'))
const insuranceCount = computed(() => bucketMap.value.get('insurance')?.count ?? 0)
const hasShare = computed(() => props.totalAssetCents > 0)

function barHeight(amount: number): string {
  if (amount <= 0 || maxAmount.value <= 0) return '0%'
  return `${Math.max(4, Math.round((amount / maxAmount.value) * 100))}%`
}

function amountText(amount: number): string {
  return props.hidden ? MONEY_MASK : formatCents(amount)
}

function shareText(amount: number): string {
  if (!hasShare.value) return ''
  return props.hidden ? MONEY_MASK : formatPercent(share(amount, props.totalAssetCents))
}
</script>

<template>
  <section
    class="flex h-full flex-col rounded-3xl border border-slate-200/70 bg-white p-6 shadow-[0_20px_45px_-32px_rgba(30,42,68,0.4)] sm:p-7"
    data-test="money-buckets"
  >
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div>
        <h2 class="text-base font-semibold text-ink">四笔钱配置</h2>
        <p class="mt-1 text-xs text-ink-faint">按用钱期限把资产分成四笔，查看每笔钱的储备情况</p>
      </div>
    </div>

    <div class="mt-5 grid flex-1 grid-cols-3 gap-3 sm:gap-4">
      <div
        v-for="column in columns"
        :key="column.key"
        class="flex min-w-0 flex-col rounded-2xl border border-slate-100 bg-slate-50/70 px-2.5 py-4 sm:px-4"
        :data-test="`money-bucket-${column.key}`"
      >
        <div class="flex items-center justify-center gap-0.5">
          <span class="h-2 w-2 rounded-full" :style="{ backgroundColor: column.color }" />
          <span class="ml-1 text-sm font-medium" :style="{ color: column.color }">{{ column.label }}</span>
          <MetricHelp
            :test-key="`money-${column.key}`"
            :label="column.label"
            :formula="column.range"
            :desc="column.desc"
            :align="column.key === 'long' ? 'right' : 'left'"
          />
        </div>
        <p
          class="mt-2.5 text-center text-sm font-semibold tabular-nums text-ink"
          :data-test="`money-bucket-amount-${column.key}`"
        >
          {{ amountText(column.amount) }}
          <span class="text-[11px] font-normal text-ink-faint">元</span>
        </p>
        <p v-if="hasShare" class="mt-1 text-center text-[11px] tabular-nums text-ink-faint">
          占资产 {{ shareText(column.amount) }}
        </p>
        <div class="mt-auto flex h-32 items-end justify-center pt-4 sm:h-40">
          <div class="flex h-full w-10 items-end overflow-hidden rounded-t-lg bg-white/90 ring-1 ring-inset ring-slate-200/60 sm:w-12">
            <div
              class="w-full rounded-t-lg transition-all duration-500"
              :style="{ height: barHeight(column.amount), backgroundColor: column.color }"
              :data-test="`money-bucket-bar-${column.key}`"
            />
          </div>
        </div>
        <p class="mt-2.5 text-center text-xs text-ink-faint">{{ column.range }}</p>
      </div>
    </div>

    <RouterLink
      to="/ledger/money-config"
      class="mt-5 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#E8DFD2] bg-[#FBF8F3] px-4 py-3.5 transition-colors hover:border-[#D9CBB5] hover:bg-[#F8F3EA]"
      data-test="money-bucket-insurance"
    >
      <div class="flex items-center gap-2.5">
        <span class="flex h-8 w-8 items-center justify-center rounded-xl bg-white text-[#A5814C] ring-1 ring-inset ring-[#E8DFD2]">
          <Shield class="h-4 w-4" />
        </span>
        <div>
          <span class="text-sm font-medium text-[#8F6F3E]">保险</span>
          <p class="text-sm font-semibold tabular-nums text-ink" data-test="money-bucket-amount-insurance">
            {{ amountText(insuranceAmount) }}
            <span class="text-[11px] font-normal text-ink-faint">元</span>
          </p>
          <p class="text-[11px] text-ink-faint" data-test="money-bucket-insurance-count">
            共 {{ insuranceCount }} 项，每年保费
          </p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-1.5">
        <span
          v-for="tag in INSURANCE_TAGS"
          :key="tag"
          class="rounded-full bg-white/80 px-2.5 py-1 text-[11px] text-[#8C7552] ring-1 ring-inset ring-[#E8DFD2]"
        >
          {{ tag }}
        </span>
        <ChevronRight class="h-4 w-4 text-[#B6A17D]" />
      </div>
    </RouterLink>
  </section>
</template>
