<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { X } from 'lucide-vue-next'
import { todayISODate } from '../../utils/returns'
import type { PortfolioAsset, ShareAdjustKind, ShareAdjustmentInput } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  assets: PortfolioAsset[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: ShareAdjustmentInput): void
}>()

const MAX_RATIO = 10000
const kind = ref<ShareAdjustKind>('merge')
const symbol = ref('')
const adjustDate = ref(todayISODate())
const ratioFrom = ref('2')
const ratioTo = ref('1')
const note = ref('')
const localError = ref('')
const today = todayISODate()

const message = computed(() => localError.value || props.error)
const activeAssets = computed(() =>
  props.assets.filter((item) => !item.archived && item.kind !== 'cash'),
)

function applyKindDefaults(next: ShareAdjustKind) {
  if (next === 'merge') {
    ratioFrom.value = '2'
    ratioTo.value = '1'
  } else {
    ratioFrom.value = '1'
    ratioTo.value = '2'
  }
}

watch(kind, applyKindDefaults)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    kind.value = 'merge'
    symbol.value = ''
    adjustDate.value = todayISODate()
    applyKindDefaults('merge')
    note.value = ''
    localError.value = ''
  },
  { immediate: true },
)

function parseRatio(raw: string): number | null {
  const text = raw.trim()
  if (!/^\d+$/.test(text)) return null
  const value = Number(text)
  if (!Number.isSafeInteger(value) || value <= 0 || value > MAX_RATIO) return null
  return value
}

function submit() {
  if (!symbol.value) {
    localError.value = '请选择资产'
    return
  }
  if (!adjustDate.value) {
    localError.value = '请选择日期'
    return
  }
  if (adjustDate.value > today) {
    localError.value = '日期不能晚于今天'
    return
  }
  const from = parseRatio(ratioFrom.value)
  const to = parseRatio(ratioTo.value)
  if (!from || !to) {
    localError.value = '折算比例需为 1 ~ 10000 的整数'
    return
  }
  if (kind.value === 'merge' && to >= from) {
    localError.value = '份额合并时，折算后的新份额应少于旧份额'
    return
  }
  if (kind.value === 'split' && to <= from) {
    localError.value = '份额拆分时，折算后的新份额应多于旧份额'
    return
  }
  localError.value = ''
  emit('submit', {
    symbol: symbol.value,
    kind: kind.value,
    adjust_date: adjustDate.value,
    ratio_from: from,
    ratio_to: to,
    note: note.value.trim(),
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
    data-test="share-adjust-dialog"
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
        <h2 class="text-lg font-semibold text-ink">份额合并 / 拆分</h2>
      </div>

      <p class="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-xs leading-relaxed text-ink-soft">
        基金份额合并或拆分只调整<strong class="text-ink">持有份额与单价</strong>，总市值、成本与现金不变。请按公告填写除权生效日与折算比例。
      </p>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">类型</span>
        <select
          v-model="kind"
          class="ledger-input mt-2 w-full text-base"
          data-test="share-adjust-kind"
        >
          <option value="merge">份额合并（份额减少、单价抬升）</option>
          <option value="split">份额拆分（份额增加、单价摊薄）</option>
        </select>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">资产</span>
        <select
          v-model="symbol"
          class="ledger-input mt-2 w-full text-base"
          data-test="share-adjust-symbol"
        >
          <option value="" disabled>请选择资产</option>
          <option v-for="item in activeAssets" :key="item.id" :value="item.symbol">
            {{ item.symbol }} · {{ item.alias }}
          </option>
        </select>
      </label>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">生效日期（除权日）</span>
        <input
          v-model="adjustDate"
          type="date"
          :max="today"
          class="ledger-input mt-2 w-full text-base"
          data-test="share-adjust-date"
        />
      </label>

      <div class="mt-4 flex items-end gap-2">
        <label class="min-w-0 flex-1">
          <span class="text-sm text-ink-soft">每</span>
          <input
            v-model="ratioFrom"
            inputmode="numeric"
            class="ledger-input mt-2 w-full text-base"
            data-test="share-adjust-from"
          />
        </label>
        <span class="pb-2.5 text-sm text-ink-soft">份 →</span>
        <label class="min-w-0 flex-1">
          <span class="text-sm text-ink-soft">折算为</span>
          <input
            v-model="ratioTo"
            inputmode="numeric"
            class="ledger-input mt-2 w-full text-base"
            data-test="share-adjust-to"
          />
        </label>
        <span class="pb-2.5 text-sm text-ink-soft">份</span>
      </div>

      <label class="mt-4 block">
        <span class="text-sm text-ink-soft">备注（可选）</span>
        <input
          v-model="note"
          maxlength="200"
          placeholder="如：基金份额合并公告"
          class="ledger-input mt-2 w-full text-sm"
          data-test="share-adjust-note"
        />
      </label>

      <p v-if="message" class="mt-3 text-xs text-ledger-up" data-test="share-adjust-error">{{ message }}</p>

      <button
        type="button"
        class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
        :disabled="saving"
        data-test="share-adjust-submit"
        @click="submit"
      >
        {{ saving ? '保存中…' : '保存记录' }}
      </button>
    </div>
  </div>
</template>
