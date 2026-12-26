<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router'
import { Camera, BookOpen, BookMarked, Search, User, LogIn, ChevronDown, Pencil, Wallet, PieChart, List, TrendingUp, ReceiptText, Settings, KeyRound, Eye, EyeOff } from 'lucide-vue-next'
import { ref, computed, watch } from 'vue'
import { useAuth } from './composables/useAuth'
import { useAppBrand } from './composables/useAppBrand'
import { getMe, updateMyName } from './api'
import ChangePasswordDialog from './components/ChangePasswordDialog.vue'
import LedgerSettingsDialog from './components/ledger/LedgerSettingsDialog.vue'
import { invalidateLedgerMetaCache } from './composables/useLedgerMeta'
import { useLedgerPrivacy } from './composables/useLedgerPrivacy'

const route = useRoute()
const router = useRouter()
const { isLoggedIn, logout } = useAuth()
const { hidden: ledgerHidden, toggle: toggleLedgerHidden } = useLedgerPrivacy()
const active = computed(() => route.name)

// 应用外壳按路由前缀切换：/poetry* 古诗文、/ledger* 家庭资产账本、
// 其余为错题本应用；登录/注册页按 redirect 归属，用户菜单各应用共享。
const { isPoetry, isLedger } = useAppBrand()

// 账本应用内导航（顺序与页面信息层级一致）。
const ledgerNav = [
  { name: 'ledger-dashboard', to: '/ledger', label: '总览', icon: PieChart },
  { name: 'ledger-items', to: '/ledger/items', label: '资产组成', icon: List },
  { name: 'ledger-cashflow', to: '/ledger/cashflow', label: '现金流', icon: ReceiptText },
  { name: 'ledger-returns', to: '/ledger/returns', label: '投资收益', icon: TrendingUp },
]

// 未登录时点「登录」：保留当前所在应用，登录后回到原页面（登录页自身不重复带参）。
const loginTarget = computed(() =>
  route.path === '/login' ? '/login' : { path: '/login', query: { redirect: route.fullPath } })

function handleLogout() {
  // 退出登录并回到主页（未登录形态）。
  menuOpen.value = false
  logout()
  router.push('/home')
}

// ── 当前用户昵称（个人中心）────────────────────────────
const displayName = ref('同学')
const menuOpen = ref(false)
const editOpen = ref(false)
const editName = ref('')
const saving = ref(false)
const editError = ref('')

// ── 修改登录密码 ────────────────────────────────────────
const passwordOpen = ref(false)

function openChangePassword() {
  menuOpen.value = false
  passwordOpen.value = true
}

// ── 账本设置（导入恢复、导出全部数据、注销账本）──────────
const settingsOpen = ref(false)
const ledgerViewKey = ref(0)

function openSettings() {
  menuOpen.value = false
  settingsOpen.value = true
}

function handleLedgerImported() {
  // 导入覆盖当前账本数据：重建当前账本页面以重新拉取条目、成员与汇总。
  ledgerViewKey.value += 1
}

function handleLedgerPurged() {
  // 注销会清除同意留痕与全部账本数据：清空共享缓存并重建当前页面。
  invalidateLedgerMetaCache()
  settingsOpen.value = false
  ledgerViewKey.value += 1
}

// 登录态变化时拉取/重置用户信息。
watch(isLoggedIn, (loggedIn) => {
  if (loggedIn) {
    loadMe()
  } else {
    displayName.value = '同学'
    menuOpen.value = false
    passwordOpen.value = false
    settingsOpen.value = false
  }
}, { immediate: true })

watch(isLedger, (inLedger) => {
  if (!inLedger) settingsOpen.value = false
})

async function loadMe() {
  try {
    const user = await getMe()
    if (user.name?.trim()) displayName.value = user.name.trim()
  } catch (err) {
    console.error('加载用户信息失败', err)
  }
}

function openEdit() {
  menuOpen.value = false
  editName.value = displayName.value === '同学' ? '' : displayName.value
  editError.value = ''
  editOpen.value = true
}

async function handleSaveName() {
  const name = editName.value.trim()
  if (!name) {
    editError.value = '昵称不能为空'
    return
  }
  saving.value = true
  editError.value = ''
  try {
    const user = await updateMyName(name)
    displayName.value = user.name || name
    editOpen.value = false
  } catch (err) {
    const data = (err as { response?: { data?: { message?: string } } })?.response?.data
    editError.value = data?.message || '保存失败，请稍后重试'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex flex-col">
    <!-- 顶部导航栏 -->
    <header
      class="fixed top-0 inset-x-0 z-40 h-16 bg-white/80 backdrop-blur-md border-b border-slate-200/60"
    >
      <div class="mx-auto flex h-full max-w-7xl items-center justify-between gap-2 px-3 sm:px-6 lg:px-8">
        <div class="flex min-w-0 items-center gap-2">
          <div
            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl shadow-lg transition-colors sm:h-9 sm:w-9"
            :class="isPoetry
              ? 'bg-poetry-cinnabar shadow-poetry-cinnabar/25'
              : isLedger
                ? 'bg-gradient-to-br from-ledger-ink to-[#3A4B72] shadow-slate-500/25'
                : 'bg-gradient-to-br from-primary to-primary-light shadow-blue-500/20'"
          >
            <BookMarked v-if="isPoetry" class="w-5 h-5 text-white" />
            <Wallet v-else-if="isLedger" class="w-5 h-5 text-white" />
            <BookOpen v-else class="w-5 h-5 text-white" />
          </div>
          <RouterLink
            :to="isPoetry ? '/poetry' : isLedger ? '/ledger' : '/home'"
            class="truncate text-base font-semibold tracking-tight text-ink cursor-pointer sm:text-lg"
            data-test="app-brand"
          >
            <span class="sr-only sm:not-sr-only">{{ isPoetry ? 'Peak 古诗文' : isLedger ? 'Peak 家庭账本' : 'Peak 错题本' }}</span>
          </RouterLink>
          <button
            v-if="isLoggedIn && isLedger"
            type="button"
            class="ml-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-ink-soft transition-colors hover:bg-slate-100 hover:text-ledger-ink cursor-pointer"
            :aria-label="ledgerHidden ? '显示金额' : '隐藏金额'"
            data-test="app-ledger-eye"
            @click="toggleLedgerHidden"
          >
            <EyeOff v-if="ledgerHidden" class="h-4 w-4" />
            <Eye v-else class="h-4 w-4" />
          </button>
        </div>
        <nav class="flex items-center gap-1">
          <!-- 古诗文应用导航（浏览免登录，访客可见） -->
          <template v-if="isPoetry">
            <RouterLink
              to="/poetry"
              class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium transition-colors"
              :class="active === 'poetry-dashboard' ? 'bg-poetry-cinnabar/10 text-poetry-cinnabar' : 'text-ink-soft hover:bg-slate-100'"
            >
              <BookMarked class="w-4 h-4" />
              总览
            </RouterLink>
            <RouterLink
              to="/poetry/list"
              class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium transition-colors"
              :class="active === 'poetry-list' ? 'bg-poetry-cinnabar/10 text-poetry-cinnabar' : 'text-ink-soft hover:bg-slate-100'"
            >
              <Search class="w-4 h-4" />
              篇目检索
            </RouterLink>
          </template>
          <!-- 家庭资产账本导航（私有数据，需登录） -->
          <template v-if="isLoggedIn && isLedger">
            <RouterLink
              v-for="item in ledgerNav"
              :key="item.name"
              :to="item.to"
              class="flex shrink-0 items-center gap-1.5 rounded-lg px-2 py-2 text-sm font-medium transition-colors md:px-3"
              :class="(route.meta.nav ?? active) === item.name ? 'bg-ledger-ink/10 text-ledger-ink' : 'text-ink-soft hover:bg-slate-100'"
              :aria-label="item.label"
              :title="item.label"
              :data-test="`nav-${item.name}`"
            >
              <component :is="item.icon" class="h-4 w-4 shrink-0" />
              <span class="hidden md:inline">{{ item.label }}</span>
            </RouterLink>
          </template>
          <!-- 错题本应用导航 -->
          <template v-if="isLoggedIn && !isPoetry && !isLedger">
            <RouterLink
              to="/entry"
              class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium transition-colors"
              :class="active === 'entry' ? 'bg-primary/10 text-primary' : 'text-ink-soft hover:bg-slate-100'"
            >
              <Camera class="w-4 h-4" />
              录入错题
            </RouterLink>
            <RouterLink
              to="/list"
              class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium transition-colors"
              :class="active === 'list' ? 'bg-primary/10 text-primary' : 'text-ink-soft hover:bg-slate-100'"
            >
              <BookOpen class="w-4 h-4" />
              错题本
            </RouterLink>
          </template>
          <!-- 古诗文为独立应用：错题本导航不放置其入口，通过独立域名/地址访问 -->
          <div class="ml-1 flex shrink-0 items-center border-l border-slate-200 pl-1 sm:ml-3 sm:pl-3">
            <template v-if="isLoggedIn">
              <!-- 用户菜单：展示真实昵称，点击展开个人中心入口 -->
              <div class="relative">
                <button
                  class="flex items-center gap-1.5 rounded-lg px-1.5 py-1.5 transition-colors hover:bg-slate-100 cursor-pointer sm:gap-2 sm:px-2"
                  :aria-label="`用户菜单：${displayName}`"
                  data-test="user-menu-trigger"
                  @click="menuOpen = !menuOpen"
                >
                  <div class="flex h-7 w-7 items-center justify-center rounded-full bg-gradient-to-br from-primary/20 to-primary-light/30 sm:h-8 sm:w-8">
                    <User class="h-4 w-4 text-primary" />
                  </div>
                  <span class="hidden max-w-24 truncate text-sm font-medium text-ink sm:inline">{{ displayName }}</span>
                  <ChevronDown class="h-3.5 w-3.5 text-ink-faint" :class="menuOpen ? 'rotate-180' : ''" />
                </button>
                <div
                  v-if="menuOpen"
                  class="absolute right-0 top-full mt-2 w-44 bg-white rounded-xl border border-slate-200/80 shadow-lg py-1.5 animate-fade-up"
                >
                  <button
                    class="w-full flex items-center gap-2 px-3.5 py-2 text-sm text-ink-soft hover:bg-surface-tint hover:text-primary transition-colors cursor-pointer"
                    data-test="edit-name-trigger"
                    @click="openEdit"
                  >
                    <Pencil class="w-4 h-4" />
                    修改昵称
                  </button>
                  <button
                    class="w-full flex items-center gap-2 px-3.5 py-2 text-sm text-ink-soft hover:bg-surface-tint hover:text-primary transition-colors cursor-pointer"
                    data-test="change-password-trigger"
                    @click="openChangePassword"
                  >
                    <KeyRound class="w-4 h-4" />
                    修改密码
                  </button>
                  <button
                    v-if="isLedger"
                    class="w-full flex items-center gap-2 px-3.5 py-2 text-sm text-ink-soft hover:bg-surface-tint hover:text-primary transition-colors cursor-pointer"
                    data-test="settings-trigger"
                    @click="openSettings"
                  >
                    <Settings class="w-4 h-4" />
                    设置
                  </button>
                  <button
                    class="w-full flex items-center gap-2 px-3.5 py-2 text-sm text-ink-soft hover:bg-red-50 hover:text-red-600 transition-colors cursor-pointer"
                    @click="handleLogout"
                  >
                    <LogIn class="w-4 h-4 rotate-180" />
                    退出登录
                  </button>
                </div>
              </div>
            </template>
            <RouterLink
              v-else
              :to="loginTarget"
              class="inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-primary px-3 py-2 text-sm font-semibold text-white shadow-md shadow-blue-500/20 transition-colors hover:bg-primary-light cursor-pointer sm:px-4"
            >
              <LogIn class="w-4 h-4" />
              登录
            </RouterLink>
          </div>
        </nav>
      </div>
    </header>

    <!-- 主内容区 -->
    <main class="flex-1 pt-16" @click="menuOpen = false">
      <RouterView :key="ledgerViewKey" />
    </main>

    <!-- 修改昵称弹窗 -->
    <div
      v-if="editOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-ink/40 backdrop-blur-sm p-4"
      @click.self="editOpen = false"
    >
      <div class="w-full max-w-sm bg-white rounded-2xl border border-slate-200/80 shadow-xl p-6 animate-fade-up">
        <h2 class="text-lg font-semibold text-ink">修改昵称</h2>
        <p class="mt-1 text-xs text-ink-faint">昵称将显示在顶部导航栏，最长 32 个字符</p>
        <input
          v-model="editName"
          type="text"
          maxlength="32"
          placeholder="请输入新昵称"
          data-test="nickname-input"
          class="mt-4 w-full px-3.5 py-2.5 rounded-xl border border-slate-200 bg-white text-sm text-ink placeholder:text-ink-faint outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 transition-shadow"
          @keyup.enter="handleSaveName"
        />
        <p v-if="editError" class="mt-1.5 text-xs text-red-600">{{ editError }}</p>
        <div class="mt-5 flex justify-end gap-2">
          <button
            class="px-4 py-2 rounded-xl text-sm font-medium text-ink-soft hover:bg-slate-100 transition-colors cursor-pointer"
            @click="editOpen = false"
          >
            取消
          </button>
          <button
            class="px-4 py-2 rounded-xl bg-primary text-white text-sm font-semibold shadow-md shadow-blue-500/20 hover:bg-primary-light transition-colors cursor-pointer disabled:cursor-not-allowed disabled:bg-slate-300 disabled:shadow-none"
            :disabled="saving"
            data-test="nickname-save"
            @click="handleSaveName"
          >
            保存
          </button>
        </div>
      </div>
    </div>

    <ChangePasswordDialog
      v-if="isLoggedIn"
      :open="passwordOpen"
      @close="passwordOpen = false"
    />

    <LedgerSettingsDialog
      v-if="isLoggedIn && isLedger"
      :open="settingsOpen"
      @close="settingsOpen = false"
      @imported="handleLedgerImported"
      @purged="handleLedgerPurged"
    />
  </div>
</template>
