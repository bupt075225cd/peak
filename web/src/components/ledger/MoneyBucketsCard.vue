<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ChevronRight } from 'lucide-vue-next'
import type { LedgerMoneyBucket } from '../../api/ledger'
import { formatCents, MONEY_MASK } from '../../utils/money'
import MetricHelp from './MetricHelp.vue'

// 四笔钱配置：活钱 / 稳健 / 长期三根期限柱 + 保险保障行。
const props = defineProps<{
  buckets: LedgerMoneyBucket[]
  hidden: boolean
}>()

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

function barHeight(amount: number): string {
  if (amount <= 0 || maxAmount.value <= 0) return '0%'
  return `${Math.max(4, Math.round((amount / maxAmount.value) * 100))}%`
}

function amountText(amount: number): string {
  return props.hidden ? MONEY_MASK : formatCents(amount)
}
</script>

<template>
  <section
    class="flex h-full flex-col rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_10px_30px_-24px_rgba(30,42,68,0.35)] sm:p-6"
    data-test="money-buckets"
  >
    <h2 class="text-base font-semibold text-ink">四笔钱配置</h2>

    <div class="mt-5 grid flex-1 grid-cols-3 gap-2 sm:gap-4">
      <div
        v-for="column in columns"
        :key="column.key"
        class="flex flex-col items-center"
        :data-test="`money-bucket-${column.key}`"
      >
        <div class="flex items-center gap-0.5">
          <span class="text-sm font-medium" :style="{ color: column.color }">{{ column.label }}</span>
          <MetricHelp
            :test-key="`money-${column.key}`"
            :label="column.label"
            :formula="column.range"
            :desc="column.desc"
            :align="column.key === 'long' ? 'right' : 'left'"
          />
        </div>
        <p
          class="mt-2 text-center text-sm font-semibold tabular-nums text-ink"
          :data-test="`money-bucket-amount-${column.key}`"
        >
          {{ amountText(column.amount) }} 元
        </p>
        <div class="mt-5 flex h-36 w-full items-end justify-center sm:h-40">
          <div class="flex h-full w-[72%] items-end overflow-hidden rounded-t-md bg-[#F3F4F6]">
            <div
              class="w-full rounded-t-md transition-all duration-500"
              :style="{ height: barHeight(column.amount), backgroundColor: column.color }"
              :data-test="`money-bucket-bar-${column.key}`"
            />
          </div>
        </div>
        <p class="mt-2 text-center text-xs text-ink-faint">{{ column.range }}</p>
      </div>
    </div>

    <RouterLink
      to="/ledger/items?category=investment"
      class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white px-4 py-3 transition-colors hover:border-slate-300"
      data-test="money-bucket-insurance"
    >
      <div class="flex items-center gap-2">
        <span class="text-sm font-medium text-[#A5814C]">保险</span>
        <span
          class="text-sm font-semibold tabular-nums text-ink"
          data-test="money-bucket-amount-insurance"
        >
          {{ amountText(insuranceAmount) }} 元
        </span>
      </div>
      <div class="flex items-center gap-1.5">
        <span
          v-for="tag in INSURANCE_TAGS"
          :key="tag"
          class="rounded-full bg-[#EEF5F2] px-2.5 py-1 text-[11px] text-[#5C8A7B]"
        >
          {{ tag }}
        </span>
        <ChevronRight class="h-4 w-4 text-ink-faint" />
      </div>
    </RouterLink>
  </section>
</template>
