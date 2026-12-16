<script setup lang="ts">
import { ChevronRight, Users } from 'lucide-vue-next'
import type { LedgerMember, MemberScope } from '../../api/ledger'

// 总览页的成员切换条：全部 / 我 / 各成员，右侧进入家庭成员管理。
// 「我」指未归属任何成员的条目，与服务端 member_id=self 对应。
defineProps<{
  members: LedgerMember[]
  active: MemberScope
}>()

const emit = defineEmits<{
  (e: 'update:active', value: MemberScope): void
  (e: 'manage'): void
}>()

function scopeOf(member: LedgerMember): MemberScope {
  return String(member.id) as MemberScope
}
</script>

<template>
  <div
    class="flex flex-col gap-2.5 rounded-2xl border border-slate-200/70 bg-white/90 p-2.5 shadow-[0_10px_30px_-24px_rgba(30,42,68,0.35)] backdrop-blur sm:flex-row sm:items-center sm:justify-between"
    data-test="member-bar"
  >
    <div class="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto">
      <button
        type="button"
        class="shrink-0 whitespace-nowrap rounded-xl px-4 py-1.5 text-sm transition-all cursor-pointer"
        :class="active === '' ? 'bg-ledger-invest font-medium text-white shadow-sm shadow-ledger-invest/30' : 'text-ink-soft hover:bg-slate-100 hover:text-ledger-ink'"
        :aria-pressed="active === ''"
        data-test="member-scope-all"
        @click="emit('update:active', '')"
      >
        全部
      </button>
      <button
        type="button"
        class="shrink-0 whitespace-nowrap rounded-xl px-4 py-1.5 text-sm transition-all cursor-pointer"
        :class="active === 'self' ? 'bg-ledger-invest font-medium text-white shadow-sm shadow-ledger-invest/30' : 'text-ink-soft hover:bg-slate-100 hover:text-ledger-ink'"
        :aria-pressed="active === 'self'"
        data-test="member-scope-self"
        @click="emit('update:active', 'self')"
      >
        我
      </button>
      <button
        v-for="member in members"
        :key="member.id"
        type="button"
        class="shrink-0 whitespace-nowrap rounded-xl px-4 py-1.5 text-sm transition-all cursor-pointer"
        :class="active === scopeOf(member) ? 'bg-ledger-invest font-medium text-white shadow-sm shadow-ledger-invest/30' : 'text-ink-soft hover:bg-slate-100 hover:text-ledger-ink'"
        :aria-pressed="active === scopeOf(member)"
        :data-test="`member-scope-${member.id}`"
        @click="emit('update:active', scopeOf(member))"
      >
        {{ member.name }}
      </button>
    </div>

    <div class="flex shrink-0 items-center border-t border-slate-100 pt-2 sm:border-l sm:border-t-0 sm:border-slate-200 sm:pl-3 sm:pt-0">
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
