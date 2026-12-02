<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import MemberAvatarPicker from './MemberAvatarPicker.vue'
import { parseAmountToCents } from '../../utils/money'
import { todayISODate } from '../../utils/returns'
import type { CashAdjustKind, CashAdjustmentInput, LedgerMember, PortfolioAsset } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  assets: PortfolioAsset[]
  members: LedgerMember[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: CashAdjustmentInput): void
  (e: 'create-member', name: string): void
}>()

const kind = ref<CashAdjustKind>('dividend')
const symbol = ref('')
const adjustDate = ref(todayISODate())
const amountInput = ref('')
const note = ref('')
const memberId = ref<number | null>(null)
const localError = ref('')
const today = todayISODate()

const amountCents = computed(() => parseAmountToCents(amountInput.value))
const message = computed(() => localError.value || props.error)
const activeAssets = computed(() => props.assets.filter((item) => !item.archived))

watch(
  () => props.open,
  (open) => {
    if (!open) return
    kind.value = 'dividend'
    symbol.value = ''
    adjustDate.value = todayISODate()
    amountInput.value = ''
    note.value = ''
    memberId.value = null
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  if (!adjustDate.value) {
    localError.value = '请选择日期'
    return
  }
  if (adjustDate.value > today) {
    localError.value = '日期不能晚于今天'
    return
  }
  if (!amountCents.value) {
    localError.value = '请输入大于 0 且最多两位小数的金额'
    return
  }
  localError.value = ''
  emit('submit', {
    symbol: symbol.value || undefined,
    kind: kind.value,
    adjust_date: adjustDate.value,
    amount_cents: amountCents.value,
    note: note.value.trim(),
    member_id: memberId.value,
  })
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="cash-adjust-dialog"
    @click.self="emit('close')"
  >
    <div class="max-h-[92vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">分红 / 票息 / 费用</h2>
      </div>

      <p class="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        这类现金变化<strong class="text-ink">不计入净投入</strong>，会直接体现为收益；分红与票息计入现金，费用与税冲减现金。
      </p>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">类型</span>
        <select
          v-model="kind"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-base text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="cash-adjust-kind"
        >
          <option value="dividend">现金分红</option>
          <option value="coupon">债券票息</option>
          <option value="fee">账户/管理费</option>
          <option value="tax">税费</option>
          <option value="other">其他（利息等）</option>
        </select>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">关联资产（可选）</span>
        <select
          v-model="symbol"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-base text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="cash-adjust-symbol"
        >
          <option value="">不关联</option>
          <option v-for="item in activeAssets" :key="item.id" :value="item.symbol">
            {{ item.symbol }} · {{ item.alias }}
          </option>
        </select>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">发生日期</span>
        <input
          v-model="adjustDate"
          type="date"
          :max="today"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-base text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="cash-adjust-date"
        />
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">金额（元）</span>
        <div class="mt-2 flex items-center rounded-2xl bg-[#F5F6F8] px-4 py-3.5 focus-within:bg-white focus-within:ring-1 focus-within:ring-ledger-ink/30">
          <input
            v-model="amountInput"
            inputmode="decimal"
            placeholder="0.00"
            class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
            data-test="cash-adjust-amount"
          />
          <span class="ml-2 text-sm text-ink-faint">元</span>
        </div>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">备注（可选）</span>
        <input
          v-model="note"
          maxlength="200"
          placeholder="如：2025 年度分红"
          class="mt-2 w-full rounded-2xl bg-[#F5F6F8] px-4 py-3.5 text-sm text-ink outline-none focus:bg-white focus:ring-1 focus:ring-ledger-ink/30"
          data-test="cash-adjust-note"
        />
      </label>

      <div class="mt-4">
        <MemberAvatarPicker
          :model-value="memberId"
          :members="members"
          @update:model-value="memberId = $event"
          @create-member="emit('create-member', $event)"
        />
      </div>

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="cash-adjust-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-primary py-3.5 text-base font-medium text-white transition-colors hover:bg-primary-light disabled:cursor-not-allowed disabled:bg-[#BFD7FB]"
        :disabled="saving"
        data-test="cash-adjust-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存记录' }}
      </button>
    </div>
  </div>
</template>
