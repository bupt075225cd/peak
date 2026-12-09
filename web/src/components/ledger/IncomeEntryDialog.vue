<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import { parseAmountToCents } from '../../utils/money'
import { todayISODate } from '../../utils/returns'
import type {
  IncomeCategory,
  IncomeDirection,
  LedgerIncomeEntry,
  LedgerIncomeInput,
  LedgerMeta,
} from '../../api/ledger'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  meta: LedgerMeta | null
  initial: LedgerIncomeEntry | null
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: LedgerIncomeInput): void
}>()

const direction = ref<IncomeDirection>('expense')
const category = ref<IncomeCategory>('fixed_expense')
const subType = ref('')
const occurDate = ref(todayISODate())
const amountInput = ref('')
const note = ref('')
const localError = ref('')

const categories = computed(() => props.meta?.income_categories ?? [])
const currentCategory = computed(() => categories.value.find((c) => c.key === category.value) ?? null)
const subTypes = computed(() => currentCategory.value?.sub_types ?? [])
const amountCents = computed(() => parseAmountToCents(amountInput.value))
const canSubmit = computed(
  () => !props.saving && !!occurDate.value && !!subType.value && !!amountCents.value,
)
const message = computed(() => localError.value || props.error)
const title = computed(() => (props.mode === 'create' ? '记一笔收支' : '编辑收支'))

watch(
  () => props.open,
  (open) => {
    if (!open) return
    const init = props.initial
    direction.value = init?.direction ?? 'expense'
    category.value = init?.category ?? (direction.value === 'expense' ? 'fixed_expense' : 'fixed_income')
    subType.value = init?.sub_type ?? defaultSubType(category.value)
    occurDate.value = init?.occur_date ?? todayISODate()
    amountInput.value = init ? (init.amount_cents / 100).toFixed(2) : ''
    note.value = init?.note ?? ''
    localError.value = ''
  },
  { immediate: true },
)

// 切换收支类型即切换大类，并把子类重置为该大类下的第一项。
watch(direction, (next) => {
  category.value = next === 'expense' ? 'fixed_expense' : 'fixed_income'
})

watch(category, () => {
  if (!subTypes.value.some((sub) => sub.key === subType.value)) {
    subType.value = defaultSubType(category.value)
  }
})

function defaultSubType(key: IncomeCategory): string {
  return categories.value.find((c) => c.key === key)?.sub_types[0]?.key ?? ''
}

function submit() {
  if (!occurDate.value) {
    localError.value = '请选择收支日期'
    return
  }
  if (!subType.value) {
    localError.value = '请选择收支子类'
    return
  }
  if (!amountCents.value) {
    localError.value = '请输入大于 0 且最多两位小数的金额'
    return
  }
  localError.value = ''
  emit('submit', {
    occur_date: occurDate.value,
    direction: direction.value,
    category: category.value,
    sub_type: subType.value,
    amount_cents: amountCents.value,
    note: note.value.trim(),
  })
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="income-dialog"
    @click.self="emit('close')"
  >
    <div class="max-h-[90vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl">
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

      <div class="mt-5 grid grid-cols-2 gap-2 rounded-2xl bg-[#F5F6F8] p-1">
        <button
          type="button"
          class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
          :class="direction === 'expense' ? 'bg-white font-semibold text-ledger-up shadow-sm' : 'text-ink-soft'"
          data-test="income-direction-expense"
          @click="direction = 'expense'"
        >
          支出
        </button>
        <button
          type="button"
          class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
          :class="direction === 'income' ? 'bg-white font-semibold text-ledger-down shadow-sm' : 'text-ink-soft'"
          data-test="income-direction-income"
          @click="direction = 'income'"
        >
          收入
        </button>
      </div>

      <p v-if="currentCategory" class="mt-3 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        {{ currentCategory.description }}
      </p>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">日期</span>
        <input
          v-model="occurDate"
          type="date"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-base text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="income-date"
        />
      </label>

      <div class="mt-4">
        <p class="text-sm text-ink-soft">子类</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <button
            v-for="sub in subTypes"
            :key="sub.key"
            type="button"
            class="rounded-full px-3 py-1.5 text-xs transition-colors cursor-pointer"
            :class="subType === sub.key ? 'bg-white text-ledger-ink ring-1 ring-ledger-ink' : 'bg-slate-100 text-ink-soft hover:bg-slate-200'"
            :data-test="`income-subtype-${sub.key}`"
            @click="subType = sub.key"
          >
            {{ sub.label }}
            <span v-if="sub.is_passive" class="text-[10px] text-ledger-down">被动</span>
          </button>
        </div>
      </div>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">金额</span>
        <div class="mt-2 flex items-center rounded-2xl bg-[#F5F6F8] px-4 py-3.5 focus-within:bg-white focus-within:ring-1 focus-within:ring-ledger-ink/30">
          <input
            v-model="amountInput"
            inputmode="decimal"
            placeholder="点击输入金额"
            class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
            data-test="income-amount"
          />
          <span class="ml-2 text-sm text-ink-faint">元</span>
        </div>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">备注（可选，请勿填写证件号/卡号）</span>
        <input
          v-model="note"
          maxlength="200"
          placeholder="如：3 月物业费"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-sm text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="income-note"
        />
      </label>

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="income-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-primary py-3.5 text-base font-medium text-white transition-colors hover:bg-primary-light disabled:cursor-not-allowed disabled:bg-[#BFD7FB]"
        :disabled="!canSubmit"
        data-test="income-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存记录' }}
      </button>
    </div>
  </div>
</template>
