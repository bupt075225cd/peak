<script setup lang="ts">
import { ref, watch } from 'vue'
import { useModalBehavior } from '../../composables/useModalBehavior'
import { Archive, Plus, Search, X } from 'lucide-vue-next'
import { searchMarketSymbols } from '../../api/ledger'
import type { AssetKind, MarketSymbolHit, PortfolioAsset, PortfolioAssetInput } from '../../api/ledger'

const props = defineProps<{
  open: boolean
  assets: PortfolioAsset[]
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', input: PortfolioAssetInput): void
  (e: 'archive', id: number): void
  (e: 'update-kind', id: number, kind: AssetKind): void
}>()

type Tab = 'list' | 'create'
const tab = ref<Tab>('list')

const keyword = ref('')
const results = ref<MarketSymbolHit[]>([])
const searching = ref(false)
const searchError = ref('')
const picked = ref<MarketSymbolHit | null>(null)
const alias = ref('')
const customKind = ref<AssetKind>('stock')
const localError = ref('')
let searchTimer: ReturnType<typeof setTimeout> | null = null
// 请求序号：丢弃先发后到的旧搜索结果，避免快速输入时代码与名称错配。
let searchSeq = 0

const active = ref<PortfolioAsset[]>([])
const archived = ref<PortfolioAsset[]>([])

watch(
  () => [props.assets, props.open],
  () => {
    active.value = props.assets.filter((item) => !item.archived)
    archived.value = props.assets.filter((item) => item.archived)
    if (props.open) {
      tab.value = props.assets.length ? 'list' : 'create'
      keyword.value = ''
      results.value = []
      picked.value = null
      alias.value = ''
      localError.value = ''
      searchError.value = ''
    }
  },
  { immediate: true, deep: true },
)

watch(keyword, (value) => {
  if (searchTimer) clearTimeout(searchTimer)
  const text = value.trim()
  // 代码变了：之前自动带出的名称不再可信，先解除匹配（用户手改过的名称保留）。
  if (picked.value && picked.value.symbol.toUpperCase() !== text.toUpperCase()) {
    if (alias.value === picked.value.name) alias.value = ''
    picked.value = null
  }
  if (!text) {
    results.value = []
    return
  }
  const seq = ++searchSeq
  searchTimer = setTimeout(async () => {
    searching.value = true
    searchError.value = ''
    try {
      const hits = await searchMarketSymbols(text)
      if (seq !== searchSeq) return
      results.value = hits
      // 代码完全匹配时直接选中，自动回填资产名称，无需再点结果。
      const exact = hits.find((hit) => hit.symbol.toUpperCase() === text.toUpperCase())
      if (exact) {
        pick(exact)
      } else if (!hits.length) {
        searchError.value = '未找到该代码，可在下方手动添加自定义资产'
      }
    } catch {
      if (seq !== searchSeq) return
      searchError.value = '搜索失败，请稍后重试'
    } finally {
      if (seq === searchSeq) searching.value = false
    }
  }, 300)
})

function pick(hit: MarketSymbolHit) {
  picked.value = hit
  alias.value = hit.name
  customKind.value = hit.kind
}

function changeKind(id: number, event: Event) {
  const kind = (event.target as HTMLSelectElement).value as AssetKind
  emit('update-kind', id, kind)
}

function submit() {
  const symbol = (picked.value?.symbol ?? keyword.value).trim().toUpperCase()
  if (!/^[0-9A-Za-z.\-]{2,16}$/.test(symbol)) {
    localError.value = '资产代码格式不正确'
    return
  }
  if (props.assets.some((item) => item.symbol === symbol)) {
    localError.value = '该资产已在库中'
    return
  }
  localError.value = ''
  emit('submit', {
    symbol,
    alias: alias.value.trim() || undefined,
    kind: customKind.value,
  })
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
    data-test="asset-dialog"
    @click.self="emit('close')"
  >
    <div class="max-h-[92vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white px-6 pb-8 pt-6 shadow-2xl animate-fade-up sm:rounded-3xl outline-none" ref="panelRef" role="dialog" aria-modal="true" tabindex="-1">
      <div class="relative flex items-center justify-center">
        <button
          type="button"
          class="absolute left-0 top-1/2 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-slate-100 text-ink transition-colors hover:bg-slate-200 cursor-pointer"
          aria-label="关闭"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
        <h2 class="text-lg font-semibold text-ink">资产库</h2>
      </div>

      <div class="mt-5 flex gap-2">
        <button
          type="button"
          class="rounded-xl px-3 py-1.5 text-xs transition-colors cursor-pointer"
          :class="tab === 'list' ? 'bg-ledger-ink text-white' : 'bg-slate-100 text-ink-soft'"
          data-test="asset-tab-list"
          @click="tab = 'list'"
        >
          已添加（{{ active.length }}）
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-xl px-3 py-1.5 text-xs transition-colors cursor-pointer"
          :class="tab === 'create' ? 'bg-ledger-ink text-white' : 'bg-slate-100 text-ink-soft'"
          data-test="asset-tab-create"
          @click="tab = 'create'"
        >
          <Plus class="h-3.5 w-3.5" />
          添加资产
        </button>
      </div>

      <!-- 列表 -->
      <div v-if="tab === 'list'" class="mt-4">
        <p v-if="!active.length" class="py-10 text-center text-sm text-ink-faint">还没有资产</p>
        <ul v-else class="divide-y divide-slate-100">
          <li v-for="item in active" :key="item.id" class="flex items-center justify-between gap-3 py-3">
            <div class="min-w-0">
              <p class="truncate text-sm text-ink">{{ item.alias }} <span class="text-xs text-ink-faint">{{ item.symbol }}</span></p>
              <p class="mt-0.5 flex items-center gap-1 text-xs text-ink-faint">
                <select
                  :value="item.kind"
                  class="cursor-pointer rounded bg-transparent text-xs text-ink-soft outline-none"
                  :aria-label="`修改 ${item.alias} 的资产类别`"
                  :data-test="`asset-kind-${item.id}`"
                  @change="changeKind(item.id, $event)"
                >
                  <option value="stock">股票</option>
                  <option value="etf">场内基金</option>
                  <option value="fund_otc">场外基金</option>
                  <option value="bond">债券</option>
                  <option value="cash">现金</option>
                </select>
                <span>· {{ item.currency }}</span>
              </p>
            </div>
            <button
              type="button"
              class="rounded-lg p-2 text-ink-faint transition-colors hover:bg-slate-100 hover:text-ink cursor-pointer"
              :aria-label="`归档 ${item.alias}`"
              :data-test="`asset-archive-${item.id}`"
              @click="emit('archive', item.id)"
            >
              <Archive class="h-4 w-4" />
            </button>
          </li>
        </ul>
        <p v-if="archived.length" class="mt-4 text-xs text-ink-faint">已归档 {{ archived.length }} 个标的（历史交易仍计入收益）</p>
      </div>

      <!-- 新增 -->
      <div v-else class="mt-4">
        <label class="block">
          <span class="text-sm text-ink-soft">资产代码</span>
          <div class="ledger-field mt-2 flex items-center">
            <Search class="mr-2 h-4 w-4 text-ink-faint" />
            <input
              v-model="keyword"
              placeholder="如 600519 / 110011"
              class="min-w-0 flex-1 bg-transparent text-base text-ink outline-none placeholder:text-ink-faint"
              data-test="asset-symbol"
            />
          </div>
        </label>

        <p v-if="searching" class="mt-2 text-xs text-ink-faint">搜索中…</p>
        <p v-else-if="searchError" class="mt-2 text-xs text-ink-faint" data-test="asset-search-hint">{{ searchError }}</p>

        <ul v-if="results.length" class="mt-2 max-h-40 overflow-y-auto rounded-2xl bg-slate-50 p-1">
          <li v-for="hit in results" :key="hit.symbol">
            <button
              type="button"
              class="w-full rounded-xl px-3 py-2 text-left text-sm transition-colors hover:bg-white cursor-pointer"
              :class="picked?.symbol === hit.symbol ? 'bg-white font-medium text-ink' : 'text-ink-soft'"
              :data-test="`asset-hit-${hit.symbol}`"
              @click="pick(hit)"
            >
              <span class="text-ink">{{ hit.symbol }}</span>
              <span class="ml-2">{{ hit.name }}</span>
            </button>
          </li>
        </ul>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">显示名称</span>
          <input
            v-model="alias"
            maxlength="64"
            placeholder="默认为资产名称"
            class="ledger-input mt-2 w-full text-base"
            data-test="asset-alias"
          />
        </label>

        <label class="mt-4 block">
          <span class="text-sm text-ink-soft">资产类别</span>
          <select
            v-model="customKind"
            class="ledger-input mt-2 w-full text-base"
            data-test="asset-kind"
          >
            <option value="stock">股票</option>
            <option value="etf">场内基金</option>
            <option value="fund_otc">场外基金</option>
            <option value="bond">债券</option>
          </select>
        </label>
        <p v-if="picked" class="mt-3 text-xs text-ink-faint">
          已匹配：{{ picked.name }}。同一代码同时在场内/场外挂牌时（如 LOF 基金），请按实际份额选择类别。
        </p>

        <p v-if="localError || error" class="mt-3 text-xs text-ledger-up" data-test="asset-error">
          {{ localError || error }}
        </p>

        <button
          type="button"
          class="mt-6 w-full rounded-full bg-ledger-ink py-3.5 text-base font-medium text-white transition-colors hover:bg-ledger-ink-dark disabled:cursor-not-allowed disabled:bg-ledger-disabled"
          :disabled="saving"
          data-test="asset-submit"
          @click="submit"
        >
          {{ saving ? '保存中…' : '添加资产' }}
        </button>
      </div>
    </div>
  </div>
</template>
