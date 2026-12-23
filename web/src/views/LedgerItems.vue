<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Download, Eye, EyeOff, Plus } from 'lucide-vue-next'
import AssetFlowDialog from '../components/ledger/AssetFlowDialog.vue'
import ChartFullscreenButton from '../components/ledger/ChartFullscreenButton.vue'
import CompositionChart from '../components/ledger/CompositionChart.vue'
import LedgerConfirmDialog from '../components/ledger/LedgerConfirmDialog.vue'
import LedgerFilterBar from '../components/ledger/LedgerFilterBar.vue'
import LedgerItemTable from '../components/ledger/LedgerItemTable.vue'
import LedgerPager from '../components/ledger/LedgerPager.vue'
import MemberScopePills from '../components/ledger/MemberScopePills.vue'
import PrivacyConsentDialog from '../components/ledger/PrivacyConsentDialog.vue'
import type { CompositionMode } from '../components/ledger/ledgerChartOptions'
import {
  buildSummaryView,
  createItem,
  createMember,
  deleteItem,
  errorMessage,
  getSummary,
  mutationErrorMessage,
  listItems,
  updateItem,
  type LedgerCategory,
  type LedgerItem,
  type LedgerItemInput,
  type LedgerSummary,
  type MemberScope,
} from '../api/ledger'
import { useChartFullscreen } from '../composables/useChartFullscreen'
import { useLedgerItems } from '../composables/useLedgerItems'
import { useLedgerMeta } from '../composables/useLedgerMeta'
import { isLedgerHidden, useLedgerPrivacy } from '../composables/useLedgerPrivacy'
import { saveChartImage } from '../utils/chartDownload'

const route = useRoute()
const router = useRouter()
const { meta, members, visibleMembers, accepting, error: metaError, consentRequired, load, loadMembers, accept } =
  useLedgerMeta()
const { hidden, toggle: toggleHidden, money } = useLedgerPrivacy()
const { category, keyword, memberFilter, sort, page, items, total, sumCents, counts, loading, error, pageCount, start, reload, reloadAfterRemove } =
  useLedgerItems((route.query.category as string) ?? '')

const consentGate = computed(() => !!meta.value && consentRequired.value)

// 归属成员：页头的单一筛选源，同时驱动资产组成图与下方明细列表。
const itemMemberOptions = computed(() => [
  { key: '', label: '全部', testId: 'items-member-all' },
  { key: 'self', label: '我', testId: 'items-member-self' },
  ...visibleMembers.value.map((member) => ({
    key: String(member.id),
    label: member.name,
    testId: `items-member-${member.id}`,
  })),
])
const summary = ref<LedgerSummary | null>(null)
const summaryLoading = ref(false)
const summaryError = ref('')
const mode = ref<CompositionMode>(isLedgerHidden() ? 'hidden' : 'ratio')
const compositionExporting = ref(false)
const { fullscreen: compositionFullscreen, toggleFullscreen: toggleCompositionFullscreen } = useChartFullscreen()
const chartRef = ref<InstanceType<typeof CompositionChart> | null>(null)
const compositionView = computed(() => (summary.value ? buildSummaryView(summary.value, false) : null))
// 无任何资产时桑基图为空，改为展示空态与添加入口。
const compositionEmpty = computed(() => !!summary.value && summary.value.item_count === 0)
// 已添加过资产后右上角入口改为「更新资产」，与总览页保持一致。
const hasAssets = computed(() => !!summary.value && summary.value.item_count > 0)
// 弹窗顶部步进条沿用总览汇总的分类合计与条目数。
const categoryTotals = computed(() => {
  const totals: Partial<Record<LedgerCategory, number>> = {}
  for (const group of summary.value?.groups ?? []) totals[group.category] = group.amount_cents
  return totals
})
const categoryCounts = computed(() => {
  const counts: Partial<Record<LedgerCategory, number>> = {}
  for (const group of summary.value?.groups ?? []) counts[group.category] = group.count
  return counts
})

const MODES: { key: CompositionMode; label: string }[] = [
  { key: 'ratio', label: '比例' },
  { key: 'amount', label: '金额' },
  { key: 'hidden', label: '隐藏金额' },
]

const formOpen = ref(false)
const editing = ref<LedgerItem | null>(null)
const formCategory = ref<LedgerCategory>('liquid')
// 弹窗内按成员分组展示用：不受列表分页与成员筛选影响，取全量条目。
const flowItems = ref<LedgerItem[]>([])
const savedSeq = ref(0)

const saving = ref(false)
const formError = ref('')

const removeTarget = ref<LedgerItem | null>(null)
const removing = ref(false)
const removeError = ref('')

onMounted(bootstrap)

async function bootstrap() {
  await load()
  if (consentRequired.value) return
  await Promise.all([start(), loadSummary()])
}

async function handleAccept() {
  const ok = await accept()
  if (ok) await Promise.all([start(), loadSummary()])
}

async function loadSummary() {
  summaryLoading.value = true
  summaryError.value = ''
  try {
    summary.value = await getSummary(memberFilter.value as MemberScope)
  } catch (err) {
    summaryError.value = errorMessage(err, '加载资产组成失败')
  } finally {
    summaryLoading.value = false
  }
}

// 弹窗需要展示各分类下的全部条目，列表接口单页最多 100 条，循环取完。
async function loadFlowItems() {
  try {
    const all: LedgerItem[] = []
    let offset = 0
    const limit = 100
    for (;;) {
      const result = await listItems({ offset, limit })
      all.push(...result.items)
      offset += result.items.length
      if (result.items.length === 0 || offset >= result.total) break
    }
    flowItems.value = all
  } catch (err) {
    console.error('加载资产条目失败', err)
  }
}

watch(memberFilter, () => {
  if (!consentGate.value) void loadSummary()
})

// 隐藏金额与明细、总览共享同一开关；桑基图模式跟随全局隐藏态。
watch(hidden, (value) => {
  if (value) mode.value = 'hidden'
  else if (mode.value === 'hidden') mode.value = 'ratio'
})

function setMode(next: CompositionMode) {
  mode.value = next
  if (next === 'hidden') {
    if (!hidden.value) toggleHidden()
  } else if (hidden.value) {
    toggleHidden()
  }
}

async function handleCompositionDownload() {
  if (!chartRef.value || compositionExporting.value) return
  compositionExporting.value = true
  try {
    const failure = await saveChartImage({
      chart: chartRef.value,
      filename: `资产组成-${new Date().toISOString().slice(0, 7)}.png`,
      logLabel: '导出资产组成图失败',
    })
    if (failure) summaryError.value = failure
  } finally {
    compositionExporting.value = false
  }
}

function openCreate() {
  editing.value = null
  formCategory.value = (category.value || 'liquid') as LedgerCategory
  formError.value = ''
  formOpen.value = true
  void loadFlowItems()
}

function handleHeaderAction() {
  if (hasAssets.value) router.push('/ledger/update')
  else openCreate()
}

function openEdit(item: LedgerItem) {
  editing.value = item
  formCategory.value = item.category
  formError.value = ''
  formOpen.value = true
  void loadFlowItems()
}

async function submitItem(input: LedgerItemInput) {
  saving.value = true
  formError.value = ''
  try {
    if (editing.value) {
      await updateItem(editing.value.id, input, editing.value.version)
      formOpen.value = false
      editing.value = null
    } else {
      // 新增后保持弹窗打开：收起录入层、刷新分组列表，便于继续添加或进入下一分类。
      await createItem(input)
      savedSeq.value += 1
      editing.value = null
    }
    await Promise.all([reload(), loadSummary(), loadFlowItems()])
  } catch (err) {
    formError.value = mutationErrorMessage(err, '保存失败，请稍后重试', '该条目已在其他窗口被修改，请关闭后重新打开再编辑')
  } finally {
    saving.value = false
  }
}

async function handleCreateMember(name: string) {
  try {
    await createMember(name)
    await loadMembers()
  } catch (err) {
    formError.value = errorMessage(err, '添加成员失败')
  }
}

async function confirmRemove() {
  if (!removeTarget.value) return
  const removedId = removeTarget.value.id
  removing.value = true
  removeError.value = ''
  try {
    await deleteItem(removedId)
    removeTarget.value = null
    await Promise.all([reloadAfterRemove(removedId), loadSummary()])
  } catch (err) {
    removeError.value = errorMessage(err, '删除失败，请稍后重试')
  } finally {
    removing.value = false
  }
}

</script>

<template>
  <div class="min-h-screen bg-ledger-canvas">
    <div class="ledger-page">
      <header class="flex flex-wrap items-end justify-between gap-4">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
          <h1 class="text-2xl font-semibold tracking-tight text-ink">资产组成</h1>
          <MemberScopePills
            :options="itemMemberOptions"
            :active="memberFilter"
            aria-label="按归属成员筛选资产组成与明细"
            test-id="items-member-filter"
            class="flex-wrap"
            @select="memberFilter = $event as MemberScope"
          />
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="rounded-xl p-2.5 text-ink-soft transition-colors hover:bg-white hover:text-ledger-ink cursor-pointer"
            :aria-label="hidden ? '显示金额' : '隐藏金额'"
            data-test="items-eye"
            @click="toggleHidden"
          >
            <EyeOff v-if="hidden" class="h-4 w-4" />
            <Eye v-else class="h-4 w-4" />
          </button>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2.5 text-sm font-semibold text-white shadow-md shadow-slate-500/20 transition-colors hover:bg-ledger-ink-dark cursor-pointer"
            :data-test="hasAssets ? 'open-update-assets' : 'add-item'"
            @click="handleHeaderAction"
          >
            <Plus class="h-4 w-4" />
            {{ hasAssets ? '更新资产' : '添加资产' }}
          </button>
        </div>
      </header>

      <section
        v-if="!consentGate"
        class="bg-white p-4"
        :class="
          compositionFullscreen
            ? 'fixed inset-0 z-[80] flex flex-col overflow-hidden p-4 sm:p-6'
            : 'mt-6 rounded-2xl border border-slate-200/70 shadow-[0_1px_2px_rgba(15,23,42,0.04)]'
        "
        :role="compositionFullscreen ? 'dialog' : undefined"
        :aria-modal="compositionFullscreen ? 'true' : undefined"
        :aria-label="compositionFullscreen ? '资产组成全屏' : undefined"
        :data-fullscreen="compositionFullscreen ? 'true' : 'false'"
        data-test="items-composition"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-sm font-semibold text-ink">资产组成</h2>
          <div class="flex flex-wrap items-center gap-2">
            <div class="flex items-center rounded-xl bg-slate-50 p-1 ring-1 ring-slate-200">
              <button
                v-for="item in MODES"
                :key="item.key"
                type="button"
                class="rounded-lg px-3 py-1.5 text-xs transition-colors cursor-pointer"
                :class="mode === item.key ? 'bg-ledger-ink text-white' : 'text-ink-soft hover:text-ink'"
                :data-test="`mode-${item.key}`"
                @click="setMode(item.key)"
              >
                {{ item.label }}
              </button>
            </div>
            <ChartFullscreenButton
              :active="compositionFullscreen"
              label="资产组成图"
              test-id="composition-fullscreen"
              :disabled="!compositionView || compositionEmpty || summaryLoading"
              @toggle="toggleCompositionFullscreen"
            />
            <button
              type="button"
              class="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-ledger-ink text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-slate-300 cursor-pointer"
              :disabled="compositionExporting || !summary"
              :aria-label="compositionExporting ? '正在生成图片' : '下载资产组成图'"
              :title="compositionExporting ? '正在生成图片' : '下载资产组成图'"
              :aria-busy="compositionExporting"
              data-test="download-composition"
              @click="handleCompositionDownload"
            >
              <Download class="h-4 w-4" />
            </button>
          </div>
        </div>

        <p
          v-if="summaryError"
          class="mt-3 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up"
          data-test="composition-error"
        >
          {{ summaryError }}
        </p>

        <div
          v-if="compositionView"
          class="mt-3"
          :class="compositionFullscreen ? 'flex min-h-0 flex-1 flex-col' : ''"
        >
          <CompositionChart
            ref="chartRef"
            :view="compositionView"
            :mode="mode"
            :loading="summaryLoading"
            :empty="compositionEmpty"
            :fullscreen="compositionFullscreen"
          >
            <template #empty>
              <p class="text-sm font-medium text-ink">还没有资产记录</p>
              <p class="mt-1 text-xs text-ink-faint">添加第一笔资产后，这里会画出资产组成。</p>
              <button
                type="button"
                class="mt-4 inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark cursor-pointer"
                data-test="composition-empty-add"
                @click="openCreate"
              >
                <Plus class="h-4 w-4" />
                添加资产
              </button>
            </template>
          </CompositionChart>
        </div>
        <div v-else class="mt-3 h-[620px] animate-pulse rounded-xl bg-slate-100" />
      </section>

      <div class="mt-6">
        <LedgerFilterBar
          :meta="meta"
          :category="category"
          :keyword="keyword"
          :sort="sort"
          :counts="counts"
          @update:category="category = $event"
          @update:keyword="keyword = $event"
          @update:sort="sort = $event"
        />
      </div>

      <p
        v-if="error"
        class="mt-4 rounded-xl border border-red-100 bg-red-50 px-4 py-3 text-sm text-ledger-up"
        data-test="items-error"
      >
        {{ error }}
      </p>

      <div v-if="loading" class="mt-4 space-y-2" data-test="items-skeleton">
        <div v-for="i in 5" :key="i" class="h-14 animate-pulse rounded-xl bg-white" />
      </div>

      <div v-else-if="!items.length" class="mt-4 rounded-2xl border border-dashed border-slate-200 bg-white px-6 py-14 text-center">
        <p class="text-sm text-ink-soft">还没有记录，先添加第一笔资产</p>
        <button
          type="button"
          class="mt-3 inline-flex items-center gap-1.5 rounded-xl bg-ledger-ink px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark cursor-pointer"
          @click="openCreate"
        >
          <Plus class="h-4 w-4" />
          添加资产
        </button>
      </div>

      <template v-else>
        <div class="mt-4">
          <LedgerItemTable
            :items="items"
            :meta="meta"
            :hidden="hidden"
            :busy-id="removing ? (removeTarget?.id ?? null) : null"
            :mode="mode"
            :total-asset-cents="summary?.total_asset_cents ?? 0"
            :total-liability-cents="summary?.total_liability_cents ?? 0"
            @edit="openEdit"
            @remove="removeTarget = $event"
          />
        </div>

        <LedgerPager
          :total="total"
          :sum-cents="sumCents"
          :page="page"
          :page-count="pageCount"
          @prev="page -= 1"
          @next="page += 1"
        />
      </template>

    </div>

    <LedgerConfirmDialog
      v-if="removeTarget"
      title="删除这条记录？"
      :message="`「${removeTarget.name}」将被删除，当月资产快照会同步重算。该操作不可撤销。`"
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
    <AssetFlowDialog
      :open="formOpen"
      :mode="editing ? 'edit' : 'create'"
      :meta="meta"
      :members="members"
      :initial="editing"
      :initial-category="formCategory"
      :items="flowItems"
      :totals="categoryTotals"
      :counts="categoryCounts"
      :saved-seq="savedSeq"
      :saving="saving"
      :error="formError"
      @close="formOpen = false"
      @submit="submitItem"
      @create-member="handleCreateMember"
    />
  </div>
</template>
