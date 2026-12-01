<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import { formatCents, parseAmountToCents } from '../../utils/money'
import { todayISODate } from '../../utils/returns'
import type { AdjustReason } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  saving: boolean
  error: string
  /** 当前投资理财合计：用于一键带入，减少手抄。 */
  suggestCents: number
  /** 已存在的估值日期：用于提示同日覆盖。 */
  existingDates: string[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: { value_date: string; value_cents: number; reason: AdjustReason }): void
}>()

const valueDate = ref(todayISODate())
const reason = ref<AdjustReason>('missing_quote')
const amountInput = ref('')
const localError = ref('')
const today = todayISODate()

const amountCents = computed(() => parseAmountToCents(amountInput.value))
const canSubmit = computed(() => !props.saving && !!amountCents.value && !!valueDate.value)
const overwrite = computed(() => props.existingDates.includes(valueDate.value))
const message = computed(() => localError.value || props.error)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    valueDate.value = todayISODate()
    reason.value = 'missing_quote'
    amountInput.value = props.suggestCents > 0 ? formatCents(props.suggestCents) : ''
    localError.value = ''
  },
  { immediate: true },
)

// 建议值是异步拉取的：弹层打开后再到达时，只在金额仍为空时补填。
watch(
  () => props.suggestCents,
  (cents) => {
    if (props.open && cents > 0 && !amountInput.value) amountInput.value = formatCents(cents)
  },
)

function fillSuggested() {
  if (props.suggestCents > 0) amountInput.value = formatCents(props.suggestCents)
}

function submit() {
  if (!valueDate.value) {
    localError.value = '请选择日期'
    return
  }
  if (valueDate.value > today) {
    localError.value = '日期不能晚于今天'
    return
  }
  if (!amountCents.value) {
    localError.value = '请输入大于 0 且最多两位小数的金额'
    return
  }
  localError.value = ''
  emit('submit', { value_date: valueDate.value, value_cents: amountCents.value, reason: reason.value })
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="valuation-dialog"
    @click.self="emit('close')"
  >
    <div class="w-full max-w-md rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">手工校准组合市值</h2>
      </div>

      <p class="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        仅用于兜底：行情缺失、场外基金净值未确认或特殊资产无法取价时，
        用<strong class="text-ink">所选那一天</strong>的实际市值覆盖自动计算结果；同日重复提交会覆盖。
      </p>

      <label class="mt-5 block">
        <span class="text-sm text-ink-soft">日期</span>
        <input
          v-model="valueDate"
          type="date"
          :max="today"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-base text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="valuation-date"
        />
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">校准原因</span>
        <select
          v-model="reason"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-base text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="valuation-reason"
        >
          <option value="missing_quote">行情缺失</option>
          <option value="pending_nav">场外净值未确认</option>
          <option value="special_asset">特殊资产无法取价</option>
          <option value="other">其他</option>
        </select>
      </label>

      <label class="mt-4 block">
        <span class="flex items-center justify-between text-sm text-ink-soft">
          <span>组合市值</span>
          <button
            v-if="suggestCents > 0"
            type="button"
            class="text-xs text-ledger-ink hover:underline cursor-pointer"
            data-test="valuation-fill-suggest"
            @click="fillSuggested"
          >
            填入当前合计 {{ formatCents(suggestCents) }}
          </button>
        </span>
        <div class="mt-2 flex items-center rounded-2xl bg-[#F5F6F8] px-4 py-3.5 focus-within:bg-white focus-within:ring-1 focus-within:ring-ledger-ink/30">
          <input
            v-model="amountInput"
            inputmode="decimal"
            placeholder="点击输入金额"
            class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
            data-test="valuation-amount"
          />
          <span class="ml-2 text-sm text-ink-faint">元</span>
        </div>
      </label>

      <p v-if="overwrite" class="mt-3 text-xs text-ledger-up" data-test="valuation-overwrite-hint">
        该日期已有记录，保存将覆盖原市值。
      </p>
      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="valuation-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-primary py-3.5 text-base font-medium text-white transition-colors hover:bg-primary-light disabled:cursor-not-allowed disabled:bg-[#BFD7FB]"
        :disabled="!canSubmit"
        data-test="valuation-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : overwrite ? '覆盖并保存' : '保存记录' }}
      </button>
    </div>
  </div>
</template>
