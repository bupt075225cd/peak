<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { ArrowRight, Check, ChevronDown, Plus, X } from 'lucide-vue-next'
import UpdateAssetSheet from './UpdateAssetSheet.vue'
import UpdateCategorySteps from './UpdateCategorySteps.vue'
import UpdateSubtypeSheet from './UpdateSubtypeSheet.vue'
import { ledgerIcon } from './ledgerIcons'
import type {
  LedgerCategory,
  LedgerItem,
  LedgerItemInput,
  LedgerMember,
  LedgerMeta,
  LedgerSubTypeMeta,
} from '../../api/ledger'
import { formatCents, formatMonthDay } from '../../utils/money'

// 资产组成页的添加/编辑弹窗：复用「更新家庭资产」的分类步进与子类弹层交互。
// 添加时先选分类与子类，编辑时直接进入对应子类的录入弹层。
const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  meta: LedgerMeta | null
  members: LedgerMember[]
  initial: LedgerItem | null
  initialCategory?: LedgerCategory
  /** 当前分类下已添加的条目（按成员分组展示）。 */
  items: LedgerItem[]
  totals: Partial<Record<LedgerCategory, number>>
  counts: Partial<Record<LedgerCategory, number>>
  /** 每次新增成功后递增，用于收起录入弹层但保留对话框。 */
  savedSeq: number
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: LedgerItemInput): void
  (e: 'create-member', name: string): void
  (e: 'go-returns'): void
}>()

const categories = computed(() => props.meta?.categories ?? [])
const activeKey = ref<LedgerCategory>('liquid')
const activeCategory = computed(
  () => categories.value.find((item) => item.key === activeKey.value) ?? categories.value[0] ?? null,
)
const quickSubType = computed(() => activeCategory.value?.sub_types[0] ?? null)
const categoryItems = computed(() => props.items.filter((item) => item.category === activeKey.value))
const hasItems = computed(() => categoryItems.value.length > 0)
const isInvestment = computed(() => activeKey.value === 'investment')
// 已添加条目按成员分组：本人固定在最前，其余按成员列表顺序。
const memberGroups = computed(() => {
  const groups = new Map<string, { key: string; label: string; items: LedgerItem[] }>()
  for (const item of categoryItems.value) {
    const key = item.member_id == null ? 'self' : String(item.member_id)
    const group = groups.get(key) ?? { key, label: item.member_id == null ? '我' : item.member_name || '成员', items: [] }
    group.items.push(item)
    groups.set(key, group)
  }
  const order = ['self', ...props.members.map((member) => String(member.id))]
  return [...groups.values()].sort((a, b) => {
    const ai = order.indexOf(a.key)
    const bi = order.indexOf(b.key)
    return (ai < 0 ? Number.MAX_SAFE_INTEGER : ai) - (bi < 0 ? Number.MAX_SAFE_INTEGER : bi)
  })
})
const activeIndex = computed(() => categories.value.findIndex((item) => item.key === activeKey.value))
const isLast = computed(() => activeIndex.value >= 0 && activeIndex.value === categories.value.length - 1)
const nextCategory = computed(() => (isLast.value ? null : (categories.value[activeIndex.value + 1] ?? null)))

const hintOpen = ref(false)
const subtypeOpen = ref(false)
const assetOpen = ref(false)
const draftSubType = ref<LedgerSubTypeMeta | null>(null)

watch(
  () => props.open,
  (open) => {
    if (!open) {
      subtypeOpen.value = false
      assetOpen.value = false
      return
    }
    hintOpen.value = false
    subtypeOpen.value = false
    const init = props.initial
    if (props.mode === 'edit' && init) {
      activeKey.value = init.category
      draftSubType.value =
        activeCategory.value?.sub_types.find((sub) => sub.key === init.sub_type) ??
        ({ key: init.sub_type, label: init.name, icon: 'Package', is_fixed: false } as LedgerSubTypeMeta)
      assetOpen.value = true
      return
    }
    activeKey.value = props.initialCategory ?? categories.value[0]?.key ?? 'liquid'
    draftSubType.value = null
    assetOpen.value = false
  },
  { immediate: true },
)

// 新增成功后收起录入弹层，保留当前分类页供继续添加或下一步。
watch(
  () => props.savedSeq,
  () => {
    assetOpen.value = false
    draftSubType.value = null
  },
)

function selectCategory(key: LedgerCategory) {
  activeKey.value = key
  hintOpen.value = false
}

function pickSubtype(key: string) {
  subtypeOpen.value = false
  const sub = activeCategory.value?.sub_types.find((item) => item.key === key)
  if (!sub) return
  draftSubType.value = sub
  assetOpen.value = true
}

function closeAll() {
  subtypeOpen.value = false
  assetOpen.value = false
  emit('close')
}

function closeAssetSheet() {
  assetOpen.value = false
  if (props.mode === 'edit') closeAll()
}

function nextStep() {
  if (isLast.value) {
    closeAll()
    return
  }
  const next = nextCategory.value
  if (next) selectCategory(next.key)
}

function currencySymbol(code: string): string {
  return props.meta?.currencies.find((item) => item.key === code)?.symbol ?? '¥'
}

function amountText(item: LedgerItem): string {
  const sign = item.category === 'liability' ? '-' : ''
  const original = `${currencySymbol(item.currency)} ${sign}${formatCents(Math.abs(item.amount_cents))}`
  if (item.currency && item.currency !== 'CNY' && item.amount_cny_cents != null) {
    const cnySign = item.category === 'liability' ? '-' : ''
    return `${original} ≈ ¥${cnySign}${formatCents(Math.abs(item.amount_cny_cents))}`
  }
  return original
}

const panelRef = ref<HTMLElement | null>(null)
useModalBehavior({
  open: () => props.open,
  panel: panelRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 backdrop-blur-sm sm:items-center"
    data-test="asset-flow"
    @click.self="closeAll"
  >
    <div class="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-7 shadow-2xl animate-fade-up sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-10 w-10 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          data-test="asset-flow-close"
          @click="closeAll"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink" data-test="asset-flow-title">
          {{ mode === 'create' ? '添加资产' : '更新资产' }}
        </h2>
      </div>

      <div class="mt-6">
        <UpdateCategorySteps
          :categories="categories"
          :active="activeKey"
          :totals="totals"
          :counts="counts"
          @select="selectCategory"
        />
      </div>

      <div v-if="activeCategory?.description" class="mt-4 overflow-hidden rounded-xl bg-white">
        <button
          type="button"
          class="flex w-full items-center justify-between px-4 py-3.5 text-left cursor-pointer"
          data-test="asset-flow-hint-toggle"
          :aria-expanded="hintOpen"
          @click="hintOpen = !hintOpen"
        >
          <span class="text-sm text-ink-soft">什么是{{ activeCategory.label }}</span>
          <ChevronDown class="h-4 w-4 text-ink-faint transition-transform" :class="hintOpen ? 'rotate-180' : ''" />
        </button>
        <p
          v-if="hintOpen"
          class="border-t border-slate-100 px-4 py-3 text-xs leading-relaxed text-ink-soft"
          data-test="asset-flow-hint"
        >
          {{ activeCategory.description }}
        </p>
      </div>

      <!-- 已添加条目按成员分组展示 -->
      <section v-if="memberGroups.length" class="mt-5 space-y-3" data-test="asset-flow-groups">
        <div
          v-for="group in memberGroups"
          :key="group.key"
          class="rounded-2xl bg-ledger-input px-3 py-3"
          :data-test="`asset-flow-group-${group.key}`"
        >
          <p class="px-1 text-sm font-semibold text-ledger-invest">{{ group.label }}</p>
          <ul class="mt-2 overflow-hidden rounded-xl bg-white px-4">
            <li
              v-for="item in group.items"
              :key="item.id"
              class="flex items-center justify-between gap-3 border-b border-slate-100 py-3 last:border-0"
              :data-test="`asset-flow-item-${item.id}`"
            >
              <span class="min-w-0 flex-1 truncate text-sm text-ink">{{ item.name }}</span>
              <span class="shrink-0 text-right">
                <span class="block text-sm font-medium tabular-nums text-ink">{{ amountText(item) }}</span>
                <span class="block text-[11px] text-ink-faint">{{ formatMonthDay(item.updated_at) }}</span>
              </span>
            </li>
          </ul>
        </div>
      </section>

      <!-- 投资理财由收益页自动核算，只读展示并引导前往编辑 -->
      <div
        v-if="isInvestment"
        class="mt-6 rounded-2xl bg-ledger-input px-4 py-4"
        data-test="asset-flow-investment-guide"
      >
        <p class="text-sm text-ink-soft">投资理财已由投资收益页自动核算，请前往投资收益页记录交易、现金与资产库。</p>
        <button
          type="button"
          class="mt-3 w-full rounded-full bg-ledger-ink py-3 text-sm font-medium text-white transition-colors hover:bg-ledger-ink-dark cursor-pointer"
          data-test="asset-flow-go-returns"
          @click="emit('go-returns')"
        >
          去投资收益页
        </button>
      </div>

      <div v-else class="mt-6">
        <p v-if="hasItems" class="text-xs text-ink-faint">继续添加</p>
        <div class="mt-2 space-y-2">
          <button
            v-if="!hasItems && quickSubType"
            type="button"
            class="flex w-full items-center gap-3 rounded-xl border border-dashed border-slate-300 bg-white px-4 py-3.5 text-left transition-colors hover:border-ledger-ink cursor-pointer"
            data-test="asset-flow-quick-add"
            @click="pickSubtype(quickSubType.key)"
          >
            <component :is="ledgerIcon(quickSubType.icon)" class="h-4 w-4 text-ink-soft" />
            <span class="flex-1 text-sm text-ink">{{ quickSubType.label }}</span>
            <Plus class="h-4 w-4 text-ink-faint" />
          </button>
          <button
            type="button"
            class="flex w-full items-center gap-3 rounded-xl border border-dashed border-slate-300 bg-white px-4 py-3.5 text-left transition-colors hover:border-ledger-ink cursor-pointer"
            data-test="asset-flow-more"
            @click="subtypeOpen = true"
          >
            <span class="flex h-5 w-5 items-center justify-center rounded-full bg-slate-200 text-white">
              <Plus class="h-3 w-3" />
            </span>
            <span class="flex-1 text-sm text-ink">更多{{ activeCategory?.label ?? '' }}</span>
          </button>
        </div>
      </div>

      <!-- 完成一项后继续下一步分类；最后一步收尾关闭 -->
      <div v-if="mode === 'create'" class="mt-8 flex flex-col items-center gap-1.5">
        <button
          type="button"
          class="flex h-12 w-12 items-center justify-center rounded-full bg-ledger-ink text-white shadow-lg shadow-blue-500/25 transition-colors hover:bg-ledger-ink-dark cursor-pointer"
          :aria-label="isLast ? '完成添加并关闭' : `下一步：${nextCategory?.label ?? ''}`"
          data-test="asset-flow-next"
          @click="nextStep"
        >
          <Check v-if="isLast" class="h-5 w-5" />
          <ArrowRight v-else class="h-5 w-5" />
        </button>
        <span class="text-xs text-ink-faint">{{ isLast ? '完成' : `下一步：${nextCategory?.label ?? ''}` }}</span>
      </div>
    </div>
  </div>

  <UpdateSubtypeSheet
    :open="subtypeOpen"
    :title="`更多${activeCategory?.label ?? ''}`"
    :description="activeCategory?.description ?? ''"
    :subtypes="activeCategory?.sub_types ?? []"
    @close="subtypeOpen = false"
    @pick="pickSubtype"
  />

  <UpdateAssetSheet
    :open="assetOpen"
    :mode="mode"
    :category="activeCategory"
    :sub-type="draftSubType"
    :members="members"
    :currencies="meta?.currencies ?? []"
    :risk-types="meta?.risk_types ?? []"
    :initial="initial"
    :saving="saving"
    :error="error"
    @close="closeAssetSheet"
    @submit="emit('submit', $event)"
    @create-member="emit('create-member', $event)"
  />
</template>
