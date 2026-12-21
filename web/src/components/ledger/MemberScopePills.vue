<script setup lang="ts">
// 归属成员筛选胶囊（全部 / 我 / 家庭成员）：总览、资产组成与投资收益共用同一视觉与交互。
defineProps<{
  options: { key: string; label: string; testId: string }[]
  active: string
  ariaLabel?: string
  testId?: string
}>()

const emit = defineEmits<{
  (e: 'select', key: string): void
}>()
</script>

<template>
  <div class="flex min-w-0 items-center gap-1.5" role="group" :aria-label="ariaLabel" :data-test="testId">
    <button
      v-for="option in options"
      :key="option.key"
      type="button"
      class="shrink-0 whitespace-nowrap rounded-xl px-3.5 py-1.5 text-sm transition-all cursor-pointer"
      :class="
        active === option.key
          ? 'bg-ledger-invest font-medium text-white shadow-sm shadow-ledger-invest/30'
          : 'text-ink-soft hover:bg-slate-100 hover:text-ledger-ink'
      "
      :aria-pressed="active === option.key"
      :data-test="option.testId"
      @click="emit('select', option.key)"
    >
      {{ option.label }}
    </button>
  </div>
</template>
