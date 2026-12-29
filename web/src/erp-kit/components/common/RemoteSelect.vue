<script setup lang="ts">
/**
 * 通用远程分页增量下拉组件（ERP 业务单据公用）。
 *
 * 特性：
 * - 默认懒加载（首次展开下拉才拉取前 pageSize 条，默认 10 条），也支持 preload=true 预加载前 10 条；
 * - 下拉列表滚动触底自动增量加载下一页（每次 +pageSize 条），避免一次性全量拉取；
 * - 内置防抖远程关键词搜索；
 * - 支持 fallbackOption，确保编辑/复制态已选值不在前 10 条时仍能正确回显名称而非 UUID。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'

export interface RemoteSelectPageResult<T = any> {
  list: T[]
  total: number
  hasMore?: boolean
}

export type RemoteSelectFetcher<T = any> = (params: {
  keyword: string
  page: number
  pageSize: number
}) => Promise<RemoteSelectPageResult<T>>

export interface RemoteSelectFallback {
  value: string
  label: string
}

const props = withDefaults(
  defineProps<{
    modelValue?: string | null
    fetcher: RemoteSelectFetcher
    valueKey?: string
    labelFormatter?: (item: any) => string
    pageSize?: number
    preload?: boolean
    fallbackOption?: RemoteSelectFallback | null
    placeholder?: string
    disabled?: boolean
    clearable?: boolean
    size?: 'large' | 'default' | 'small'
    debounceMs?: number
    popperClass?: string
  }>(),
  {
    modelValue: '',
    valueKey: 'id',
    labelFormatter: undefined,
    pageSize: 10,
    preload: false,
    fallbackOption: null,
    placeholder: '',
    disabled: false,
    clearable: false,
    size: 'default',
    debounceMs: 250,
    popperClass: '',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'change', value: string, item?: any): void
}>()

const uid = Math.random().toString(36).slice(2, 10)
const uniquePopperClass = `erp-remote-select-popper-${uid}`
const mergedPopperClass = computed(() =>
  props.popperClass ? `${uniquePopperClass} ${props.popperClass}` : uniquePopperClass,
)

const options = ref<any[]>([])
const loading = ref(false)
const loadingMore = ref(false)
const loadedOnce = ref(false)
const page = ref(1)
const total = ref(0)
const hasMore = ref(false)
const currentKeyword = ref('')

let searchTimer: ReturnType<typeof setTimeout> | null = null
let reqSeq = 0
let scrollEl: HTMLElement | null = null

function getValue(item: any): string {
  return String(item?.[props.valueKey] ?? '')
}

function getLabel(item: any): string {
  if (props.labelFormatter) return props.labelFormatter(item)
  return String(item?.label ?? item?.name ?? getValue(item))
}

// 如果当前选中值不在已加载列表中，追加一条隐藏/兜底选项用于回显名称，避免显示原始 ID
const showFallback = computed(() => {
  const val = props.modelValue
  if (!val || !props.fallbackOption || props.fallbackOption.value !== val) return false
  return !options.value.some((it) => getValue(it) === val)
})

async function fetchPage(targetPage: number, keyword: string, append: boolean) {
  const seq = ++reqSeq
  if (append) loadingMore.value = true
  else loading.value = true
  try {
    const res = await props.fetcher({
      keyword,
      page: targetPage,
      pageSize: props.pageSize,
    })
    if (seq !== reqSeq) return
    const list = Array.isArray(res?.list) ? res.list : []
    total.value = Number(res?.total ?? list.length)
    page.value = targetPage
    if (append) {
      const seen = new Set(options.value.map((it) => getValue(it)))
      for (const item of list) {
        const k = getValue(item)
        if (!seen.has(k)) {
          seen.add(k)
          options.value.push(item)
        }
      }
    } else {
      options.value = list
    }
    hasMore.value =
      typeof res?.hasMore === 'boolean'
        ? res.hasMore
        : options.value.length < total.value
    loadedOnce.value = true
  } catch {
    if (seq === reqSeq && !append) {
      options.value = []
      hasMore.value = false
    }
  } finally {
    if (seq === reqSeq) {
      loading.value = false
      loadingMore.value = false
    }
  }
}

function handleRemoteSearch(query: string) {
  const kw = query.trim()
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    currentKeyword.value = kw
    void fetchPage(1, kw, false)
  }, props.debounceMs)
}

function onScroll(e: Event) {
  const el = e.target as HTMLElement | null
  if (!el || loading.value || loadingMore.value || !hasMore.value) return
  if (el.scrollHeight - el.scrollTop - el.clientHeight <= 36) {
    void fetchPage(page.value + 1, currentKeyword.value, true)
  }
}

function detachScroll() {
  if (scrollEl) {
    scrollEl.removeEventListener('scroll', onScroll)
    scrollEl = null
  }
}

async function attachScroll() {
  await nextTick()
  detachScroll()
  const el = document.querySelector<HTMLElement>(`.${uniquePopperClass} .el-select-dropdown__wrap`)
  if (el) {
    scrollEl = el
    scrollEl.addEventListener('scroll', onScroll, { passive: true })
  }
}

function handleVisibleChange(visible: boolean) {
  if (visible) {
    if (!loadedOnce.value) {
      void fetchPage(1, currentKeyword.value, false)
    } else if (currentKeyword.value !== '') {
      // 上次搜索留下的关键词在重新展开时重置为默认首页
      currentKeyword.value = ''
      void fetchPage(1, '', false)
    }
    void attachScroll()
  } else {
    detachScroll()
  }
}

function handleChange(val: string) {
  const nextVal = val ?? ''
  emit('update:modelValue', nextVal)
  const hit = options.value.find((it) => getValue(it) === nextVal)
  emit('change', nextVal, hit)
}

onMounted(() => {
  if (props.preload && !props.disabled) {
    void fetchPage(1, '', false)
  }
})

onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
  detachScroll()
})
</script>

<template>
  <el-select
    :model-value="modelValue || ''"
    filterable
    remote
    remote-show-suffix
    :remote-method="handleRemoteSearch"
    :loading="loading"
    :disabled="disabled"
    :clearable="clearable"
    :size="size"
    :placeholder="placeholder"
    :popper-class="mergedPopperClass"
    style="width: 100%"
    @visible-change="handleVisibleChange"
    @change="handleChange"
  >
    <el-option
      v-if="showFallback && fallbackOption"
      :key="`__fb_${fallbackOption.value}`"
      :label="fallbackOption.label"
      :value="fallbackOption.value"
    />
    <el-option
      v-for="item in options"
      :key="getValue(item)"
      :label="getLabel(item)"
      :value="getValue(item)"
    >
      <slot name="option" :item="item">
        <span>{{ getLabel(item) }}</span>
      </slot>
    </el-option>
    <template v-if="loadedOnce && total > 0" #footer>
      <div class="px-2 py-1 text-center text-xs text-slate-400">
        <span v-if="loadingMore">加载更多中...</span>
        <span v-else-if="hasMore">向下滚动加载更多（已加载 {{ options.length }} / {{ total }}）</span>
        <span v-else>已加载全部（共 {{ total }} 条）</span>
      </div>
    </template>
  </el-select>
</template>
