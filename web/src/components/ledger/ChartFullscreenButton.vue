<script setup lang="ts">
import { Maximize2, Minimize2 } from 'lucide-vue-next'

withDefaults(
  defineProps<{
    active: boolean
    testId: string
    /** 图表名称，用于无障碍文案，如「资产组成图」。 */
    label?: string
    disabled?: boolean
  }>(),
  { label: '', disabled: false },
)

const emit = defineEmits<{
  (e: 'toggle'): void
}>()
</script>

<template>
  <button
    type="button"
    class="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-slate-200 bg-white text-ink-soft shadow-sm transition-colors hover:border-slate-300 hover:text-ledger-ink disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer"
    :disabled="disabled"
    :aria-label="active ? '退出全屏' : `全屏查看${label}`"
    :title="active ? '退出全屏' : `全屏查看${label}`"
    :aria-pressed="active"
    :data-test="testId"
    @click="emit('toggle')"
  >
    <Minimize2 v-if="active" class="h-4 w-4" />
    <Maximize2 v-else class="h-4 w-4" />
  </button>
</template>
