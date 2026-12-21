<script setup lang="ts">
import { ref } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { Check, X } from 'lucide-vue-next'
import type { LedgerRiskMeta, RiskType } from '../../api/ledger'

// 标记资产类别弹层：活钱 / 稳健 / 长期 / 固定 / 不标记，附口径说明。
const props = defineProps<{
  open: boolean
  title: string
  options: LedgerRiskMeta[]
  active: RiskType
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'pick', risk: RiskType): void
}>()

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
    data-test="risk-sheet"
    @click.self="emit('close')"
  >
    <div
      class="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-7 shadow-2xl animate-fade-up sm:rounded-3xl outline-none"
    ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-10 w-10 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          data-test="risk-sheet-close"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink" data-test="risk-sheet-title">{{ title }}</h2>
      </div>

      <div class="mt-6 space-y-3">
        <button
          v-for="option in options"
          :key="option.key"
          type="button"
          class="flex w-full items-center justify-between gap-4 rounded-2xl border px-5 py-4 text-left transition-colors cursor-pointer disabled:cursor-not-allowed disabled:opacity-60"
          :class="
            active === option.key
              ? 'border-ledger-ink bg-ledger-mist/60'
              : 'border-slate-100 bg-ledger-input hover:border-slate-200'
          "
          :disabled="saving"
          :data-test="`risk-option-${option.key}`"
          @click="emit('pick', option.key)"
        >
          <span class="min-w-0">
            <span class="block text-base font-medium text-ink">{{ option.label }}</span>
            <span v-if="option.description" class="mt-1 block text-xs leading-relaxed text-ink-faint">
              {{ option.description }}
            </span>
          </span>
          <span
            v-if="active === option.key"
            class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-ledger-ink text-white"
          >
            <Check class="h-3.5 w-3.5" />
          </span>
        </button>
      </div>

      <p v-if="error" class="mt-4 text-xs text-ledger-up" data-test="risk-sheet-error">{{ error }}</p>
      <p class="mt-5 text-xs leading-relaxed text-ink-faint">
        如资产中包含不同类型的钱，建议在家庭记账里将一笔资产按类型拆分为多笔，再回来标记类型。
      </p>
    </div>
  </div>
</template>
