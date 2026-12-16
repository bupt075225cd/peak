<script setup lang="ts">
import { ref } from 'vue'
import { Check, Plus } from 'lucide-vue-next'
import type { LedgerMember } from '../../api/ledger'

// 收益页记一笔的成员归属选择：与家庭资产记账的添加资产保持一致（头像式，「我」为未归属）。
const props = withDefaults(
  defineProps<{
    modelValue: number | null
    members: LedgerMember[]
    label?: string
  }>(),
  { label: '归属成员' },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: number | null): void
  (e: 'create-member', name: string): void
}>()

const adding = ref(false)
const draft = ref('')

function add() {
  const name = draft.value.trim()
  if (!name) return
  emit('create-member', name)
  draft.value = ''
  adding.value = false
}

function cancel() {
  adding.value = false
  draft.value = ''
}
</script>

<template>
  <div data-test="entry-member-picker">
    <span class="text-sm text-ink-soft">{{ label }}</span>
    <div class="mt-2.5 flex flex-wrap items-start gap-3">
      <button type="button" class="flex w-12 flex-col items-center cursor-pointer" data-test="entry-member-self" @click="emit('update:modelValue', null)">
        <span
          class="relative flex h-12 w-12 items-center justify-center rounded-full text-sm font-medium transition-colors"
          :class="modelValue === null ? 'bg-[#6C8FD6] text-white' : 'bg-slate-100 text-ink-soft'"
        >
          我
          <Check
            v-if="modelValue === null"
            class="absolute -bottom-0.5 -right-0.5 h-4 w-4 rounded-full bg-white p-0.5 text-[#6C8FD6]"
          />
        </span>
        <span class="mt-1.5 max-w-12 truncate text-[11px] text-ink-soft">我</span>
      </button>

      <button
        v-for="member in props.members"
        :key="member.id"
        type="button"
        class="flex w-12 flex-col items-center cursor-pointer"
        :data-test="`entry-member-${member.id}`"
        @click="emit('update:modelValue', member.id)"
      >
        <span
          class="relative flex h-12 w-12 items-center justify-center rounded-full text-sm font-medium transition-colors"
          :class="modelValue === member.id ? 'bg-ledger-ink text-white' : 'bg-slate-100 text-ink-soft'"
          :title="member.name"
        >
          {{ member.name.slice(0, 1) }}
          <Check
            v-if="modelValue === member.id"
            class="absolute -bottom-0.5 -right-0.5 h-4 w-4 rounded-full bg-white p-0.5 text-ledger-ink"
          />
        </span>
        <span class="mt-1.5 max-w-12 truncate text-[11px] text-ink-soft">{{ member.name }}</span>
      </button>

      <div v-if="!adding" class="flex w-12 flex-col items-center">
        <button
          type="button"
          class="flex h-12 w-12 items-center justify-center rounded-full border border-dashed border-slate-300 text-ink-faint transition-colors hover:border-ledger-ink hover:text-ledger-ink cursor-pointer"
          aria-label="添加成员"
          data-test="entry-member-add"
          @click="adding = true"
        >
          <Plus class="h-4 w-4" />
        </button>
        <span class="mt-1.5 text-[11px] text-ink-faint">添加成员</span>
      </div>
      <div v-else class="flex flex-col gap-1">
        <input
          v-model="draft"
          maxlength="32"
          placeholder="昵称，如「配偶」"
          class="w-28 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs outline-none focus:border-ledger-ink"
          data-test="entry-member-draft"
          @keyup.enter="add"
        />
        <div class="flex gap-1">
          <button type="button" class="flex-1 rounded-lg bg-ledger-ink px-2 py-1.5 text-xs text-white cursor-pointer" data-test="entry-member-submit" @click="add">
            添加
          </button>
          <button type="button" class="rounded-lg bg-slate-100 px-2 py-1.5 text-xs text-ink-soft cursor-pointer" @click="cancel">
            取消
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
