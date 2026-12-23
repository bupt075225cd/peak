<script setup lang="ts">
import { HelpCircle } from 'lucide-vue-next'

withDefaults(
  defineProps<{
    /** 指标键，用于 data-test 与 aria-describedby。 */
    testKey: string
    label: string
    formula: string
    desc: string
    /** 提示框相对问号的对齐方式；靠右的指标用 right，避免超出卡片。 */
    align?: 'left' | 'right'
  }>(),
  { align: 'left' },
)
</script>

<template>
  <span class="group relative -mr-1 -mt-1 inline-flex shrink-0" :data-test="`help-wrap-${testKey}`">
    <button
      type="button"
      class="flex h-5 w-5 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-white/70 hover:text-ink-soft cursor-pointer"
      :aria-label="`${label}计算方法`"
      :aria-describedby="`metric-help-${testKey}`"
      :data-test="`help-${testKey}`"
    >
      <HelpCircle class="h-3.5 w-3.5" />
    </button>
    <span
      :id="`metric-help-${testKey}`"
      role="tooltip"
      class="pointer-events-none absolute bottom-full z-30 mb-2 w-64 rounded-xl bg-white p-3 text-left opacity-0 shadow-xl ring-1 ring-slate-200/70 transition-opacity duration-150 group-hover:opacity-100 group-focus-within:opacity-100"
      :class="align === 'right' ? 'right-0' : 'left-0'"
      :data-test="`metric-help-${testKey}`"
    >
      <span class="block text-[11px] font-semibold text-ink">{{ label }}</span>
      <span v-if="formula" class="mt-1 block rounded-lg bg-slate-50 px-2 py-1.5 text-[11px] leading-relaxed text-ink">{{ formula }}</span>
      <span v-if="desc" class="mt-1.5 block text-[11px] leading-relaxed text-ink-soft">{{ desc }}</span>
    </span>
  </span>
</template>
