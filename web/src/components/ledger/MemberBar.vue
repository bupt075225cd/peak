<script setup lang="ts">
import { computed } from 'vue'
import { ChevronRight, Users } from 'lucide-vue-next'
import MemberScopePills from './MemberScopePills.vue'
import type { LedgerMember, MemberScope } from '../../api/ledger'

// 总览页的成员切换条：全部 / 我 / 各成员，右侧进入家庭成员管理。
// 「我」指未归属任何成员的条目，与服务端 member_id=self 对应。
const props = withDefaults(
  defineProps<{
    members: LedgerMember[]
    active: MemberScope
    showManage?: boolean
  }>(),
  { showManage: true },
)

const emit = defineEmits<{
  (e: 'update:active', value: MemberScope): void
  (e: 'manage'): void
}>()

const options = computed<{ key: string; label: string; testId: string }[]>(() => [
  { key: '', label: '全部', testId: 'member-scope-all' },
  { key: 'self', label: '我', testId: 'member-scope-self' },
  ...props.members.map((member) => ({
    key: String(member.id),
    label: member.name,
    testId: `member-scope-${member.id}`,
  })),
])
</script>

<template>
  <div
    class="flex flex-col gap-2.5 rounded-2xl border border-slate-200/70 bg-white/90 p-2.5 shadow-[0_10px_30px_-24px_rgba(30,42,68,0.35)] backdrop-blur sm:flex-row sm:items-center sm:justify-between"
    data-test="member-bar"
  >
    <MemberScopePills
      :options="options"
      :active="active"
      aria-label="按归属成员筛选"
      class="flex-1 overflow-x-auto"
      @select="emit('update:active', $event as MemberScope)"
    />

    <div
      v-if="showManage"
      class="flex shrink-0 items-center border-t border-slate-100 pt-2 sm:border-l sm:border-t-0 sm:border-slate-200 sm:pl-3 sm:pt-0"
    >
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded-xl px-3 py-1.5 text-sm text-ink-soft transition-colors hover:bg-slate-50 hover:text-ledger-ink cursor-pointer"
        data-test="manage-members"
        @click="emit('manage')"
      >
        <Users class="h-4 w-4" />
        管理成员
        <ChevronRight class="h-4 w-4" />
      </button>
    </div>
  </div>
</template>
