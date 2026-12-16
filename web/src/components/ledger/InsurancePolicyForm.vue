<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowLeft, ChevronDown, ChevronRight } from 'lucide-vue-next'
import MemberAvatarPicker from './MemberAvatarPicker.vue'
import type {
  InsurancePolicy,
  InsurancePolicyInput,
  LedgerInsuranceCategoryMeta,
  LedgerInsuranceFrequencyMeta,
  LedgerMember,
} from '../../api/ledger'
import { parseAmountToCents } from '../../utils/money'

// 录入保单：名称、保险公司、被保险人、保险分类与缴费金额（按缴费频率折算每年保费）。
const props = defineProps<{
  open: boolean
  policies: InsurancePolicy[]
  members: LedgerMember[]
  categories: LedgerInsuranceCategoryMeta[]
  frequencies: LedgerInsuranceFrequencyMeta[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: InsurancePolicyInput): void
  (e: 'create-member', name: string): void
}>()

const name = ref('')
const company = ref('')
const memberId = ref<number | null>(null)
const category = ref('')
const frequency = ref('yearly')
const amountInput = ref('')
const localError = ref('')

const amountCents = computed(() => parseAmountToCents(amountInput.value))
const defaultFrequency = computed(() => {
  const yearly = props.frequencies.find((item) => item.key === 'yearly')
  return yearly?.key ?? props.frequencies[0]?.key ?? 'yearly'
})
const message = computed(() => localError.value || props.error)

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    name.value = ''
    company.value = ''
    memberId.value = null
    category.value = ''
    frequency.value = defaultFrequency.value
    amountInput.value = ''
    localError.value = ''
    await nextTick()
  },
  { immediate: true },
)

// 复制最近一次录入的保单，便于同一产品为多名家庭成员重复录入。
function copyExisting() {
  const source = props.policies[0]
  if (!source) {
    localError.value = '暂无可复制的保单'
    return
  }
  name.value = source.name
  company.value = source.company
  memberId.value = source.member_id
  category.value = source.category
  frequency.value = source.frequency
  amountInput.value = (source.amount_cents / 100).toFixed(2)
  localError.value = ''
}

function submit() {
  if (!name.value.trim()) {
    localError.value = '请输入保险名称'
    return
  }
  if (!company.value.trim()) {
    localError.value = '请输入保险公司'
    return
  }
  if (!category.value) {
    localError.value = '请选择保险分类'
    return
  }
  if (!amountCents.value) {
    localError.value = '请输入大于 0 且最多两位小数的金额'
    return
  }
  localError.value = ''
  emit('submit', {
    name: name.value.trim(),
    company: company.value.trim(),
    member_id: memberId.value,
    category: category.value,
    frequency: frequency.value || defaultFrequency.value,
    amount_cents: amountCents.value,
  })
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 overflow-y-auto bg-[#F7F8FA]"
    data-test="policy-form"
  >
    <div class="mx-auto max-w-xl px-6 pb-28 pt-6">
      <div class="flex items-center justify-between gap-3">
        <button
          type="button"
          class="flex h-10 w-10 items-center justify-center rounded-full bg-white text-ink shadow-sm ring-1 ring-slate-200/70 transition-colors hover:bg-slate-50 cursor-pointer"
          aria-label="返回"
          data-test="policy-close"
          @click="emit('close')"
        >
          <ArrowLeft class="h-4 w-4" />
        </button>
        <h1 class="text-lg font-semibold text-ink" data-test="policy-form-title">录入保单</h1>
        <button
          type="button"
          class="rounded-full bg-white px-3.5 py-2 text-xs font-medium text-ledger-ink shadow-sm ring-1 ring-slate-200/70 transition-colors hover:bg-slate-50 cursor-pointer"
          data-test="policy-copy"
          @click="copyExisting"
        >
          复制已有保单
        </button>
      </div>

      <label class="mt-7 block">
        <span class="text-sm text-ink-soft">保险名称<span class="text-ledger-up">*</span></span>
        <input
          v-model="name"
          maxlength="64"
          placeholder="点击输入保险名称"
          class="mt-2.5 w-full rounded-2xl bg-white px-5 py-4 text-base text-ink outline-none transition-shadow placeholder:text-ink-faint focus:ring-1 focus:ring-ledger-ink/30"
          data-test="policy-name"
        />
      </label>

      <label class="mt-5 block">
        <span class="text-sm text-ink-soft">保险公司<span class="text-ledger-up">*</span></span>
        <input
          v-model="company"
          maxlength="64"
          placeholder="点击输入保险公司"
          class="mt-2.5 w-full rounded-2xl bg-white px-5 py-4 text-base text-ink outline-none transition-shadow placeholder:text-ink-faint focus:ring-1 focus:ring-ledger-ink/30"
          data-test="policy-company"
        />
      </label>

      <div class="mt-5">
        <span class="text-sm text-ink-soft">被保险人<span class="text-ledger-up">*</span></span>
        <div class="mt-2.5 rounded-2xl bg-white px-5 py-4">
          <MemberAvatarPicker
            v-model="memberId"
            :members="members"
            label="被保险人"
            @create-member="emit('create-member', $event)"
          />
        </div>
      </div>

      <label class="mt-5 block">
        <span class="text-sm text-ink-soft">保险分类<span class="text-ledger-up">*</span></span>
        <div class="relative mt-2.5">
          <select
            v-model="category"
            class="w-full appearance-none rounded-2xl bg-white px-5 py-4 text-base outline-none focus:ring-1 focus:ring-ledger-ink/30 cursor-pointer"
            :class="category ? 'text-ink' : 'text-ink-faint'"
            data-test="policy-category"
          >
            <option value="" disabled>点击选择</option>
            <option v-for="item in categories" :key="item.key" :value="item.key">{{ item.label }}</option>
          </select>
          <ChevronDown class="pointer-events-none absolute right-5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-faint" />
        </div>
      </label>

      <label class="mt-5 block">
        <span class="text-sm text-ink-soft">缴费金额<span class="text-ledger-up">*</span></span>
        <div class="mt-2.5 flex items-center gap-2">
          <div class="relative w-32 shrink-0">
            <select
              v-model="frequency"
              class="w-full appearance-none rounded-2xl bg-white px-4 py-4 text-sm text-ink outline-none focus:ring-1 focus:ring-ledger-ink/30 cursor-pointer"
              data-test="policy-frequency"
            >
              <option v-for="item in frequencies" :key="item.key" :value="item.key">{{ item.label }}</option>
            </select>
            <ChevronDown class="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-faint" />
          </div>
          <div class="flex min-w-0 flex-1 items-center rounded-2xl bg-white px-5 py-4 focus-within:ring-1 focus-within:ring-ledger-ink/30">
            <input
              v-model="amountInput"
              inputmode="decimal"
              placeholder="点击输入金额"
              class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
              data-test="policy-amount"
            />
            <span class="ml-2 text-sm text-ink-faint">元</span>
          </div>
        </div>
      </label>

      <p v-if="message" class="mt-4 text-xs text-ledger-up" data-test="policy-error">{{ message }}</p>

      <button
        type="button"
        class="mt-8 w-full rounded-full bg-primary py-4 text-base font-medium text-white transition-colors hover:bg-primary-light disabled:cursor-not-allowed disabled:bg-[#BFD7FB]"
        :disabled="saving"
        data-test="policy-submit"
        @click="submit"
      >
        {{ saving ? '添加中…' : '添加' }}
      </button>

      <button
        type="button"
        class="mt-4 flex w-full items-center justify-between rounded-2xl bg-white px-4 py-3.5 text-sm text-ink-soft transition-colors hover:text-ledger-ink cursor-pointer"
        data-test="policy-import-link"
      >
        <span>导入家庭保险服务的保单</span>
        <ChevronRight class="h-4 w-4 text-ink-faint" />
      </button>
    </div>
  </div>
</template>
