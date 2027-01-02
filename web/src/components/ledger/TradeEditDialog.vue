<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import type { LedgerTrade, TradeRiskType, TradeUpdateInput } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  trade: LedgerTrade | null
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', payload: { id: number; input: TradeUpdateInput }): void
}>()

const riskType = ref<TradeRiskType>('long')
const note = ref('')

const title = computed(() =>
  props.trade ? `编辑交易 · ${props.trade.trade_date} ${props.trade.symbol}` : '编辑交易',
)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    riskType.value = props.trade?.risk_type ?? 'long'
    note.value = props.trade?.note ?? ''
  },
  { immediate: true },
)

function submit() {
  if (!props.trade) return
  emit('submit', {
    id: props.trade.id,
    input: { risk_type: riskType.value, note: note.value.trim() },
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
    class="fixed inset-0 z-[60] flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="trade-edit-dialog"
    @click.self="emit('close')"
  >
    <div
      class="max-h-[92vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl outline-none"
      ref="panelRef"
      role="dialog"
      aria-modal="true"
      tabindex="-1"
    >
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">编辑交易</h2>
      </div>

      <p class="mt-4 truncate text-center text-xs text-ink-faint" data-test="trade-edit-summary">
        {{ title }}
      </p>

      <div class="mt-5">
        <p class="text-sm text-ink-soft">交易类型</p>
        <div class="mt-2 grid grid-cols-2 gap-2">
          <button
            type="button"
            class="rounded-xl border py-2.5 text-sm transition-colors cursor-pointer"
            :class="riskType === 'stable' ? 'border-ledger-ink bg-ledger-ink/5 font-semibold text-ledger-ink' : 'border-slate-200 text-ink-soft'"
            data-test="trade-edit-risk-stable"
            @click="riskType = 'stable'"
          >
            稳健
          </button>
          <button
            type="button"
            class="rounded-xl border py-2.5 text-sm transition-colors cursor-pointer"
            :class="riskType === 'long' ? 'border-ledger-ink bg-ledger-ink/5 font-semibold text-ledger-ink' : 'border-slate-200 text-ink-soft'"
            data-test="trade-edit-risk-long"
            @click="riskType = 'long'"
          >
            长期
          </button>
        </div>
      </div>

      <label class="mt-5 block">
        <span class="text-sm text-ink-soft">备注（请勿填写证件号/卡号）</span>
        <input
          v-model="note"
          maxlength="200"
          placeholder="如：定投 / 调仓"
          class="ledger-input mt-2 w-full text-sm"
          data-test="trade-edit-note"
        />
      </label>

      <p v-if="error" class="mt-3 text-xs text-ledger-up" data-test="trade-edit-error">{{ error }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="saving || !trade"
        data-test="trade-edit-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存修改' }}
      </button>
    </div>
  </div>
</template>
