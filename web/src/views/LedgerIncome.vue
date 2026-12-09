<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Eye, EyeOff, Plus, Trash2 } from 'lucide-vue-next'
import IncomeEntryDialog from '../components/ledger/IncomeEntryDialog.vue'
import LedgerConfirmDialog from '../components/ledger/LedgerConfirmDialog.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import {
  createIncomeEntry,
  deleteIncomeEntry,
  errorMessage,
  getIncome,
  updateIncomeEntry,
  type LedgerIncomeEntry,
  type LedgerIncomeInput,
  type LedgerIncomeSummary,
} from '../api/ledger'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { formatPercent } from '../utils/money'

const { meta, accepting, error: metaError, consentRequired, load, accept } = useLedgerMeta()
const { hidden, toggle: toggleHidden, money } = useLedgerPrivacy()

const currentYear = String(new Date().getFullYear())
const year = ref(currentYear)
const years = computed(() => {
  const base = Number(currentYear)
  const list = Array.from({ length: 6 }, (_, i) => String(base - i))
  return list.includes(year.value) ? list : [year.value, ...list]
})

const summary = ref<LedgerIncomeSummary | null>(null)
const loading = ref(false)
const error = ref('')

const dialogOpen = ref(false)
const editing = ref<LedgerIncomeEntry | null>(null)
const saving = ref(false)
const formError = ref('')

const removeTarget = ref<LedgerIncomeEntry | null>(null)
const removing = ref(false)
const removeError = ref('')

const consentGate = computed(() => !!meta.value && consentRequired.value)
const entries = computed(() => summary.value?.entries ?? [])
const expenseBreakdown = computed(() =>
  (summary.value?.breakdown ?? [])
    .filter((item) => item.direction === 'expense')
    .sort((a, b) => b.amount_cents - a.amount_cents),
)
const incomeBreakdown = computed(() =>
  (summary.value?.breakdown ?? [])
    .filter((item) => item.direction === 'income')
    .sort((a, b) => b.amount_cents - a.amount_cents),
)

const fixedExpenseRatio = computed(() => ratioText(summary.value?.fixed_expense_ratio ?? null))
const surplusRatio = computed(() => ratioText(summary.value?.surplus_ratio ?? null))
const financialFreedom = computed(() => ratioText(summary.value?.financial_freedom ?? null))
const balanceNegative = computed(() => (summary.value?.balance_cents ?? 0) < 0)

onMounted(bootstrap)
watch(year, () => {
  if (!consentGate.value) void loadIncome()
})

async function bootstrap() {
  await load()
  if (consentRequired.value) return
  await loadIncome()
}

async function handleAccept() {
  const ok = await accept()
  if (ok) await loadIncome()
}

async function loadIncome() {
  loading.value = true
  error.value = ''
  try {
    summary.value = await getIncome(year.value)
  } catch (err) {
    error.value = errorMessage(err, '加载年度收支失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

function ratioText(value: number | null): string {
  if (hidden.value) return '••'
  return value === null ? '—' : formatPercent(value)
}

function openCreate() {
  editing.value = null
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(entry: LedgerIncomeEntry) {
  editing.value = entry
  formError.value = ''
  dialogOpen.value = true
}

async function submitEntry(input: LedgerIncomeInput) {
  saving.value = true
  formError.value = ''
  try {
    if (editing.value) await updateIncomeEntry(editing.value.id, input, editing.value.version)
    else await createIncomeEntry(input)
    dialogOpen.value = false
    editing.value = null
    await loadIncome()
  } catch (err) {
    const status = (err as { response?: { status?: number } })?.response?.status
    formError.value =
      status === 409 ? '该记录已在其他窗口被修改，请关闭后重新打开再编辑' : errorMessage(err, '保存失败，请稍后重试')
  } finally {
    saving.value = false
  }
}

async function confirmRemove() {
  if (!removeTarget.value) return
  removing.value = true
  removeError.value = ''
  try {
    await deleteIncomeEntry(removeTarget.value.id)
    removeTarget.value = null
    await loadIncome()
  } catch (err) {
    removeError.value = errorMessage(err, '删除失败，请稍后重试')
  } finally {
    removing.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-[#F7F8FA]">
    <div class="mx-auto max-w-6xl px-6 py-8">
      <header class="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold tracking-tight text-ink">年度收支</h1>
          <p class="mt-1.5 text-sm text-ink-soft">按利润表口径，追踪家庭固定收入与固定支出。</p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <select
            v-model="year"
            class="rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm text-ink outline-none focus:border-ledger-ink cursor-pointer"
            aria-label="选择年度"
            data-test="income-year"
          >
            <option v-for="item in years" :key="item" :value="item">{{ item }} 年</option>
          </select>
          <button
            type="button"
            class="rounded-xl p-2.5 text-ink-soft transition-colors hover:bg-white hover:text-ledger-ink cursor-pointer"
            :aria-label="hidden ? '显示金额' : '隐藏金额'"
            data-test="income-eye"
            @click="toggleHidden"
          >
            <EyeOff v-if="hidden" class="h-4 w-4" />
            <Eye v-else class="h-4 w-4" />
          </button>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2.5 text-sm font-semibold text-white shadow-md shadow-slate-500/20 transition-colors hover:bg-[#2B3A5C] cursor-pointer disabled:cursor-not-allowed disabled:bg-slate-300"
            :disabled="consentGate"
            data-test="income-add"
            @click="openCreate"
          >
            <Plus class="h-4 w-4" />
            记一笔
          </button>
        </div>
      </header>

      <div
        v-if="consentGate"
        class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-ledger-ink/15 bg-white px-5 py-4"
        data-test="income-consent-banner"
      >
        <div>
          <p class="text-sm font-medium text-ink">记账前需要你单独同意敏感个人信息处理告知</p>
          <p class="mt-0.5 text-xs text-ink-faint">收支金额与备注同样加密存储，仅你本人可见。</p>
        </div>
        <button
          type="button"
          class="rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[#2B3A5C] cursor-pointer"
          @click="handleAccept"
        >
          阅读并同意
        </button>
      </div>

      <p v-if="error || metaError" class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up" data-test="income-error">
        {{ error || metaError }}
      </p>

      <div v-if="loading" class="mt-6 space-y-4" data-test="income-skeleton">
        <div class="h-28 animate-pulse rounded-2xl bg-white" />
        <div class="h-64 animate-pulse rounded-2xl bg-white" />
      </div>

      <template v-else>
        <section class="mt-6 grid gap-3 sm:grid-cols-3" data-test="income-metrics">
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <p class="text-xs text-ink-soft">总收入</p>
            <p class="mt-2 text-2xl font-semibold tracking-tight text-ledger-down" data-test="income-metric-income">
              {{ money(summary?.total_income_cents ?? 0) }}
            </p>
            <p class="mt-1 text-[11px] text-ink-faint">固定收入合计</p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <p class="text-xs text-ink-soft">固定支出</p>
            <p class="mt-2 text-2xl font-semibold tracking-tight text-ledger-up" data-test="income-metric-expense">
              {{ money(summary?.fixed_expense_cents ?? 0) }}
            </p>
            <p class="mt-1 text-[11px] text-ink-faint">房贷、物业、水电燃气等刚性支出</p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <p class="text-xs text-ink-soft">年度结余</p>
            <p
              class="mt-2 text-2xl font-semibold tracking-tight"
              :class="balanceNegative ? 'text-ledger-up' : 'text-ledger-ink'"
              data-test="income-metric-balance"
            >
              {{ money(summary?.balance_cents ?? 0) }}
            </p>
            <p class="mt-1 text-[11px] text-ink-faint">总收入 − 总支出</p>
          </div>
        </section>

        <section class="mt-3 grid gap-3 sm:grid-cols-3" data-test="income-ratios">
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5">
            <p class="text-xs text-ink-soft">固定支出比率</p>
            <p class="mt-2 text-xl font-semibold text-ink" data-test="income-ratio-fixed-expense">{{ fixedExpenseRatio }}</p>
            <p class="mt-1 text-[11px] text-ink-faint">固定支出 ÷ 总收入</p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5">
            <p class="text-xs text-ink-soft">结余率</p>
            <p class="mt-2 text-xl font-semibold text-ink" data-test="income-ratio-surplus">{{ surplusRatio }}</p>
            <p class="mt-1 text-[11px] text-ink-faint">（总收入 − 总支出）÷ 总收入</p>
          </div>
          <div class="rounded-2xl border border-slate-200/70 bg-white p-5">
            <p class="text-xs text-ink-soft">财务自由度</p>
            <p class="mt-2 text-xl font-semibold text-ink" data-test="income-ratio-freedom">{{ financialFreedom }}</p>
            <p class="mt-1 text-[11px] text-ink-faint">
              被动收入 {{ money(summary?.passive_income_cents ?? 0) }} ÷ 固定支出
            </p>
          </div>
        </section>

        <div class="mt-6 grid gap-4 lg:grid-cols-2">
          <section class="rounded-2xl border border-slate-200/70 bg-white p-5" data-test="income-breakdown-expense">
            <h2 class="text-sm font-semibold text-ink">固定支出构成</h2>
            <p v-if="!expenseBreakdown.length" class="mt-4 text-sm text-ink-faint">还没有支出记录。</p>
            <ul v-else class="mt-3 space-y-2.5">
              <li v-for="item in expenseBreakdown" :key="item.sub_type" class="flex items-center justify-between gap-3">
                <span class="text-sm text-ink-soft">{{ item.label }}</span>
                <span class="text-sm font-medium text-ink">{{ money(item.amount_cents) }}</span>
              </li>
            </ul>
          </section>
          <section class="rounded-2xl border border-slate-200/70 bg-white p-5" data-test="income-breakdown-income">
            <h2 class="text-sm font-semibold text-ink">固定收入构成</h2>
            <p v-if="!incomeBreakdown.length" class="mt-4 text-sm text-ink-faint">还没有收入记录。</p>
            <ul v-else class="mt-3 space-y-2.5">
              <li v-for="item in incomeBreakdown" :key="item.sub_type" class="flex items-center justify-between gap-3">
                <span class="text-sm text-ink-soft">
                  {{ item.label }}
                  <span v-if="item.is_passive" class="ml-1 rounded bg-ledger-down/10 px-1.5 py-0.5 text-[10px] text-ledger-down">被动</span>
                </span>
                <span class="text-sm font-medium text-ink">{{ money(item.amount_cents) }}</span>
              </li>
            </ul>
          </section>
        </div>

        <section class="mt-6">
          <div class="flex items-center justify-between gap-3">
            <h2 class="text-sm font-semibold text-ink">流水明细</h2>
            <span class="text-xs text-ink-faint">{{ summary?.entry_count ?? 0 }} 笔 · {{ year }} 年</span>
          </div>

          <div v-if="!entries.length" class="mt-3 rounded-2xl border border-dashed border-slate-200 bg-white px-6 py-12 text-center" data-test="income-empty">
            <p class="text-sm text-ink-soft">还没有收支记录，先记下第一笔固定收支</p>
            <button
              type="button"
              class="mt-3 inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[#2B3A5C] cursor-pointer disabled:cursor-not-allowed disabled:bg-slate-300"
              :disabled="consentGate"
              data-test="income-empty-add"
              @click="openCreate"
            >
              <Plus class="h-4 w-4" />
              记一笔
            </button>
          </div>

          <div v-else class="mt-3 overflow-hidden rounded-2xl border border-slate-200/70 bg-white">
            <table class="w-full text-left text-sm">
              <thead class="bg-slate-50 text-xs text-ink-soft">
                <tr>
                  <th class="px-4 py-3 font-medium">日期</th>
                  <th class="px-4 py-3 font-medium">类型</th>
                  <th class="px-4 py-3 font-medium">子类</th>
                  <th class="px-4 py-3 text-right font-medium">金额</th>
                  <th class="px-4 py-3 font-medium">备注</th>
                  <th class="px-4 py-3 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="entry in entries"
                  :key="entry.id"
                  class="border-t border-slate-100"
                  :data-test="`income-row-${entry.id}`"
                >
                  <td class="px-4 py-3 text-ink-soft">{{ entry.occur_date }}</td>
                  <td class="px-4 py-3">
                    <span
                      class="rounded-full px-2 py-0.5 text-[11px]"
                      :class="entry.direction === 'income' ? 'bg-ledger-down/10 text-ledger-down' : 'bg-ledger-up/10 text-ledger-up'"
                    >
                      {{ entry.direction === 'income' ? '收入' : '支出' }}
                    </span>
                  </td>
                  <td class="px-4 py-3 text-ink">{{ entry.sub_type_label }}</td>
                  <td class="px-4 py-3 text-right font-medium" :class="entry.direction === 'income' ? 'text-ledger-down' : 'text-ink'">
                    {{ money(entry.amount_cents) }}
                  </td>
                  <td class="max-w-48 truncate px-4 py-3 text-ink-soft">{{ entry.note || '—' }}</td>
                  <td class="px-4 py-3 text-right">
                    <button
                      type="button"
                      class="rounded-lg px-2 py-1 text-xs text-ink-soft transition-colors hover:bg-slate-100 hover:text-ink cursor-pointer"
                      :data-test="`income-edit-${entry.id}`"
                      @click="openEdit(entry)"
                    >
                      编辑
                    </button>
                    <button
                      type="button"
                      class="ml-1 inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs text-ink-soft transition-colors hover:bg-red-50 hover:text-ledger-up cursor-pointer"
                      :data-test="`income-remove-${entry.id}`"
                      @click="removeTarget = entry"
                    >
                      <Trash2 class="h-3.5 w-3.5" />
                      删除
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <p class="mt-6 text-center text-[11px] text-ink-faint">
          固定支出比率 = 固定支出 ÷ 总收入；结余率 =（总收入 − 总支出）÷ 总收入；财务自由度 = 被动收入 ÷ 固定支出。
          分母为 0 时显示「—」。金额仅以密文形式落库。
        </p>
      </template>
    </div>

    <LedgerConfirmDialog
      v-if="removeTarget"
      title="删除这条收支？"
      :message="`「${removeTarget.sub_type_label} · ${removeTarget.occur_date}」将被删除，年度指标会同步重算。该操作不可撤销。`"
      confirm-text="确认删除"
      danger
      :busy="removing"
      :error="removeError"
      @close="removeTarget = null"
      @confirm="confirmRemove"
    />

    <PrivacyConsentDialog
      :open="consentGate"
      :version="meta?.consent_policy_version ?? ''"
      :saving="accepting"
      :error="metaError"
      @accept="handleAccept"
    />

    <IncomeEntryDialog
      :open="dialogOpen"
      :mode="editing ? 'edit' : 'create'"
      :meta="meta"
      :initial="editing"
      :saving="saving"
      :error="formError"
      @close="dialogOpen = false"
      @submit="submitEntry"
    />
  </div>
</template>
