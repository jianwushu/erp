<script setup lang="ts">
import { computed, ref, useSlots, watch } from 'vue'
import { useResponsive } from '@/kernel/composables/useResponsive'
import type { ColumnDef, ColumnPreset } from './useColumnConfig'
import ListRightToolbar from './ListRightToolbar.vue'

defineOptions({ name: 'ListPageLayout' })

const props = withDefaults(
  defineProps<{
    /** 是否显示搜索区（可选受控；不传则由内部状态管理） */
    showSearch?: boolean
    /** 是否允许通过右侧工具栏显隐搜索区 */
    searchToggleable?: boolean
    /** 是否显示右侧刷新按钮 */
    showRefresh?: boolean
    /** 是否显示右侧操作引导按钮 */
    showTour?: boolean
    /** 列表加载态（同步给刷新按钮） */
    loading?: boolean
    /** 列定义（传了即在右侧工具栏启用列显隐） */
    columns?: ColumnDef[]
    /** 当前可见列 key 列表 */
    visibleKeys?: string[]
    /** 可选列预设方案 */
    presets?: ColumnPreset[]
    /** 当前激活的列预设 key */
    activePreset?: string
    /** 总条数（传入时自动渲染底部分页；也可通过 #pagination 插槽自定义） */
    total?: number
    /** 当前页码 */
    page?: number
    /** 每页条数 */
    pageSize?: number
    /** 每页条数选项 */
    pageSizes?: number[]
    /** 分页布局 */
    paginationLayout?: string
  }>(),
  {
    showSearch: undefined,
    searchToggleable: true,
    showRefresh: true,
    showTour: false,
    loading: false,
    columns: () => [],
    visibleKeys: () => [],
    presets: () => [],
    activePreset: '',
    total: undefined,
    page: 1,
    pageSize: 20,
    pageSizes: () => [10, 20, 50, 100],
    paginationLayout: 'total, sizes, prev, pager, next, jumper',
  },
)

const emit = defineEmits<{
  (e: 'update:showSearch', val: boolean): void
  (e: 'update:visibleKeys', val: string[]): void
  (e: 'applyPreset', key: string): void
  (e: 'resetColumns'): void
  (e: 'refresh'): void
  (e: 'startTour'): void
  (e: 'update:page', val: number): void
  (e: 'update:pageSize', val: number): void
  (e: 'pageChange', currentPage: number, pageSize: number): void
}>()

const slots = useSlots()
const { isMobile } = useResponsive()
const innerShowSearch = ref(!isMobile.value)

watch(isMobile, (mobile) => {
  if (props.showSearch === undefined) {
    innerShowSearch.value = !mobile
  }
})

const effectivePaginationLayout = computed(() =>
  isMobile.value ? 'prev, pager, next' : props.paginationLayout,
)

const searchVisible = computed({
  get: () => (props.showSearch === undefined ? innerShowSearch.value : props.showSearch),
  set: (val: boolean) => {
    innerShowSearch.value = val
    emit('update:showSearch', val)
  },
})

const hasSearchSlot = computed(() => Boolean(slots.search))
const hasToolbarRow = computed(
  () =>
    Boolean(slots.toolbar) ||
    Boolean(slots.tools) ||
    (props.searchToggleable && hasSearchSlot.value) ||
    props.showRefresh ||
    props.showTour ||
    props.columns.length > 0,
)
const hasPagination = computed(() => Boolean(slots.pagination) || props.total !== undefined)

const currentPage = computed({
  get: () => props.page,
  set: (val: number) => emit('update:page', val),
})

const currentPageSize = computed({
  get: () => props.pageSize,
  set: (val: number) => emit('update:pageSize', val),
})

function handlePaginationChange(p: number, ps: number) {
  emit('pageChange', p, ps)
}
</script>

<template>
  <div class="ba-list-page">
    <!-- 顶部条件搜索卡片 -->
    <el-card v-if="hasSearchSlot" v-show="searchVisible" shadow="never" class="ba-list-search-card">
      <div class="ba-list-search">
        <slot name="search" />
      </div>
    </el-card>

    <!-- 下方列表主体卡片（撑满剩余视口高度） -->
    <el-card shadow="never" class="ba-list-body-card">
      <!-- 可选顶部扩展区（如状态标签页 / 汇总条） -->
      <div v-if="$slots.header" class="ba-list-header">
        <slot name="header" />
      </div>

      <!-- 工具栏：左侧操作按钮 + 右侧列表工具 -->
      <div v-if="hasToolbarRow" class="ba-list-toolbar">
        <div class="ba-list-toolbar-left">
          <slot name="toolbar" />
        </div>
        <ListRightToolbar
          v-model:show-search="searchVisible"
          :enable-search-toggle="searchToggleable && hasSearchSlot"
          :show-refresh="showRefresh"
          :show-tour="showTour"
          :loading="loading"
          :columns="columns"
          :visible-keys="visibleKeys"
          :presets="presets"
          :active-preset="activePreset"
          @update:visible-keys="emit('update:visibleKeys', $event)"
          @apply-preset="emit('applyPreset', $event)"
          @reset-columns="emit('resetColumns')"
          @refresh="emit('refresh')"
          @start-tour="emit('startTour')"
        >
          <slot name="tools" />
        </ListRightToolbar>
      </div>

      <!-- 表格主体（自适应剩余高度，内部滚动） -->
      <div class="ba-list-table-wrap">
        <slot />
      </div>

      <!-- 底部分页区（固定锚定在卡片底部） -->
      <div v-if="hasPagination" class="ba-list-pagination">
        <slot name="pagination">
          <el-pagination
            v-model:current-page="currentPage"
            v-model:page-size="currentPageSize"
            :page-sizes="pageSizes"
            :total="total ?? 0"
            :layout="effectivePaginationLayout"
            :size="isMobile ? 'small' : 'default'"
            background
            @change="handlePaginationChange"
          />
        </slot>
      </div>
    </el-card>

    <!-- 抽屉 / 弹窗等浮层 -->
    <slot name="extra" />
  </div>
</template>

<style scoped>
.ba-list-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  min-height: 460px;
  box-sizing: border-box;
}

/* ---------- 搜索卡片 ---------- */
.ba-list-search-card {
  flex-shrink: 0;
}

.ba-list-search-card :deep(.el-card__body) {
  padding: 12px 16px;
}

.ba-list-search :deep(.el-form--inline) {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
}

.ba-list-search :deep(.el-form--inline .el-form-item) {
  margin-right: 0;
  margin-bottom: 0;
}

.ba-list-search :deep(.el-form-item__label) {
  font-size: 13px;
  color: #475569;
  font-weight: 500;
}

.ba-list-search :deep(.el-button),
.ba-list-toolbar-left :deep(.el-button) {
  font-size: 13px;
  font-weight: 500;
}

/* ---------- 列表主体卡片 ---------- */
.ba-list-body-card {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.ba-list-body-card :deep(.el-card__body) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 14px 16px;
}

/* ---------- 可选头部区 ---------- */
.ba-list-header {
  flex-shrink: 0;
  margin-bottom: 10px;
}

/* ---------- 工具栏 ---------- */
.ba-list-toolbar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-bottom: 12px;
}

.ba-list-toolbar-left {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.ba-list-toolbar-left :deep(.el-button + .el-button) {
  margin-left: 0;
}

/* ---------- 表格主体与统一字体/操作列排版 ---------- */
.ba-list-table-wrap {
  flex: 1;
  min-height: 0;
  width: 100%;
  overflow: hidden;
}

.ba-list-table-wrap :deep(.el-table) {
  font-size: 13px;
  color: #334155;
  font-variant-numeric: tabular-nums;
}

/* 1440px 主流宽屏收敛单元格左右内边距，减少右侧固定操作列遮挡相邻列 */
@media (max-width: 1600px) {
  .ba-list-table-wrap :deep(.el-table .cell) {
    padding-left: 8px;
    padding-right: 8px;
  }
}

.ba-list-table-wrap :deep(.el-table th.el-table__cell) {
  background-color: #f8fafc;
  color: #334155;
  font-weight: 600;
  font-size: 13px;
}

.ba-list-table-wrap :deep(.ba-row-actions) {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  white-space: nowrap;
  line-height: 1.2;
}

.ba-list-table-wrap :deep(.ba-row-actions .el-button) {
  padding: 0;
  height: auto;
  font-size: 13px;
  font-weight: 400;
}

.ba-list-table-wrap :deep(.ba-row-actions .el-button + .el-button) {
  margin-left: 0;
}

.ba-list-table-wrap :deep(.ba-row-actions .el-dropdown) {
  display: inline-flex;
  align-items: center;
  line-height: 1.2;
}

/* ---------- 分页区 ---------- */
.ba-list-pagination {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  padding-top: 12px;
}

/* ---------- 移动端 / 小屏适配 ---------- */
@media (max-width: 767px) {
  .ba-list-page {
    gap: 8px;
    min-height: 360px;
  }

  .ba-list-search-card :deep(.el-card__body) {
    padding: 10px 12px;
  }

  .ba-list-search :deep(.el-form--inline) {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
  }

  .ba-list-search :deep(.el-form--inline .el-form-item) {
    width: 100%;
    display: flex;
  }

  .ba-list-search :deep(.el-form--inline .el-form-item__content) {
    flex: 1;
    min-width: 0;
  }

  .ba-list-search :deep(.el-input),
  .ba-list-search :deep(.el-select),
  .ba-list-search :deep(.el-date-editor) {
    width: 100% !important;
  }

  .ba-list-body-card :deep(.el-card__body) {
    padding: 10px 12px;
  }

  .ba-list-toolbar {
    margin-bottom: 8px;
  }

  .ba-list-pagination {
    justify-content: center;
    padding-top: 10px;
  }
}
</style>
