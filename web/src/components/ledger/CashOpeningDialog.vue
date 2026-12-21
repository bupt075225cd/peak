<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import { formatCents, parseNonNegativeAmountToCents } from '../../utils/money'
import { todayISODate } from '../../utils/returns'
import type { CashAccount } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  saving: boolean
  error: string
  current: CashAccount | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: CashAccount): void
}>()

const openingDate = ref(todayISODate())
const amountInput = ref('')
const localError = ref('')
const today = todayISODate()

const amountCents = computed(() =>
  amountInput.value.trim() ? parseNonNegativeAmountToCents(amountInput.value) : 0,
)
const isEdit = computed(() => !!props.current?.opening_date)
const message = computed(() => localError.value || props.error)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    openingDate.value = props.current?.opening_date || todayISODate()
    amountInput.value = props.current?.opening_cents ? formatCents(props.current.opening_cents) : ''
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  if (!openingDate.value) {
    localError.value = '请选择日期'
    return
  }
  if (openingDate.value > today) {
    localError.value = '日期不能晚于今天'
    return
  }
  if (amountCents.value == null || amountCents.value < 0) {
    localError.value = '请输入不小于 0 的金额'
    return
  }
  localError.value = ''
  emit('submit', { currency: 'CNY', opening_date: openingDate.value, opening_cents: amountCents.value })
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
    data-test="cash-opening-dialog"
    @click.self="emit('close')"
  >
    <div class="w-full max-w-md rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">{{ isEdit ? '修正期初现金' : '设置期初现金' }}</h2>
      </div>

      <p class="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        只需设置一次账户里未投资的现金；之后余额由出入金、买卖与分红自动推算。
        <span v-if="isEdit" class="text-ledger-up">修正会重算全部收益。</span>
      </p>

      <label class="mt-5 block">
        <span class="text-sm text-ink-soft">期初日期</span>
        <input
          v-model="openingDate"
          type="date"
          :max="today"
          class="ledger-input mt-2 w-full text-base"
          data-test="cash-opening-date"
        />
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">期初现金（元）</span>
        <div class="ledger-field mt-2 flex items-center">
          <input
            v-model="amountInput"
            inputmode="decimal"
            placeholder="0.00"
            class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
            data-test="cash-opening-amount"
          />
          <span class="ml-2 text-sm text-ink-faint">元</span>
        </div>
      </label>

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="cash-opening-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="saving"
        data-test="cash-opening-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存' }}
      </button>
    </div>
  </div>
</template>
