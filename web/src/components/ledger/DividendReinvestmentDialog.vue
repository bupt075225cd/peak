<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import MemberAvatarPicker from './MemberAvatarPicker.vue'
import { formatCents } from '../../utils/money'
import { formatScaled, parseScaled, shareUnit, sharesAligned, todayISODate } from '../../utils/returns'
import type { DividendReinvestmentInput, LedgerMember, PortfolioAsset } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  assets: PortfolioAsset[]
  members: LedgerMember[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: DividendReinvestmentInput): void
  (e: 'create-member', name: string): void
}>()

const assetId = ref(0)
const adjustDate = ref(todayISODate())
const sharesInput = ref('')
const priceInput = ref('')
const note = ref('红利再投资')
const memberId = ref<number | null>(null)
const localError = ref('')
const today = todayISODate()

const activeAssets = computed(() =>
  props.assets.filter((item) => !item.archived && item.kind !== 'cash'),
)
const asset = computed(() => activeAssets.value.find((item) => item.id === assetId.value) ?? null)
const unit = computed(() => (asset.value ? shareUnit(asset.value.kind) : '份'))
const sharesScaled = computed(() => parseScaled(sharesInput.value))
const priceScaled = computed(() => parseScaled(priceInput.value))
const estimateCents = computed(() => {
  if (!sharesScaled.value || !priceScaled.value) return 0
  return Math.round((sharesScaled.value * priceScaled.value) / 1_000_000)
})
const message = computed(() => localError.value || props.error)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    assetId.value = activeAssets.value[0]?.id ?? 0
    adjustDate.value = todayISODate()
    sharesInput.value = ''
    priceInput.value = ''
    note.value = '红利再投资'
    memberId.value = null
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  if (!asset.value) {
    localError.value = '请选择资产'
    return
  }
  if (!adjustDate.value) {
    localError.value = '请选择确认日期'
    return
  }
  if (adjustDate.value > today) {
    localError.value = '确认日期不能晚于今天'
    return
  }
  if (!sharesScaled.value || !sharesAligned(sharesScaled.value, asset.value.kind)) {
    localError.value =
      asset.value.kind === 'fund_otc' ? '份额需大于 0，最多两位小数' : '份额需为大于 0 的整数'
    return
  }
  if (priceInput.value.trim() && !priceScaled.value) {
    localError.value = '净值格式不正确，最多四位小数'
    return
  }
  localError.value = ''
  emit('submit', {
    symbol: asset.value.symbol,
    adjust_date: adjustDate.value,
    shares_scaled: sharesScaled.value,
    price_scaled: priceScaled.value ?? 0,
    note: note.value.trim(),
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
    data-test="reinvest-dialog"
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
        <h2 class="text-lg font-semibold text-ink">红利再投资</h2>
      </div>

      <p class="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        填写确认日期与分红所得份额，系统按确认日净值自动折算金额，并同时生成一笔现金分红与一笔买入交易，不改变现金余额。
      </p>

      <template v-if="!activeAssets.length">
        <p class="mt-6 rounded-xl bg-slate-50 px-4 py-3 text-sm text-ink-soft">还没有可用的基金或股票资产，先添加一个标的。</p>
      </template>

      <template v-else>
        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">基金 / 资产</span>
          <select
            v-model.number="assetId"
            class="ledger-input mt-2 w-full text-base"
            data-test="reinvest-symbol"
          >
            <option v-for="item in activeAssets" :key="item.id" :value="item.id">
              {{ item.symbol }} · {{ item.alias }}
            </option>
          </select>
        </label>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">确认日期</span>
          <input
            v-model="adjustDate"
            type="date"
            :max="today"
            class="ledger-input mt-2 w-full text-base"
            data-test="reinvest-date"
          />
        </label>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">分红所得份额</span>
          <div class="ledger-field mt-2 flex items-center">
            <input
              v-model="sharesInput"
              inputmode="decimal"
              placeholder="0"
              class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
              data-test="reinvest-shares"
            />
            <span class="ml-2 text-sm text-ink-faint">{{ unit }}</span>
          </div>
        </label>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">净值（可选，留空按确认日净值自动取数）</span>
          <div class="ledger-field mt-2 flex items-center">
            <input
              v-model="priceInput"
              inputmode="decimal"
              placeholder="留空自动获取"
              class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
              data-test="reinvest-price"
            />
            <span class="ml-2 text-sm text-ink-faint">元</span>
          </div>
        </label>

        <p v-if="estimateCents" class="mt-3 text-xs text-ink-soft" data-test="reinvest-estimate">
          预计分红金额 {{ formatCents(estimateCents) }} 元（份额 {{ formatScaled(sharesScaled ?? 0) }}）
        </p>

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
            placeholder="如：2025 年度红利再投资"
            class="ledger-input mt-2 w-full text-sm"
            data-test="reinvest-note"
          />
        </label>

        <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="reinvest-error">{{ message }}</p>

        <button
          type="button"
          class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
          :disabled="saving"
          data-test="reinvest-submit"
          @click="submit"
        >
          {{ saving ? '保存中…' : '保存记录' }}
        </button>
      </template>
    </div>
  </div>
</template>
