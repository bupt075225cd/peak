<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import MemberAvatarPicker from './MemberAvatarPicker.vue'
import { formatCents, parseAmountToCents } from '../../utils/money'
import { formatScaled, parseScaled, shareUnit, sharesAligned, todayISODate } from '../../utils/returns'
import type { LedgerMember, LedgerTrade, PortfolioAsset, TradeDirection, TradeInput, TradeRiskType } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  assets: PortfolioAsset[]
  trades: LedgerTrade[]
  members: LedgerMember[]
  saving: boolean
  error: string
  defaultAssetId?: number
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: TradeInput): void
  (e: 'need-asset'): void
  (e: 'create-member', name: string): void
}>()

const assetId = ref(0)
const direction = ref<TradeDirection>('buy')
const tradeDate = ref(todayISODate())
const sharesInput = ref('')
const priceInput = ref('')
const feeInput = ref('')
const note = ref('')
const riskType = ref<TradeRiskType>('long')
const memberId = ref<number | null>(null)
const unknownPrice = ref(false)
const localError = ref('')
const duplicateArmed = ref(false)
const today = todayISODate()

const activeAssets = computed(() => props.assets.filter((item) => !item.archived))
const asset = computed(() => activeAssets.value.find((item) => item.id === assetId.value) ?? null)
const isOtcFund = computed(() => asset.value?.kind === 'fund_otc')
const unit = computed(() => (asset.value ? shareUnit(asset.value.kind) : '份'))

const sharesScaled = computed(() => parseScaled(sharesInput.value))
const priceScaled = computed(() => (unknownPrice.value ? 0 : parseScaled(priceInput.value)))
const feeCents = computed(() => (feeInput.value.trim() ? parseAmountToCents(feeInput.value) : 0))

const estimateCents = computed(() => {
  if (!sharesScaled.value || !priceScaled.value) return 0
  return Math.round((sharesScaled.value * priceScaled.value) / 1_000_000)
})

/** 该交易日可卖份额：同日多笔按录入顺序，买入当日即可卖出。 */
const availableScaled = computed(() => {
  if (!asset.value) return 0
  let held = 0
  for (const trade of props.trades) {
    if (trade.asset_id !== asset.value.id || trade.status !== 'confirmed' || trade.trade_date > tradeDate.value) continue
    held += trade.direction === 'buy' ? trade.shares_scaled : -trade.shares_scaled
  }
  return Math.max(held, 0)
})

const duplicate = computed(() =>
  props.trades.some(
    (trade) =>
      trade.status === 'confirmed' &&
      trade.asset_id === assetId.value &&
      trade.trade_date === tradeDate.value &&
      trade.direction === direction.value &&
      trade.shares_scaled === sharesScaled.value &&
      trade.price_scaled === priceScaled.value,
  ),
)

const canSubmit = computed(() => !props.saving && !!asset.value && !!sharesScaled.value && !!tradeDate.value)

const message = computed(() => localError.value || props.error)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    const first = props.defaultAssetId
      ? activeAssets.value.find((item) => item.id === props.defaultAssetId)
      : activeAssets.value[0]
    assetId.value = first?.id ?? 0
    direction.value = 'buy'
    tradeDate.value = todayISODate()
    sharesInput.value = ''
    priceInput.value = ''
    feeInput.value = ''
    note.value = ''
    riskType.value = 'long'
    memberId.value = null
    unknownPrice.value = false
    localError.value = ''
    duplicateArmed.value = false
  },
  { immediate: true },
)

watch([assetId, direction, tradeDate, sharesInput, priceInput], () => {
  duplicateArmed.value = false
})

watch(isOtcFund, (value) => {
  if (!value) unknownPrice.value = false
})

function submit() {
  if (!asset.value) {
    localError.value = '请选择资产'
    return
  }
  if (!tradeDate.value) {
    localError.value = '请选择交易日期'
    return
  }
  if (tradeDate.value > today) {
    localError.value = '交易日期不能晚于今天'
    return
  }
  if (!sharesScaled.value || !sharesAligned(sharesScaled.value, asset.value.kind)) {
    localError.value =
      asset.value.kind === 'fund_otc' ? '数量需大于 0，最多两位小数' : '数量需为大于 0 的整数'
    return
  }
  if (!unknownPrice.value && !priceScaled.value) {
    localError.value = '请输入成交价格'
    return
  }
  if (feeInput.value.trim() && feeCents.value == null) {
    localError.value = '费用格式不正确'
    return
  }
  if (unknownPrice.value && feeCents.value) {
    localError.value = '按净值成交的交易请在确认后补录费用'
    return
  }
  if (direction.value === 'sell' && sharesScaled.value > availableScaled.value) {
    localError.value = `超过该日可卖数量 ${formatScaled(availableScaled.value)} ${unit.value}`
    return
  }
  if (duplicate.value && !duplicateArmed.value) {
    duplicateArmed.value = true
    localError.value = '疑似重复记录，再点一次保存确认'
    return
  }
  localError.value = ''
  emit('submit', {
    asset_id: asset.value.id,
    trade_date: tradeDate.value,
    direction: direction.value,
    shares_scaled: sharesScaled.value,
    price_scaled: unknownPrice.value ? 0 : priceScaled.value ?? 0,
    fee_cents: feeCents.value ?? 0,
    note: note.value.trim(),
    risk_type: riskType.value,
    unknown_price: unknownPrice.value,
    member_id: memberId.value,
  })
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="trade-dialog"
    @click.self="emit('close')"
  >
    <div class="max-h-[92vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">记录交易</h2>
      </div>

      <template v-if="!activeAssets.length">
        <p class="mt-6 rounded-xl bg-slate-50 px-4 py-3 text-sm text-ink-soft">还没有资产，先添加一个标的。</p>
        <button
          type="button"
          class="mt-4 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white"
          data-test="trade-need-asset"
          @click="emit('need-asset')"
        >
          去添加资产
        </button>
      </template>

      <template v-else>
        <label class="mt-5 block">
          <span class="text-sm text-ink-soft">资产</span>
          <select
            v-model.number="assetId"
            class="ledger-input mt-2 w-full text-base"
            data-test="trade-asset"
          >
            <option v-for="item in activeAssets" :key="item.id" :value="item.id">
              {{ item.symbol }} · {{ item.alias }}
            </option>
          </select>
        </label>

        <div class="mt-4 grid grid-cols-2 gap-2 rounded-2xl bg-ledger-input p-1">
          <button
            type="button"
            class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
            :class="direction === 'buy' ? 'bg-white font-semibold text-ledger-up shadow-sm' : 'text-ink-soft'"
            data-test="trade-direction-buy"
            @click="direction = 'buy'"
          >
            买入
          </button>
          <button
            type="button"
            class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
            :class="direction === 'sell' ? 'bg-white font-semibold text-ledger-down shadow-sm' : 'text-ink-soft'"
            data-test="trade-direction-sell"
            @click="direction = 'sell'"
          >
            卖出
          </button>
        </div>

        <div class="mt-4">
          <span class="text-sm text-ink-soft">交易类型</span>
          <div class="mt-2 grid grid-cols-2 gap-2">
            <button
              type="button"
              class="rounded-xl border py-2.5 text-sm transition-colors cursor-pointer"
              :class="riskType === 'stable' ? 'border-ledger-ink bg-ledger-ink/5 font-semibold text-ledger-ink' : 'border-slate-200 text-ink-soft'"
              data-test="trade-risk-stable"
              @click="riskType = 'stable'"
            >
              稳健
            </button>
            <button
              type="button"
              class="rounded-xl border py-2.5 text-sm transition-colors cursor-pointer"
              :class="riskType === 'long' ? 'border-ledger-ink bg-ledger-ink/5 font-semibold text-ledger-ink' : 'border-slate-200 text-ink-soft'"
              data-test="trade-risk-long"
              @click="riskType = 'long'"
            >
              长期
            </button>
          </div>
        </div>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">交易日期</span>
          <input
            v-model="tradeDate"
            type="date"
            :max="today"
            class="ledger-input mt-2 w-full text-base"
            data-test="trade-date"
          />
        </label>

        <div class="mt-4 grid grid-cols-2 gap-3">
          <label class="block">
            <span class="flex items-center justify-between text-sm text-ink-soft">
              <span>数量</span>
              <span v-if="direction === 'sell'" class="text-[11px] text-ink-faint" data-test="trade-available">
                可卖 {{ formatScaled(availableScaled) }}
              </span>
            </span>
            <div class="ledger-field mt-2 flex items-center">
              <input
                v-model="sharesInput"
                inputmode="decimal"
                placeholder="0"
                class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
                data-test="trade-shares"
              />
              <span class="ml-2 text-sm text-ink-faint">{{ unit }}</span>
            </div>
          </label>
          <label class="block">
            <span class="text-sm text-ink-soft">成交价</span>
            <div
              class="ledger-field mt-2"
              :class="unknownPrice ? 'bg-slate-100' : ''"
            >
              <input
                v-model="priceInput"
                inputmode="decimal"
                placeholder="0.0000"
                :disabled="unknownPrice"
                class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint disabled:cursor-not-allowed disabled:text-ink-faint"
                data-test="trade-price"
              />
              <span class="ml-2 text-sm text-ink-faint">元</span>
            </div>
          </label>
        </div>

        <label v-if="isOtcFund" class="mt-3 flex items-center gap-2 text-sm text-ink-soft">
          <input v-model="unknownPrice" type="checkbox" class="h-4 w-4 rounded" data-test="trade-unknown-price" />
          按当日净值成交（T+1 自动确认净值）
        </label>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">费用（可选）</span>
          <div class="ledger-field mt-2 flex items-center">
            <input
              v-model="feeInput"
              inputmode="decimal"
              placeholder="佣金/印花税/申赎费，留空按 0 计"
              class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
              data-test="trade-fee"
            />
            <span class="ml-2 text-sm text-ink-faint">元</span>
          </div>
        </label>

        <div class="mt-4">
          <MemberAvatarPicker
            :model-value="memberId"
            :members="members"
            @update:model-value="memberId = $event"
            @create-member="emit('create-member', $event)"
          />
        </div>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">备注（可选，请勿填写证件号/卡号）</span>
          <input
            v-model="note"
            maxlength="200"
            placeholder="如：定投 / 调仓"
            class="ledger-input mt-2 w-full text-sm"
            data-test="trade-note"
          />
        </label>

        <p v-if="estimateCents" class="mt-4 text-xs text-ink-soft" data-test="trade-estimate">
          预估金额 {{ formatCents(estimateCents) }} 元
          <span v-if="feeCents" class="text-ink-faint">（含费用 {{ formatCents(feeCents ?? 0) }} 元）</span>
        </p>
        <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="trade-error">{{ message }}</p>

        <button
          type="button"
          class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
          :disabled="!canSubmit"
          data-test="trade-submit"
          @click="submit"
        >
          {{ saving ? '保存中…' : duplicateArmed ? '仍然保存' : '保存交易' }}
        </button>
      </template>
    </div>
  </div>
</template>
