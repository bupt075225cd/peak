<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowLeft, ChevronDown, ChevronUp, Eye, EyeOff, Plus, Trash2 } from 'lucide-vue-next'
import CashflowItemDialog from '../components/ledger/CashflowItemDialog.vue'
import LedgerConfirmDialog from '../components/ledger/LedgerConfirmDialog.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import {
  createCashflowItem,
  deleteCashflowItem,
  errorMessage,
  getCashflow,
  reorderCashflowItems,
  updateCashflowItem,
  type CashflowDirection,
  type CashflowItem,
  type CashflowItemInput,
  type CashflowKindMeta,
  type CashflowSummary,
} from '../api/ledger'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { useLedgerPrivacy } from '../composables/useLedgerPrivacy'

const { meta, accepting, error: metaError, consentRequired, load, accept } = useLedgerMeta()
const { hidden, toggle: toggleHidden, flowMoney } = useLedgerPrivacy()

const route = useRoute()
const router = useRouter()
const currentYear = String(new Date().getFullYear())
const year = ref(resolveYear(route.query.year))
const years = computed(() => {
  const base = Number(currentYear)
  const list = Array.from({ length: 7 }, (_, i) => String(base + 1 - i))
  return list.includes(year.value) ? list : [year.value, ...list]
})

/** 从路由参数取年度；非法或缺省回退当前年度。 */
function resolveYear(raw: unknown): string {
  const value = typeof raw === 'string' ? raw.trim() : ''
  if (!/^\d{4}$/.test(value)) return currentYear
  const n = Number(value)
  return n >= 2000 && n <= 2100 ? value : currentYear
}

const summary = ref<CashflowSummary | null>(null)
const loading = ref(false)
const error = ref('')
const tab = ref<CashflowDirection>('income')

const dialogOpen = ref(false)
const editing = ref<CashflowItem | null>(null)
const formKind = ref<CashflowKindMeta | null>(null)
const saving = ref(false)
const formError = ref('')
const reordering = ref(false)

const removeTarget = ref<CashflowItem | null>(null)
const removing = ref(false)
const removeError = ref('')

const cashflowMeta = computed(() => meta.value?.cashflow ?? null)
const consentGate = computed(() => !!meta.value && consentRequired.value)

watch(year, (next) => {
  void router.replace({ query: { ...route.query, year: next } })
  if (!consentGate.value) void loadSummary()
})
const items = computed(() => summary.value?.items ?? [])
const directionItems = computed(() => items.value.filter((item) => item.direction === tab.value))
const addKinds = computed(() =>
  tab.value === 'income' ? (cashflowMeta.value?.income_kinds ?? []) : (cashflowMeta.value?.expense_kinds ?? []),
)
const totalCents = computed(() =>
  tab.value === 'income' ? (summary.value?.planned.income_cents ?? 0) : (summary.value?.planned.expense_cents ?? 0),
)
const tabLabel = computed(() => (tab.value === 'income' ? '收入预估' : '支出预估'))

onMounted(bootstrap)

async function bootstrap() {
  await load()
  if (consentRequired.value) return
  await loadSummary()
}

async function handleAccept() {
  const ok = await accept()
  if (ok) await loadSummary()
}

async function loadSummary() {
  loading.value = true
  error.value = ''
  try {
    summary.value = await getCashflow(year.value)
  } catch (err) {
    error.value = errorMessage(err, '加载现金流设置失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

function openCreate(kind: CashflowKindMeta) {
  editing.value = null
  formKind.value = kind
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(item: CashflowItem) {
  editing.value = item
  formKind.value = findKind(item.direction, item.kind)
  formError.value = ''
  dialogOpen.value = true
}

function findKind(direction: CashflowDirection, key: string): CashflowKindMeta | null {
  const list = direction === 'income' ? cashflowMeta.value?.income_kinds : cashflowMeta.value?.expense_kinds
  return list?.find((item) => item.key === key) ?? null
}

async function submit(input: CashflowItemInput) {
  saving.value = true
  formError.value = ''
  try {
    const payload = { ...input, year: year.value }
    if (editing.value) await updateCashflowItem(editing.value.id, payload, editing.value.version)
    else await createCashflowItem(payload)
    dialogOpen.value = false
    editing.value = null
    await loadSummary()
  } catch (err) {
    const status = (err as { response?: { status?: number } })?.response?.status
    formError.value =
      status === 409 ? '该项目已在其他窗口被修改，请关闭后重新打开再编辑' : errorMessage(err, '保存失败，请稍后重试')
  } finally {
    saving.value = false
  }
}

// 上移 / 下移只在同方向内换位，排序接口仍按全局顺序提交，避免两个方向互相覆盖。
function canMove(item: CashflowItem, delta: number): boolean {
  const list = directionItems.value
  const index = list.findIndex((row) => row.id === item.id)
  return index >= 0 && index + delta >= 0 && index + delta < list.length && !reordering.value
}

async function move(item: CashflowItem, delta: number) {
  if (!canMove(item, delta)) return
  const list = directionItems.value
  const index = list.findIndex((row) => row.id === item.id)
  const neighbor = list[index + delta]
  const ids = items.value.map((row) => row.id)
  const a = ids.indexOf(item.id)
  const b = ids.indexOf(neighbor.id)
  if (a < 0 || b < 0) return
  ;[ids[a], ids[b]] = [ids[b], ids[a]]
  reordering.value = true
  error.value = ''
  try {
    await reorderCashflowItems(ids)
    await loadSummary()
  } catch (err) {
    error.value = errorMessage(err, '调整顺序失败，请稍后重试')
  } finally {
    reordering.value = false
  }
}

async function confirmRemove() {
  if (!removeTarget.value) return
  removing.value = true
  removeError.value = ''
  try {
    await deleteCashflowItem(removeTarget.value.id)
    removeTarget.value = null
    await loadSummary()
  } catch (err) {
    removeError.value = errorMessage(err, '删除失败，请稍后重试')
  } finally {
    removing.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-[#F7F8FA]">
    <div class="mx-auto max-w-3xl px-6 py-8">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <RouterLink
          :to="{ path: '/ledger/cashflow', query: { year } }"
          class="inline-flex items-center gap-1.5 rounded-xl px-2 py-2 text-sm text-ink-soft transition-colors hover:bg-white hover:text-ledger-ink"
          data-test="cashflow-setup-back"
        >
          <ArrowLeft class="h-4 w-4" />
          现金流
        </RouterLink>
        <div class="flex items-center gap-2">
          <select
            v-model="year"
            class="cursor-pointer rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-ink outline-none focus:border-ledger-ink"
            aria-label="选择年度"
            data-test="cashflow-setup-year"
          >
            <option v-for="item in years" :key="item" :value="item">{{ item }} 年</option>
          </select>
          <button
            type="button"
            class="rounded-xl p-2.5 text-ink-soft transition-colors hover:bg-white hover:text-ledger-ink cursor-pointer"
            :aria-label="hidden ? '显示金额' : '隐藏金额'"
            data-test="cashflow-setup-eye"
            @click="toggleHidden"
          >
            <EyeOff v-if="hidden" class="h-4 w-4" />
            <Eye v-else class="h-4 w-4" />
          </button>
        </div>
      </header>

      <div class="mt-2">
        <h1 class="text-2xl font-semibold tracking-tight text-ink">现金流设置</h1>
        <p class="mt-1.5 text-sm text-ink-soft">{{ year }} 年度：按子类添加项目，填写每期金额；年度金额按频率自动折算。</p>
      </div>

      <div
        v-if="consentGate"
        class="mt-6 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-ledger-ink/15 bg-white px-5 py-4"
        data-test="cashflow-setup-consent-banner"
      >
        <div>
          <p class="text-sm font-medium text-ink">记账前需要你单独同意敏感个人信息处理告知</p>
          <p class="mt-0.5 text-xs text-ink-faint">收支金额同样加密存储，仅你本人可见。</p>
        </div>
        <button
          type="button"
          class="rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[#2B3A5C] cursor-pointer"
          @click="handleAccept"
        >
          阅读并同意
        </button>
      </div>

      <p v-if="error || metaError" class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up" data-test="cashflow-setup-error">
        {{ error || metaError }}
      </p>

      <div v-if="loading" class="mt-6 space-y-4" data-test="cashflow-setup-skeleton">
        <div class="h-28 animate-pulse rounded-2xl bg-white" />
        <div class="h-64 animate-pulse rounded-2xl bg-white" />
      </div>

      <template v-else>
        <div class="mt-6 grid grid-cols-2 gap-2 rounded-2xl bg-white p-1 shadow-[0_1px_2px_rgba(15,23,42,0.04)]" data-test="cashflow-setup-tabs">
          <button
            v-for="key in (['income', 'expense'] as const)"
            :key="key"
            type="button"
            class="rounded-xl py-2.5 text-sm transition-colors cursor-pointer"
            :class="tab === key ? 'bg-[#F2F4F8] font-semibold text-ink' : 'text-ink-soft'"
            :data-test="`cashflow-setup-tab-${key}`"
            @click="tab = key"
          >
            {{ key === 'income' ? '收入预估' : '支出预估' }}
          </button>
        </div>

        <section class="mt-4 rounded-2xl border border-slate-200/70 bg-white p-5" data-test="cashflow-setup-total">
          <p class="text-xs text-ink-soft">{{ tabLabel }}合计</p>
          <p class="mt-2 text-2xl font-semibold tracking-tight" :class="tab === 'income' ? 'text-ledger-down' : 'text-ledger-up'">
            {{ flowMoney(totalCents) }}
          </p>
          <p class="mt-1 text-[11px] text-ink-faint">按每期金额 × 频率折算的年度金额</p>
        </section>

        <section class="mt-4" data-test="cashflow-setup-items">
          <p
            v-if="!directionItems.length"
            class="rounded-2xl border border-dashed border-slate-200 bg-white px-4 py-6 text-center text-xs text-ink-faint"
            data-test="cashflow-setup-empty"
          >
            还没有{{ tab === 'income' ? '收入' : '支出' }}项目，从下面选择子类添加。
          </p>
          <ul v-else class="space-y-2">
            <li
              v-for="item in directionItems"
              :key="item.id"
              class="flex items-center justify-between gap-3 rounded-2xl border border-slate-200/70 bg-white px-4 py-3"
              :data-test="`cashflow-item-${item.id}`"
            >
              <button type="button" class="min-w-0 flex-1 text-left cursor-pointer" @click="openEdit(item)">
                <p class="truncate text-sm text-ink">
                  <span class="mr-1">{{ item.icon }}</span>
                  <span class="font-medium">{{ item.name }}</span>
                  <span v-if="item.is_passive" class="ml-1 rounded bg-ledger-down/10 px-1.5 py-0.5 text-[10px] text-ledger-down">被动</span>
                </p>
                <p class="mt-1 text-xs text-ink-faint">
                  {{ flowMoney(item.amount_cents) }} · {{ item.frequency_label }}
                  <span v-if="item.expense_type_label" class="ml-1 text-ink-faint">· {{ item.expense_type_label }}</span>
                </p>
              </button>
              <div class="flex shrink-0 items-center gap-2">
                <span class="text-sm font-medium text-ink">{{ flowMoney(item.annual_cents) }}</span>
                <button
                  type="button"
                  class="rounded-lg p-1 text-ink-soft transition-colors hover:bg-slate-100 hover:text-ink disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed"
                  :disabled="!canMove(item, -1)"
                  :aria-label="`上移 ${item.name}`"
                  :data-test="`cashflow-item-up-${item.id}`"
                  @click="move(item, -1)"
                >
                  <ChevronUp class="h-4 w-4" />
                </button>
                <button
                  type="button"
                  class="rounded-lg p-1 text-ink-soft transition-colors hover:bg-slate-100 hover:text-ink disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed"
                  :disabled="!canMove(item, 1)"
                  :aria-label="`下移 ${item.name}`"
                  :data-test="`cashflow-item-down-${item.id}`"
                  @click="move(item, 1)"
                >
                  <ChevronDown class="h-4 w-4" />
                </button>
                <button
                  type="button"
                  class="rounded-lg p-1 text-ink-soft transition-colors hover:bg-red-50 hover:text-ledger-up cursor-pointer"
                  :aria-label="`删除 ${item.name}`"
                  :data-test="`cashflow-item-remove-${item.id}`"
                  @click="removeTarget = item"
                >
                  <Trash2 class="h-4 w-4" />
                </button>
              </div>
            </li>
          </ul>
        </section>

        <section class="mt-5" data-test="cashflow-setup-add">
          <p class="text-sm font-semibold text-ink">添加{{ tab === 'income' ? '收入' : '支出' }}项</p>
          <div class="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-3">
            <button
              v-for="kind in addKinds"
              :key="kind.key"
              type="button"
              class="flex items-center gap-2 rounded-2xl border border-dashed border-slate-300 bg-white px-3 py-3 text-left text-sm text-ink-soft transition-colors hover:border-ledger-ink hover:text-ledger-ink cursor-pointer disabled:cursor-not-allowed disabled:opacity-50"
              :disabled="consentGate"
              :data-test="`cashflow-add-${kind.key}`"
              @click="openCreate(kind)"
            >
              <span class="text-base">{{ kind.icon }}</span>
              <span class="truncate">{{ kind.label }}</span>
              <Plus class="ml-auto h-3.5 w-3.5 shrink-0" />
            </button>
          </div>
        </section>

        <div class="mt-8 flex justify-center">
          <RouterLink
            :to="{ path: '/ledger/cashflow', query: { year } }"
            class="rounded-full bg-ledger-ink px-8 py-3 text-sm font-semibold text-white shadow-md shadow-slate-500/20 transition-colors hover:bg-[#2B3A5C]"
            data-test="cashflow-setup-next"
          >
            下一步：查看年度现金流
          </RouterLink>
        </div>

        <p class="mt-6 text-center text-[11px] text-ink-faint">
          年度金额 = 每期金额 × 每年次数（每年 1 次、每季 4 次、每月 12 次）。名称与金额仅以密文形式落库。
        </p>
      </template>
    </div>

    <LedgerConfirmDialog
      v-if="removeTarget"
      title="删除这个项目？"
      :message="`「${removeTarget.name}」将从年度现金流中移除，已记录的月度实际金额会保留。该操作不可撤销。`"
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

    <CashflowItemDialog
      :open="dialogOpen"
      :mode="editing ? 'edit' : 'create'"
      :meta="cashflowMeta"
      :direction="editing?.direction ?? tab"
      :kind="formKind"
      :initial="editing"
      :saving="saving"
      :error="formError"
      @close="dialogOpen = false"
      @submit="submit"
    />
  </div>
</template>
