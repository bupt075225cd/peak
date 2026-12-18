<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, Plus, Shield, Trash2 } from 'lucide-vue-next'
import InsurancePolicyForm from '../components/ledger/InsurancePolicyForm.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import {
  createInsurancePolicy,
  createMember,
  deleteInsurancePolicy,
  errorMessage,
  listInsurancePolicies,
  type InsurancePolicy,
  type InsurancePolicyInput,
  type LedgerInsuranceCategoryMeta,
  type LedgerInsuranceFrequencyMeta,
} from '../api/ledger'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { formatCents, MONEY_MASK } from '../utils/money'

// 保险保单配置：从总览保险条点击进入，仅管理家庭成员保单。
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

const router = useRouter()
const { meta, visibleMembers, accepting, error: metaError, consentRequired, load, loadMembers, accept } =
  useLedgerMeta()
const { hidden } = useLedgerPrivacy()

const policies = ref<InsurancePolicy[]>([])
const loading = ref(true)
const error = ref('')

const policyFormOpen = ref(false)
const policySaving = ref(false)
const policyError = ref('')

const consentGate = computed(() => !!meta.value && consentRequired.value)
const insuranceCategories = computed(() => meta.value?.insurance?.categories ?? FALLBACK_CATEGORIES)
const insuranceFrequencies = computed(() => meta.value?.insurance?.frequencies ?? FALLBACK_FREQUENCIES)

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

async function loadData() {
  loading.value = true
  error.value = ''
  try {
    policies.value = await listInsurancePolicies()
  } catch (err) {
    error.value = errorMessage(err, '加载保单失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

function amountText(cents: number): string {
  return hidden.value ? MONEY_MASK : formatCents(cents)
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
    policies.value = await listInsurancePolicies()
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
    policies.value = await listInsurancePolicies()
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
          @click="router.push('/ledger')"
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
        <div class="h-24 animate-pulse rounded-2xl bg-white" />
      </div>

      <template v-else>
        <h1 class="mt-4 text-2xl font-semibold tracking-tight text-ink" data-test="insurance-title">保单配置</h1>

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
              <span>
                保额
                <span class="font-semibold tabular-nums text-ink" data-test="policy-card-coverage">
                  {{ amountText(policy.coverage_cents) }}
                </span>
                元
              </span>
              <span>
                每年保费
                <span class="text-sm font-semibold tabular-nums text-ink">
                  {{ amountText(policy.annual_premium_cents) }}
                </span>
                元
              </span>
            </div>
            <p class="mt-1 text-right text-[11px] text-ink-faint">
              {{ policy.frequency_label }} ¥ {{ amountText(policy.amount_cents) }}
            </p>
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
          class="mt-8 w-full rounded-full bg-ledger-ink py-4 text-base font-medium text-white transition-colors hover:bg-[#2B3A5C] cursor-pointer"
          data-test="insurance-done"
          @click="router.push('/ledger')"
        >
          完成
        </button>
      </template>
    </div>

    <InsurancePolicyForm
      :open="policyFormOpen"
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
