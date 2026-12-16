<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, ChevronRight, Plus, Shield, Trash2 } from 'lucide-vue-next'
import InsurancePolicyForm from '../components/ledger/InsurancePolicyForm.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import RiskTypeSheet from '../components/ledger/RiskTypeSheet.vue'
import {
  createInsurancePolicy,
  createMember,
  deleteInsurancePolicy,
  errorMessage,
  getSummary,
  listInsurancePolicies,
  listItems,
  updateItem,
  type InsurancePolicy,
  type InsurancePolicyInput,
  type LedgerInsuranceCategoryMeta,
  type LedgerInsuranceFrequencyMeta,
  type LedgerItem,
  type LedgerRiskMeta,
  type LedgerSummary,
  type RiskType,
} from '../api/ledger'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { formatCents, MONEY_MASK } from '../utils/money'

// 四笔钱配置流程：为什么要分配 → 标记资产类别 → 保险保单配置。
type Step = 'intro' | 'mark' | 'insurance'

const router = useRouter()
const { meta, members, visibleMembers, accepting, error: metaError, consentRequired, load, loadMembers, accept } =
  useLedgerMeta()
const { hidden } = useLedgerPrivacy()

const FALLBACK_RISKS: LedgerRiskMeta[] = [
  { key: 'cash', label: '活钱', description: '随时可用的钱，包括日常花销和紧急备用金' },
  { key: 'stable', label: '稳健', description: '未来 1-3 年内要用到的钱，或追求稳健增值的资金' },
  { key: 'long', label: '长期', description: '5 年以上不用的闲钱，用于长期投资获取更高收益' },
  { key: 'none', label: '不标记', description: '自住房产、负债等不属于四笔钱的资产无需标记' },
]

const FALLBACK_CATEGORIES: LedgerInsuranceCategoryMeta[] = [
  { key: 'accident', label: '意外' },
  { key: 'medical', label: '医疗' },
  { key: 'critical', label: '重疾' },
  { key: 'life', label: '寿险' },
  { key: 'other', label: '其他' },
]

const FALLBACK_FREQUENCIES: LedgerInsuranceFrequencyMeta[] = [
  { key: 'yearly', label: '年度缴费', months: 1 },
  { key: 'quarterly', label: '季度缴费', months: 4 },
  { key: 'monthly', label: '月度缴费', months: 12 },
]

const BUCKET_META: { key: 'cash' | 'stable' | 'long'; label: string; color: string; range: string; desc: string }[] = [
  {
    key: 'cash',
    label: '活钱',
    color: '#E58B8B',
    range: '1 年以内',
    desc: '用于打理零花钱，应对日常开支充当备用金，随时可能被用到。',
  },
  {
    key: 'stable',
    label: '稳健',
    color: '#55B4D0',
    range: '1~5 年',
    desc: '用于打理未来 1~3 年内有具体用途的钱，愿意承受一定波动换取更高收益。',
  },
  {
    key: 'long',
    label: '长期',
    color: '#5B61AC',
    range: '5 年以上',
    desc: '留好保险、活钱和稳健要用的钱后，用 5 年以上闲置资金做长期投资。',
  },
]

const step = ref<Step>('intro')
const summary = ref<LedgerSummary | null>(null)
const items = ref<LedgerItem[]>([])
const policies = ref<InsurancePolicy[]>([])
const loading = ref(true)
const error = ref('')

const sheetOpen = ref(false)
const selectedItem = ref<LedgerItem | null>(null)
const riskSaving = ref(false)
const riskError = ref('')

const policyFormOpen = ref(false)
const policySaving = ref(false)
const policyError = ref('')

const consentGate = computed(() => !!meta.value && consentRequired.value)
const riskOptions = computed<LedgerRiskMeta[]>(() => {
  const list = meta.value?.risk_types?.length ? meta.value.risk_types : FALLBACK_RISKS
  return list.map((item) => ({
    ...item,
    description: item.description || FALLBACK_RISKS.find((f) => f.key === item.key)?.description || '',
  }))
})
const insuranceCategories = computed(() => meta.value?.insurance?.categories ?? FALLBACK_CATEGORIES)
const insuranceFrequencies = computed(() => meta.value?.insurance?.frequencies ?? FALLBACK_FREQUENCIES)

const bucketMap = computed(() => {
  const map = new Map<string, { amount_cents: number; count: number }>()
  for (const bucket of summary.value?.money_buckets ?? []) map.set(bucket.key, bucket)
  return map
})

const bucketColumns = computed(() =>
  BUCKET_META.map((item) => ({
    ...item,
    amount: bucketMap.value.get(item.key)?.amount_cents ?? 0,
    count: bucketMap.value.get(item.key)?.count ?? 0,
  })),
)

const introColumns = computed(() =>
  BUCKET_META.map((item) => ({
    ...item,
    description:
      riskOptions.value.find((r) => r.key === item.key)?.description ||
      item.desc,
  })),
)

const annualPremiumCents = computed(() =>
  policies.value.reduce((sum, policy) => sum + policy.annual_premium_cents, 0),
)

const assetGroups = computed(() => {
  const categories = meta.value?.categories ?? []
  const groups: { key: string; label: string; items: LedgerItem[] }[] = []
  for (const category of categories) {
    if (category.kind === 'liability') continue
    const list = items.value.filter((item) => item.category === category.key)
    if (!list.length) continue
    groups.push({ key: category.key, label: category.label, items: list })
  }
  // 元数据未覆盖到的分类兜底展示，避免资产在标记页消失。
  const known = new Set(categories.map((c) => c.key))
  for (const item of items.value) {
    if (known.has(item.category)) continue
    let group = groups.find((g) => g.key === item.category)
    if (!group) {
      group = { key: item.category, label: item.category, items: [] }
      groups.push(group)
    }
    group.items.push(item)
  }
  return groups
})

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

async function handleAccept() {
  const ok = await accept()
  if (ok) await loadData()
}

async function loadAllItems(): Promise<LedgerItem[]> {
  const limit = 100
  const first = await listItems({ limit, offset: 0 })
  const all = [...first.items]
  let guard = 1
  while (all.length < first.total && first.items.length > 0 && guard < 50) {
    const page = await listItems({ limit, offset: all.length })
    if (!page.items.length) break
    all.push(...page.items)
    guard++
  }
  return all
}

async function loadData() {
  loading.value = true
  error.value = ''
  try {
    const [summaryData, itemData, policyData] = await Promise.all([
      getSummary(''),
      loadAllItems(),
      listInsurancePolicies(),
    ])
    summary.value = summaryData
    items.value = itemData
    policies.value = policyData
  } catch (err) {
    error.value = errorMessage(err, '加载四笔钱配置失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

function goBack() {
  if (step.value === 'mark') step.value = 'intro'
  else if (step.value === 'insurance') step.value = 'mark'
  else router.push('/ledger')
}

function amountText(cents: number): string {
  return hidden.value ? MONEY_MASK : formatCents(cents)
}

function riskLabel(key: RiskType): string {
  return riskOptions.value.find((item) => item.key === key)?.label ?? key
}

function riskButtonText(item: LedgerItem): string {
  return item.risk_type && item.risk_type !== 'none' ? riskLabel(item.risk_type) : '选择类别'
}

function memberLabel(item: { member_id: number | null; member_name?: string; insured_name?: string }): string {
  if (item.member_id === null) return '我'
  return item.member_name || item.insured_name || '成员'
}

function openRiskSheet(item: LedgerItem) {
  selectedItem.value = item
  riskError.value = ''
  sheetOpen.value = true
}

async function applyRisk(risk: RiskType) {
  const item = selectedItem.value
  if (!item || riskSaving.value) return
  if (item.risk_type === risk) {
    sheetOpen.value = false
    return
  }
  riskSaving.value = true
  riskError.value = ''
  try {
    const updated = await updateItem(
      item.id,
      {
        name: item.name,
        category: item.category,
        sub_type: item.sub_type,
        amount_cents: item.amount_cents,
        currency: item.currency,
        risk_type: risk,
        member_id: item.member_id,
        note: item.note,
      },
      item.version,
    )
    items.value = items.value.map((current) => (current.id === item.id ? updated : current))
    summary.value = await getSummary('')
    sheetOpen.value = false
  } catch (err) {
    const status = (err as { response?: { status?: number } })?.response?.status
    riskError.value =
      status === 409 ? '该条目已在其他窗口被修改，请刷新后重试' : errorMessage(err, '保存类别失败，请稍后重试')
  } finally {
    riskSaving.value = false
  }
}

function openPolicyForm() {
  policyError.value = ''
  policyFormOpen.value = true
}

async function submitPolicy(input: InsurancePolicyInput) {
  policySaving.value = true
  policyError.value = ''
  try {
    await createInsurancePolicy(input)
    policyFormOpen.value = false
    const [summaryData, policyData] = await Promise.all([getSummary(''), listInsurancePolicies()])
    summary.value = summaryData
    policies.value = policyData
  } catch (err) {
    policyError.value = errorMessage(err, '保存保单失败，请稍后重试')
  } finally {
    policySaving.value = false
  }
}

async function handleCreateMember(name: string) {
  try {
    await createMember(name)
    await loadMembers()
  } catch (err) {
    policyError.value = errorMessage(err, '添加成员失败')
  }
}

async function removePolicy(policy: InsurancePolicy) {
  error.value = ''
  try {
    await deleteInsurancePolicy(policy.id)
    const [summaryData, policyData] = await Promise.all([getSummary(''), listInsurancePolicies()])
    summary.value = summaryData
    policies.value = policyData
  } catch (err) {
    error.value = errorMessage(err, '删除保单失败，请稍后重试')
  }
}
</script>

<template>
  <div class="min-h-screen bg-[#F7F8FA]">
    <div class="mx-auto max-w-xl px-6 pb-28 pt-6">
      <div class="flex items-center gap-3">
        <button
          type="button"
          class="flex h-10 w-10 items-center justify-center rounded-full bg-white text-ink shadow-sm ring-1 ring-slate-200/70 transition-colors hover:bg-slate-50 cursor-pointer"
          aria-label="返回"
          data-test="money-config-back"
          @click="goBack"
        >
          <ArrowLeft class="h-4 w-4" />
        </button>
      </div>

      <p
        v-if="error"
        class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up"
        data-test="money-config-error"
      >
        {{ error }}
      </p>

      <div v-if="loading" class="mt-6 space-y-3" data-test="money-config-skeleton">
        <div class="h-8 w-48 animate-pulse rounded-lg bg-slate-200/70" />
        <div class="h-40 animate-pulse rounded-2xl bg-white" />
        <div class="h-24 animate-pulse rounded-2xl bg-white" />
      </div>

      <template v-else>
        <!-- Step 1：为什么要分配好四笔钱 -->
        <template v-if="step === 'intro'">
          <h1 class="mt-4 text-2xl font-semibold tracking-tight text-ink" data-test="intro-title">
            为什么要分配好四笔钱？
          </h1>
          <p class="mt-2 text-sm leading-relaxed text-ink-soft">
            按用钱期限和用途把家庭资产分成四笔：活钱、稳健、长期与保险。每笔钱各司其职，才能在需要用钱时不打乱长期计划。
          </p>

          <div class="mt-5 grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div
              v-for="column in introColumns"
              :key="column.key"
              class="rounded-2xl border border-slate-100 bg-white px-4 py-4"
              :data-test="`intro-bucket-${column.key}`"
            >
              <div class="flex items-center gap-1.5">
                <span class="h-2 w-2 rounded-full" :style="{ backgroundColor: column.color }" />
                <span class="text-sm font-medium" :style="{ color: column.color }">{{ column.label }}</span>
              </div>
              <p class="mt-1 text-xs text-ink-faint">{{ column.range }}</p>
              <p class="mt-2 text-xs leading-relaxed text-ink-soft">{{ column.description }}</p>
            </div>
          </div>

          <div
            class="mt-5 flex items-center justify-between gap-3 rounded-2xl border border-[#E8DFD2] bg-[#FBF8F3] px-4 py-4"
            data-test="intro-insurance-summary"
          >
            <div class="flex items-center gap-2.5">
              <span class="flex h-9 w-9 items-center justify-center rounded-xl bg-white text-[#A5814C] ring-1 ring-inset ring-[#E8DFD2]">
                <Shield class="h-4 w-4" />
              </span>
              <div>
                <p class="text-sm font-medium text-[#8F6F3E]">保险</p>
                <p class="text-xs text-ink-soft">
                  共 {{ policies.length }} 项，每年保费
                  <span class="font-semibold tabular-nums text-ink">{{ amountText(annualPremiumCents) }}</span>
                  元
                </p>
              </div>
            </div>
            <ChevronRight class="h-4 w-4 text-[#B6A17D]" />
          </div>

          <button
            type="button"
            class="mt-8 w-full rounded-full bg-primary py-4 text-base font-medium text-white transition-colors hover:bg-primary-light cursor-pointer"
            data-test="intro-next"
            @click="step = 'mark'"
          >
            下一步
          </button>
        </template>

        <!-- Step 2：标记资产类别 -->
        <template v-else-if="step === 'mark'">
          <h1 class="mt-4 text-2xl font-semibold tracking-tight text-ink" data-test="mark-title">四笔钱配置</h1>
          <h2 class="mt-5 text-base font-semibold text-ink">标记资产</h2>

          <div class="mt-3 grid grid-cols-3 gap-3">
            <div
              v-for="column in bucketColumns"
              :key="column.key"
              class="rounded-2xl border border-slate-100 bg-white px-2.5 py-4 text-center"
              :data-test="`mark-bucket-${column.key}`"
            >
              <div class="flex items-center justify-center gap-1">
                <span class="h-2 w-2 rounded-full" :style="{ backgroundColor: column.color }" />
                <span class="text-sm font-medium" :style="{ color: column.color }">{{ column.label }}</span>
              </div>
              <p class="mt-2 text-sm font-semibold tabular-nums text-ink" :data-test="`mark-bucket-amount-${column.key}`">
                {{ amountText(column.amount) }}
              </p>
              <p class="mt-1 text-[11px] text-ink-faint">
                {{ column.count > 0 ? `${column.count} 项资产` : '没有资产' }}
              </p>
            </div>
          </div>

          <div v-if="!assetGroups.length" class="mt-5 rounded-2xl bg-white px-4 py-6 text-center text-sm text-ink-faint">
            暂无资产，请先在总览更新资产。
          </div>

          <section
            v-for="group in assetGroups"
            :key="group.key"
            class="mt-4 rounded-2xl bg-white px-4 py-3"
            :data-test="`mark-group-${group.key}`"
          >
            <p class="text-xs font-medium text-ink-faint">{{ group.label }}</p>
            <ul class="mt-1 divide-y divide-slate-100">
              <li
                v-for="item in group.items"
                :key="item.id"
                class="flex items-center justify-between gap-3 py-3"
                :data-test="`mark-item-${item.id}`"
              >
                <div class="min-w-0 flex-1">
                  <p class="truncate text-sm text-ink">{{ item.name }}</p>
                  <p class="mt-0.5 text-[11px] text-ink-faint">{{ memberLabel(item) }}</p>
                </div>
                <div class="flex shrink-0 items-center gap-3">
                  <span class="text-sm font-medium tabular-nums text-ink">¥ {{ amountText(item.amount_cents) }}</span>
                  <button
                    type="button"
                    class="rounded-full px-3 py-1.5 text-xs transition-colors cursor-pointer"
                    :class="
                      item.risk_type && item.risk_type !== 'none'
                        ? 'bg-ledger-ink/10 text-ledger-ink hover:bg-ledger-ink/15'
                        : 'bg-[#F5F6F8] text-ink-soft hover:bg-slate-200'
                    "
                    :data-test="`mark-item-risk-${item.id}`"
                    @click="openRiskSheet(item)"
                  >
                    {{ riskButtonText(item) }}
                  </button>
                </div>
              </li>
            </ul>
          </section>

          <button
            type="button"
            class="mt-8 w-full rounded-full bg-primary py-4 text-base font-medium text-white transition-colors hover:bg-primary-light cursor-pointer"
            data-test="mark-next"
            @click="step = 'insurance'"
          >
            下一步
          </button>
        </template>

        <!-- Step 3：保险配置 / 保单列表 -->
        <template v-else>
          <h1 class="mt-4 text-2xl font-semibold tracking-tight text-ink" data-test="insurance-title">四笔钱配置</h1>

          <button
            type="button"
            class="mt-4 flex w-full items-center justify-between gap-2 rounded-2xl bg-[#DFF3E5] px-4 py-3.5 text-left text-sm font-medium text-[#2E7D4F] transition-colors hover:bg-[#D3EDDB] cursor-pointer"
            data-test="insurance-service-banner"
          >
            <span>了解「家庭保险服务」，给家人更好的保障</span>
            <ChevronRight class="h-4 w-4 shrink-0" />
          </button>

          <div v-if="!policies.length" class="mt-8 flex flex-col items-center text-center" data-test="insurance-empty">
            <span class="flex h-24 w-24 items-center justify-center rounded-full bg-[#EAF2EE] text-[#4E9B73]">
              <Shield class="h-10 w-10" />
            </span>
            <p class="mt-4 text-sm text-ink-soft">现在录入，统一管理家庭成员保单</p>
          </div>

          <ul v-else class="mt-4 space-y-3">
            <li
              v-for="policy in policies"
              :key="policy.id"
              class="rounded-2xl bg-white px-4 py-4"
              :data-test="`policy-card-${policy.id}`"
            >
              <div class="flex items-start justify-between gap-3">
                <div class="min-w-0">
                  <p class="truncate text-sm font-semibold text-ink">{{ policy.name }}</p>
                  <p class="mt-0.5 text-xs text-ink-faint">{{ policy.company }}</p>
                </div>
                <button
                  type="button"
                  class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-ink-faint transition-colors hover:bg-red-50 hover:text-ledger-up cursor-pointer"
                  aria-label="删除保单"
                  :data-test="`policy-delete-${policy.id}`"
                  @click="removePolicy(policy)"
                >
                  <Trash2 class="h-4 w-4" />
                </button>
              </div>
              <div class="mt-2 flex flex-wrap items-center gap-1.5 text-[11px]">
                <span class="rounded-full bg-ledger-mist px-2.5 py-1 text-ledger-ink">{{ policy.category_label }}</span>
                <span class="rounded-full bg-slate-100 px-2.5 py-1 text-ink-soft">
                  被保险人：{{ policy.insured_name || (policy.member_id === null ? '我' : '成员') }}
                </span>
              </div>
              <div class="mt-3 flex items-baseline justify-between gap-3 text-xs text-ink-faint">
                <span>{{ policy.frequency_label }} ¥ {{ amountText(policy.amount_cents) }}</span>
                <span>
                  每年保费
                  <span class="text-sm font-semibold tabular-nums text-ink">
                    {{ amountText(policy.annual_premium_cents) }}
                  </span>
                  元
                </span>
              </div>
            </li>
          </ul>

          <button
            type="button"
            class="mt-6 flex w-full items-center justify-center gap-1.5 rounded-2xl bg-[#32B36B] py-4 text-base font-medium text-white transition-colors hover:bg-[#2AA15F] cursor-pointer"
            data-test="insurance-add-policy"
            @click="openPolicyForm"
          >
            <Plus class="h-4 w-4" />
            录入保单
          </button>

          <button
            type="button"
            class="mt-4 flex w-full items-center justify-between rounded-2xl bg-white px-4 py-3.5 text-sm text-ink-soft transition-colors hover:text-ledger-ink cursor-pointer"
            data-test="insurance-import"
          >
            <span>导入家庭保险服务的保单</span>
            <ChevronRight class="h-4 w-4 text-ink-faint" />
          </button>

          <button
            type="button"
            class="mt-8 w-full rounded-full bg-ledger-ink py-4 text-base font-medium text-white transition-colors hover:bg-[#2B3A5C] cursor-pointer"
            data-test="insurance-done"
            @click="router.push('/ledger')"
          >
            完成
          </button>
        </template>
      </template>
    </div>

    <RiskTypeSheet
      :open="sheetOpen"
      :title="selectedItem?.name ?? ''"
      :options="riskOptions"
      :active="(selectedItem?.risk_type as RiskType) ?? 'none'"
      :saving="riskSaving"
      :error="riskError"
      @close="sheetOpen = false"
      @pick="applyRisk"
    />

    <InsurancePolicyForm
      :open="policyFormOpen"
      :policies="policies"
      :members="visibleMembers"
      :categories="insuranceCategories"
      :frequencies="insuranceFrequencies"
      :saving="policySaving"
      :error="policyError"
      @close="policyFormOpen = false"
      @submit="submitPolicy"
      @create-member="handleCreateMember"
    />

    <PrivacyConsentDialog
      :open="consentGate"
      :version="meta?.consent_policy_version ?? ''"
      :saving="accepting"
      :error="metaError"
      @accept="handleAccept"
    />
  </div>
</template>
