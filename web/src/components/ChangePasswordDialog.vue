<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Eye, EyeOff, KeyRound, Lock } from 'lucide-vue-next'
import { changePassword } from '../api'
import { usePasswordStrength } from '../composables/usePasswordStrength'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'changed'): void
}>()

const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const showOld = ref(false)
const showNew = ref(false)
const saving = ref(false)
const errorMsg = ref('')

// 与后端规则一致：新密码 8-64 位且不能与当前密码相同。
const newValid = computed(() => newPassword.value.length >= 8 && newPassword.value.length <= 64)
const confirmValid = computed(() => confirmPassword.value.length > 0 && confirmPassword.value === newPassword.value)
const sameAsOld = computed(() => oldPassword.value.length > 0 && newPassword.value === oldPassword.value)
const canSubmit = computed(
  () => oldPassword.value.length > 0 && newValid.value && confirmValid.value && !sameAsOld.value && !saving.value,
)
const { strength, barClass } = usePasswordStrength(newPassword)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    oldPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    showOld.value = false
    showNew.value = false
    errorMsg.value = ''
  },
  { immediate: true },
)

function close() {
  if (saving.value) return
  emit('close')
}

async function handleSubmit() {
  if (!canSubmit.value) return
  saving.value = true
  errorMsg.value = ''
  try {
    await changePassword(oldPassword.value, newPassword.value)
    emit('changed')
    emit('close')
  } catch (err) {
    const data = (err as { response?: { data?: { message?: string } } })?.response?.data
    errorMsg.value = data?.message || '修改密码失败，请稍后重试'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-ink/40 p-4 backdrop-blur-sm"
    data-test="change-password-dialog"
    @click.self="close"
  >
    <div class="w-full max-w-sm rounded-2xl border border-slate-200/80 bg-white p-6 shadow-xl animate-fade-up">
      <div class="flex items-center gap-2">
        <span class="flex h-9 w-9 items-center justify-center rounded-xl bg-primary/10 text-primary">
          <KeyRound class="h-4 w-4" />
        </span>
        <div>
          <h2 class="text-lg font-semibold text-ink">修改登录密码</h2>
          <p class="text-xs text-ink-faint">修改后请使用新密码登录，密码长度 8-64 位</p>
        </div>
      </div>

      <form class="mt-4 space-y-3.5" @submit.prevent="handleSubmit">
        <div>
          <label for="cp-old-password" class="block text-xs font-medium text-ink-soft">当前密码</label>
          <div class="relative mt-1.5">
            <Lock class="absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-faint" />
            <input
              id="cp-old-password"
              v-model="oldPassword"
              :type="showOld ? 'text' : 'password'"
              autocomplete="current-password"
              placeholder="请输入当前密码"
              data-test="old-password-input"
              class="w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-10 pr-10 text-sm text-ink placeholder:text-ink-faint outline-none transition-shadow focus:border-primary focus:ring-2 focus:ring-primary/15"
              @input="errorMsg = ''"
            />
            <button
              type="button"
              class="absolute right-3 top-1/2 -translate-y-1/2 text-ink-faint transition-colors hover:text-ink-soft cursor-pointer"
              :aria-label="showOld ? '隐藏当前密码' : '显示当前密码'"
              @click="showOld = !showOld"
            >
              <EyeOff v-if="showOld" class="h-4 w-4" />
              <Eye v-else class="h-4 w-4" />
            </button>
          </div>
        </div>

        <div>
          <label for="cp-new-password" class="block text-xs font-medium text-ink-soft">新密码</label>
          <div class="relative mt-1.5">
            <Lock class="absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-faint" />
            <input
              id="cp-new-password"
              v-model="newPassword"
              :type="showNew ? 'text' : 'password'"
              autocomplete="new-password"
              placeholder="至少 8 位字符"
              data-test="new-password-input"
              class="w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-10 pr-10 text-sm text-ink placeholder:text-ink-faint outline-none transition-shadow focus:border-primary focus:ring-2 focus:ring-primary/15"
              @input="errorMsg = ''"
            />
            <button
              type="button"
              class="absolute right-3 top-1/2 -translate-y-1/2 text-ink-faint transition-colors hover:text-ink-soft cursor-pointer"
              :aria-label="showNew ? '隐藏新密码' : '显示新密码'"
              @click="showNew = !showNew"
            >
              <EyeOff v-if="showNew" class="h-4 w-4" />
              <Eye v-else class="h-4 w-4" />
            </button>
          </div>
          <p v-if="newPassword && !newValid" class="mt-1.5 text-xs text-red-600">新密码长度需为 8-64 位</p>
          <p v-else-if="sameAsOld" class="mt-1.5 text-xs text-red-600">新密码不能与当前密码相同</p>
          <div v-else-if="newPassword" class="mt-2">
            <div class="flex gap-1.5" aria-hidden="true">
              <div
                v-for="i in 3"
                :key="i"
                class="h-1 flex-1 rounded-full transition-colors duration-300"
                :class="i <= strength.score ? barClass.active : 'bg-slate-200'"
              />
            </div>
            <p class="mt-1 text-xs" :class="barClass.text">密码强度：{{ strength.label }}</p>
          </div>
        </div>

        <div>
          <label for="cp-confirm-password" class="block text-xs font-medium text-ink-soft">确认新密码</label>
          <div class="relative mt-1.5">
            <Lock class="absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-faint" />
            <input
              id="cp-confirm-password"
              v-model="confirmPassword"
              :type="showNew ? 'text' : 'password'"
              autocomplete="new-password"
              placeholder="请再次输入新密码"
              data-test="confirm-password-input"
              class="w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-10 pr-3.5 text-sm text-ink placeholder:text-ink-faint outline-none transition-shadow focus:border-primary focus:ring-2 focus:ring-primary/15"
              @input="errorMsg = ''"
            />
          </div>
          <p v-if="confirmPassword && !confirmValid" class="mt-1.5 text-xs text-red-600">两次输入的密码不一致</p>
        </div>

        <p v-if="errorMsg" class="text-xs text-red-600" data-test="password-error">{{ errorMsg }}</p>

        <div class="flex justify-end gap-2 pt-1">
          <button
            type="button"
            class="rounded-xl px-4 py-2 text-sm font-medium text-ink-soft transition-colors hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer"
            :disabled="saving"
            data-test="password-cancel"
            @click="close"
          >
            取消
          </button>
          <button
            type="button"
            class="rounded-xl bg-primary px-4 py-2 text-sm font-semibold text-white shadow-md shadow-blue-500/20 transition-colors hover:bg-primary-light disabled:cursor-not-allowed disabled:bg-slate-300 disabled:shadow-none cursor-pointer"
            :disabled="!canSubmit"
            data-test="password-save"
            @click="handleSubmit"
          >
            {{ saving ? '保存中…' : '保存' }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
