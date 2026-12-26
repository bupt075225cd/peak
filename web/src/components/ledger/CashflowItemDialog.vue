<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import { formatCashflowAmount, parseNonNegativeAmountToCents } from '../../utils/money'
import type {
  CashflowDirection,
  CashflowExpenseType,
  CashflowFrequency,
  CashflowItem,
  CashflowItemInput,
  CashflowKindMeta,
  CashflowMeta,
} from '../../api/ledger'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  meta: CashflowMeta | null
  direction: CashflowDirection
  /** 新建或编辑的项目所属子类。 */
  kind: CashflowKindMeta | null
  initial: CashflowItem | null
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: CashflowItemInput): void
}>()

const name = ref('')
const amountInput = ref('')
const frequency = ref<CashflowFrequency>('monthly')
const expenseType = ref<CashflowExpenseType>('stable')
const isPassive = ref(false)
const localError = ref('')

// 收入项只保留每年 / 每月；历史季度收入项在编辑时保留原频率，避免静默改动。
const frequencies = computed(() => {
  const list = props.meta?.frequencies ?? []
  if (props.direction !== 'income') return list
  return list.filter((item) => item.key !== 'quarterly' || item.key === props.initial?.frequency)
})
const expenseTypes = computed(() => props.meta?.expense_types ?? [])
const amountCents = computed(() => parseNonNegativeAmountToCents(amountInput.value))
/** 支出预算允许为 0，收入金额仍须大于 0。 */
const amountValid = computed(() => {
  const cents = amountCents.value
  if (cents === null) return false
  return cents > 0 || props.direction === 'expense'
})
const title = computed(() => {
  const label = props.kind?.label ?? (props.direction === 'income' ? '收入' : '支出')
  return props.mode === 'edit' ? `编辑${label}` : `添加${label}`
})
const showPassive = computed(
  () => props.direction === 'income' && (props.kind?.allows_passive || props.kind?.default_passive) === true,
)
const passiveLocked = computed(() => props.direction === 'income' && props.kind?.default_passive === true)
const annualCents = computed(() => {
  if (amountCents.value === null) return 0
  const months = frequencies.value.find((item) => item.key === frequency.value)?.months ?? 0
  return amountCents.value * months
})
const message = computed(() => localError.value || props.error)
const canSubmit = computed(
  () => !props.saving && !!props.kind && amountValid.value && name.value.trim() !== '',
)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    const item = props.initial
    name.value = item?.name ?? props.kind?.label ?? ''
    amountInput.value = item ? (item.amount_cents / 100).toFixed(2) : ''
    frequency.value =
      item?.frequency ?? props.kind?.default_frequency ?? props.meta?.frequencies[props.meta.frequencies.length - 1]?.key ?? 'monthly'
    expenseType.value =
      item?.expense_type ||
      props.kind?.default_expense_type ||
      props.meta?.expense_types[0]?.key ||
      'stable'
    isPassive.value = item?.is_passive ?? props.kind?.default_passive ?? false
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  if (!canSubmit.value) {
    if (!name.value.trim()) localError.value = '请填写项目名称'
    else if (!amountValid.value)
      localError.value =
        props.direction === 'expense'
          ? '请输入不小于 0 且最多两位小数的金额'
          : '请输入大于 0 且最多两位小数的金额'
    return
  }
  localError.value = ''
  emit('submit', {
    direction: props.direction,
    kind: props.kind?.key ?? '',
    name: name.value.trim(),
    amount_cents: amountCents.value as number,
    frequency: frequency.value,
    expense_type: props.direction === 'expense' ? expenseType.value : '',
    is_passive: props.direction === 'expense' ? false : isPassive.value,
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
    data-test="cashflow-item-dialog"
    @click.self="emit('close')"
  >
    <div class="max-h-[90vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">{{ title }}</h2>
      </div>

      <p class="mt-3 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        同一子类可以添加多个项目（如两笔房贷），名称可自行修改。
      </p>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">名称</span>
        <input
          v-model="name"
          maxlength="64"
          placeholder="如：房贷-商贷"
          class="ledger-input mt-2 w-full text-sm"
          data-test="cashflow-item-name"
        />
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">每期金额</span>
        <div class="ledger-field mt-2 flex items-center">
          <input
            v-model="amountInput"
            inputmode="decimal"
            placeholder="点击输入金额"
            class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
            data-test="cashflow-item-amount"
          />
          <span class="ml-2 text-sm text-ink-faint">元</span>
        </div>
      </label>

      <div class="mt-4">
        <p class="text-sm text-ink-soft">频率</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <button
            v-for="item in frequencies"
            :key="item.key"
            type="button"
            class="rounded-full px-3 py-1.5 text-xs transition-colors cursor-pointer"
            :class="frequency === item.key ? 'bg-white text-ledger-ink ring-1 ring-ledger-ink' : 'bg-slate-100 text-ink-soft hover:bg-slate-200'"
            :data-test="`cashflow-frequency-${item.key}`"
            @click="frequency = item.key"
          >
            {{ item.label }}
          </button>
        </div>
        <p class="mt-2 text-xs text-ink-faint" data-test="cashflow-item-annual">
          {{ direction === 'income' ? '年度收入' : '年度支出' }}金额为
          {{ amountValid ? formatCashflowAmount(annualCents) : '—' }}
        </p>
      </div>

      <div v-if="direction === 'expense'" class="mt-4" data-test="cashflow-item-expense-type">
        <p class="text-sm text-ink-soft">支出类型</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <button
            v-for="item in expenseTypes"
            :key="item.key"
            type="button"
            class="rounded-full px-3 py-1.5 text-xs transition-colors cursor-pointer"
            :class="expenseType === item.key ? 'bg-white text-ledger-ink ring-1 ring-ledger-ink' : 'bg-slate-100 text-ink-soft hover:bg-slate-200'"
            :data-test="`cashflow-expense-type-${item.key}`"
            @click="expenseType = item.key"
          >
            {{ item.label }}
          </button>
        </div>
        <p class="mt-2 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
          {{ expenseTypes.find((item) => item.key === expenseType)?.description ?? '' }}
        </p>
      </div>

      <div v-if="showPassive" class="mt-4 flex items-start justify-between gap-3 rounded-2xl bg-ledger-input px-4 py-3" data-test="cashflow-item-passive">
        <div class="min-w-0">
          <p class="text-sm text-ink">计入被动收入</p>
          <p class="mt-0.5 text-xs text-ink-faint">
            {{ passiveLocked ? '收租默认计入被动收入，参与财务自由度计算。' : '利息、分红等无需劳动的收益建议开启。' }}
          </p>
        </div>
        <button
          type="button"
          role="switch"
          :aria-checked="isPassive"
          class="relative h-6 w-11 shrink-0 rounded-full transition-colors cursor-pointer disabled:cursor-not-allowed disabled:opacity-60"
          :class="isPassive ? 'bg-ledger-down' : 'bg-slate-300'"
          :disabled="passiveLocked"
          data-test="cashflow-item-passive-toggle"
          @click="isPassive = !isPassive"
        >
          <span
            class="absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-all"
            :class="isPassive ? 'left-[22px]' : 'left-0.5'"
          />
        </button>
      </div>

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="cashflow-item-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="!canSubmit"
        data-test="cashflow-item-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : mode === 'edit' ? '保存修改' : '添加' }}
      </button>
    </div>
  </div>
</template>
