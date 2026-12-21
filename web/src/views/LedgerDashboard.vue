<script setup lang="ts">
import { computed, inject, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { ChevronDown, Plus, ShieldCheck } from 'lucide-vue-next'
import AssetTrendCard from '../components/ledger/AssetTrendCard.vue'
import LedgerConfirmDialog from '../components/ledger/LedgerConfirmDialog.vue'
import LedgerSummaryCard from '../components/ledger/LedgerSummaryCard.vue'
import MemberBar from '../components/ledger/MemberBar.vue'
import MemberFormDialog from '../components/ledger/MemberFormDialog.vue'
import MemberManagerDialog from '../components/ledger/MemberManagerDialog.vue'
import MoneyBucketsCard from '../components/ledger/MoneyBucketsCard.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import {
  buildSummaryView,
  createMember,
  deleteMember,
  errorMessage,
  getSummary,
  listSnapshots,
  updateMember,
  type LedgerMember,
  type LedgerSnapshot,
  type LedgerSummary,
  type MemberScope,
} from '../api/ledger'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { LEDGER_SETTINGS_KEY } from '../composables/useLedgerSettings'

const {
  meta,
  members,
  visibleMembers,
  accepting,
  error: metaError,
  consentRequired,
  load,
  loadMembers,
  accept,
} = useLedgerMeta()
const { hidden, toggle: toggleHidden } = useLedgerPrivacy()
const router = useRouter()
const openSettings = inject(LEDGER_SETTINGS_KEY, () => {})

const summary = ref<LedgerSummary | null>(null)
const snapshots = ref<LedgerSnapshot[]>([])
const loading = ref(true)
const error = ref('')
const excludeFixed = ref(false)
const privacyOpen = ref(false)

// 家庭成员：切换条（全部 / 我 / 各成员）+ 管理、新增、编辑、删除。
const memberScope = ref<MemberScope>('')
const managerOpen = ref(false)
const memberFormOpen = ref(false)
const memberRemoveOpen = ref(false)
const editingMember = ref<LedgerMember | null>(null)
const memberSaving = ref(false)
const memberDeleting = ref(false)
const memberError = ref('')

// 视图全部由聚合结果在本地推导：「排除固定资产」无需再请求一次接口。
const view = computed(() => (summary.value ? buildSummaryView(summary.value, excludeFixed.value) : null))
// 已添加过资产后右上角入口为「更新资产」，与资产组成页保持一致。
const hasAssets = computed(() => !!summary.value && summary.value.item_count > 0)
// 全量总资产：主卡里的净资产与负债率始终按全部资产口径展示，不随开关变化。
const fullTotalAsset = computed(() => (summary.value ? buildSummaryView(summary.value, false).totalAssetCents : 0))
const latestUpdatedAt = computed(() => summary.value?.updated_at ?? '')
// 元数据未就绪时不弹同意框，避免出现空版本号的告知书。
const consentGate = computed(() => !!meta.value && consentRequired.value)
const moneyBuckets = computed(() => summary.value?.money_buckets ?? [])

onMounted(bootstrap)

async function bootstrap() {
  loading.value = true
  await load()
  if (metaError.value) error.value = metaError.value
  if (consentRequired.value) {
    loading.value = false
    return
  }
  await loadData()
}

async function loadData() {
  loading.value = true
  error.value = ''
  try {
    const [summaryData, snapshotData] = await Promise.all([
      getSummary(memberScope.value),
      // 趋势快照失败不影响总资产与成员视图展示。
      listSnapshots('all').catch(() => []),
    ])
    summary.value = summaryData
    snapshots.value = snapshotData
  } catch (err) {
    error.value = errorMessage(err, '加载总览失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

async function handleAccept() {
  const ok = await accept()
  if (ok) await loadData()
}

// ── 家庭成员 ──────────────────────────────────────────────

async function selectScope(scope: MemberScope) {
  if (memberScope.value === scope) return
  memberScope.value = scope
  await loadData()
}

function openManager() {
  memberError.value = ''
  managerOpen.value = true
}

function openAddMember() {
  editingMember.value = null
  memberError.value = ''
  memberFormOpen.value = true
}

function openEditMember(member: LedgerMember) {
  editingMember.value = member
  memberError.value = ''
  memberFormOpen.value = true
}

async function submitMember(payload: { name: string; visible: boolean }) {
  memberSaving.value = true
  memberError.value = ''
  const edited = editingMember.value
  try {
    if (edited) await updateMember(edited.id, { name: payload.name, visible: payload.visible })
    else await createMember(payload.name, payload.visible)
    memberFormOpen.value = false
    editingMember.value = null
    await loadMembers()
    // 被隐藏的成员不再出现在切换条：当前正筛该成员时回到「全部」。
    if (edited && !payload.visible && memberScope.value === String(edited.id)) {
      memberScope.value = ''
      await loadData()
    }
  } catch (err) {
    memberError.value = errorMessage(err, '保存成员失败，请稍后重试')
  } finally {
    memberSaving.value = false
  }
}

function askRemoveMember() {
  memberError.value = ''
  memberRemoveOpen.value = true
}

async function confirmRemoveMember() {
  const target = editingMember.value
  if (!target) return
  memberDeleting.value = true
  memberError.value = ''
  try {
    await deleteMember(target.id)
    memberRemoveOpen.value = false
    memberFormOpen.value = false
    editingMember.value = null
    await loadMembers()
    if (memberScope.value === String(target.id)) {
      memberScope.value = ''
      await loadData()
    }
  } catch (err) {
    memberError.value = errorMessage(err, '删除成员失败，请稍后重试')
  } finally {
    memberDeleting.value = false
  }
}

</script>

<template>
  <div class="min-h-screen bg-gradient-to-b from-[#F2F5FA] via-[#F7F8FA] to-[#F7F8FA]">
    <div class="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8 lg:py-9">
      <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 class="text-2xl font-semibold tracking-tight text-ink sm:text-[28px]">家庭资产总览</h1>
          <p class="mt-1.5 text-sm text-ink-soft">每月更新一次，看清资产配置与家庭净资产的变化。</p>
        </div>
        <div class="flex items-center gap-2">
          <!-- 更新资产的唯一入口：进入按分类逐项更新的流程 -->
          <button
            type="button"
            class="inline-flex w-full items-center justify-center gap-1.5 rounded-2xl bg-ledger-ink px-5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-ledger-ink/20 transition-all hover:-translate-y-0.5 hover:bg-[#2B3A5C] cursor-pointer sm:w-auto"
            :data-test="hasAssets ? 'open-update-assets' : 'open-add-asset'"
            @click="router.push('/ledger/update')"
          >
            <Plus class="h-4 w-4" />
            {{ hasAssets ? '更新资产' : '添加资产' }}
          </button>
        </div>
      </header>

      <!-- 成员切换：全部 / 我 / 各成员；右侧进入家庭成员管理 -->
      <div v-if="!consentGate" class="mt-5 animate-fade-up">
        <MemberBar
          :members="visibleMembers"
          :active="memberScope"
          @update:active="selectScope"
          @manage="openManager"
        />
      </div>

      <p v-if="error" class="mt-4 rounded-2xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up" data-test="dashboard-error">
        {{ error }}
      </p>

      <!-- 首次使用：隐私告知入口 -->
      <div
        v-if="consentGate"
        class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-3xl border border-ledger-ink/10 bg-white p-5 shadow-[0_20px_45px_-32px_rgba(30,42,68,0.4)]"
        data-test="consent-banner"
      >
        <div class="flex items-start gap-3">
          <span class="flex h-10 w-10 items-center justify-center rounded-2xl bg-ledger-mist text-ledger-ink">
            <ShieldCheck class="h-4 w-4" />
          </span>
          <div>
            <p class="text-sm font-medium text-ink">记账前需要你单独同意敏感个人信息处理告知</p>
            <p class="mt-0.5 text-xs text-ink-faint">金额与资产名称属敏感个人信息，将加密存储且仅你本人可见。</p>
          </div>
        </div>
        <button
          type="button"
          class="rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[#2B3A5C] cursor-pointer"
          @click="handleAccept"
        >
          阅读并同意
        </button>
      </div>

      <div v-if="loading" class="mt-6 space-y-5" data-test="dashboard-skeleton">
        <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
          <div class="h-[320px] animate-pulse rounded-3xl bg-ledger-ink/10 lg:col-span-5" />
          <div class="h-[320px] animate-pulse rounded-3xl bg-white lg:col-span-7" />
        </div>
        <div class="h-[420px] animate-pulse rounded-3xl bg-white" />
      </div>

      <div v-else-if="view" class="mt-6 space-y-5">
        <div class="grid grid-cols-1 gap-5 lg:grid-cols-12 lg:items-stretch">
          <!-- 总资产主卡：总资产 / 净资产 / 负债率 -->
          <div class="lg:col-span-5 animate-fade-up">
            <LedgerSummaryCard
              :view="view"
              :full-total-asset-cents="fullTotalAsset"
              :updated-at="latestUpdatedAt"
              :has-foreign="summary?.has_foreign ?? false"
              :hidden="hidden"
              @update:exclude-fixed="excludeFixed = $event"
              @toggle-hidden="toggleHidden"
            />
          </div>

          <!-- 四笔钱配置 -->
          <div class="lg:col-span-7 animate-fade-up">
            <MoneyBucketsCard
              :buckets="moneyBuckets"
              :hidden="hidden"
              :total-asset-cents="fullTotalAsset"
              :insurance-policy-count="summary?.insurance_policy_count ?? 0"
            />
          </div>
        </div>

        <!-- 资产趋势 -->
        <div class="animate-fade-up">
          <AssetTrendCard :snapshots="snapshots" :hidden="hidden" />
        </div>
      </div>

      <!-- 隐私状态 -->
      <footer class="mt-6 overflow-hidden rounded-3xl border border-slate-200/70 bg-white/90 shadow-[0_20px_45px_-34px_rgba(30,42,68,0.35)] backdrop-blur">
        <div class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
          <button
            type="button"
            class="inline-flex items-center gap-2 text-xs text-ink-soft transition-colors hover:text-ledger-ink cursor-pointer"
            data-test="privacy-badge"
            @click="privacyOpen = !privacyOpen"
          >
            <span class="flex h-7 w-7 items-center justify-center rounded-full bg-ledger-down/10 text-ledger-down">
              <ShieldCheck class="h-4 w-4" />
            </span>
            <span class="font-medium">隐私保护已开启</span>
            <ChevronDown class="h-3.5 w-3.5 text-ink-faint transition-transform" :class="privacyOpen ? 'rotate-180' : ''" />
          </button>
          <div class="flex items-center gap-4 text-xs">
            <RouterLink to="/ledger/items" class="text-ink-soft transition-colors hover:text-ledger-ink">资产组成</RouterLink>
            <span class="h-3 w-px bg-slate-200" />
            <button
              type="button"
              class="text-ink-faint transition-colors hover:text-ink-soft cursor-pointer"
              data-test="open-settings"
              @click="openSettings"
            >
              数据导出与注销
            </button>
          </div>
        </div>
        <div
          v-if="privacyOpen"
          class="border-t border-slate-100 bg-slate-50/50 px-5 py-4 text-xs leading-relaxed text-ink-soft animate-fade-up"
        >
          金额、名称、备注与成员昵称均为 AES-256-GCM 密文，密钥按用户独立派生且不落库；业务表只保存不可逆伪名。
          注销账本后密钥被销毁，密文永久不可解。浏览器不会保存任何金额，切到后台会自动隐藏。
        </div>
      </footer>
    </div>

    <PrivacyConsentDialog
      :open="consentGate"
      :version="meta?.consent_policy_version ?? ''"
      :saving="accepting"
      :error="metaError"
      @accept="handleAccept"
    />
    <MemberManagerDialog
      :open="managerOpen"
      :members="members"
      @close="managerOpen = false"
      @add="openAddMember"
      @edit="openEditMember"
    />
    <MemberFormDialog
      :open="memberFormOpen"
      :mode="editingMember ? 'edit' : 'create'"
      :member="editingMember"
      :saving="memberSaving"
      :deleting="memberDeleting"
      :error="memberError"
      @close="memberFormOpen = false"
      @submit="submitMember"
      @remove="askRemoveMember"
    />
    <LedgerConfirmDialog
      v-if="memberRemoveOpen && editingMember"
      title="删除该成员？"
      :message="`「${editingMember.name}」将被删除，历史记录仍保留成员昵称快照，不会丢失数据。`"
      confirm-text="确认删除"
      danger
      :busy="memberDeleting"
      :error="memberError"
      @close="memberRemoveOpen = false"
      @confirm="confirmRemoveMember"
    />
  </div>
</template>
