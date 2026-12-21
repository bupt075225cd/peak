<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import MemberAvatarPicker from './MemberAvatarPicker.vue'
import { parseAmountToCents } from '../../utils/money'
import { todayISODate } from '../../utils/returns'
import type { FlowDirection, LedgerMember } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  members: LedgerMember[]
  saving: boolean
  error: string
  defaultDate?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (
    e: 'submit',
    input: { flow_date: string; direction: FlowDirection; amount_cents: number; note: string; member_id: number | null },
  ): void
  (e: 'create-member', name: string): void
}>()

const flowDate = ref(todayISODate())
const direction = ref<FlowDirection>('in')
const amountInput = ref('')
const note = ref('')
const memberId = ref<number | null>(null)
const localError = ref('')
const today = todayISODate()

const amountCents = computed(() => parseAmountToCents(amountInput.value))
const canSubmit = computed(() => !props.saving && !!amountCents.value && !!flowDate.value)
const message = computed(() => localError.value || props.error)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    flowDate.value = props.defaultDate || todayISODate()
    direction.value = 'in'
    amountInput.value = ''
    note.value = ''
    memberId.value = null
    localError.value = ''
  },
  { immediate: true },
)

function submit() {
  if (!flowDate.value) {
    localError.value = '请选择日期'
    return
  }
  if (flowDate.value > today) {
    localError.value = '日期不能晚于今天'
    return
  }
  if (!amountCents.value) {
    localError.value = '请输入大于 0 且最多两位小数的金额'
    return
  }
  localError.value = ''
  emit('submit', {
    flow_date: flowDate.value,
    direction: direction.value,
    amount_cents: amountCents.value,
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
    data-test="cashflow-dialog"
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
        <h2 class="text-lg font-semibold text-ink">记录资金进出</h2>
      </div>

      <p class="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        只记录<strong class="text-ink">组合与外部之间</strong>的资金流动：投入计入本金、转出冲减本金，都不算收益。
        卖基金买股票等内部调仓不用记。
      </p>

      <div class="mt-5 grid grid-cols-2 gap-2 rounded-2xl bg-ledger-input p-1">
        <button
          type="button"
          class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
          :class="direction === 'in' ? 'bg-white font-semibold text-ledger-up shadow-sm' : 'text-ink-soft'"
          data-test="cashflow-direction-in"
          @click="direction = 'in'"
        >
          资金投入
        </button>
        <button
          type="button"
          class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
          :class="direction === 'out' ? 'bg-white font-semibold text-ledger-down shadow-sm' : 'text-ink-soft'"
          data-test="cashflow-direction-out"
          @click="direction = 'out'"
        >
          资金转出
        </button>
      </div>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">日期</span>
        <input
          v-model="flowDate"
          type="date"
          :max="today"
          class="ledger-input mt-2 w-full text-base"
          data-test="cashflow-date"
        />
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">金额</span>
        <div class="ledger-field mt-2 flex items-center">
          <input
            v-model="amountInput"
            inputmode="decimal"
            placeholder="点击输入金额"
            class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
            data-test="cashflow-amount"
          />
          <span class="ml-2 text-sm text-ink-faint">元</span>
        </div>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">备注（可选，请勿填写证件号/卡号）</span>
        <input
          v-model="note"
          maxlength="200"
          placeholder="如：年终奖转入"
          class="ledger-input mt-2 w-full text-sm"
          data-test="cashflow-note"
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

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="cashflow-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="!canSubmit"
        data-test="cashflow-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存记录' }}
      </button>
    </div>
  </div>
</template>
