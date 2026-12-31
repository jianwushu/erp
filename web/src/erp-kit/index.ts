import './styles/bill-detail.css'

// 工具函数与常量
export * from './utils/actions'
export * from './utils/date'
export * from './utils/pricing'
export * from './utils/status'

// 组合式函数 (Composables)
export * from './composables/useDocPricing'
export * from './composables/useFieldPerm'
export * from './composables/useActionColWidth'

// 列表页、字段说明、漫游引导与列配置复用底座 kit（字段权限 perm 由底座 useColumnConfig 统一支持）
export { FieldLabel, ListPageLayout, ListRightToolbar, PageTour, sortNumeric, toSortableNumber, useColumnConfig, usePageTour } from '@/kit'
export type { ColumnDef, ColumnPreset, ColumnPerm, ResolvedTourStep, TourStepConfig } from '@/kit'
export { default as DocColumnSelector } from './components/list/DocColumnSelector.vue'
export { default as DocProgressCell } from './components/list/DocProgressCell.vue'

// 单据详情/表单页面与部件
export { default as DocFormPage } from './components/doc/DocFormPage.vue'
export type {
  DocFormPageStatusType,
  DocFormPageStatusMeta,
  DocFormPageBadge,
  DocFormPageSourceRef,
  DocFormPageTourCtx,
} from './components/doc/DocFormPage.vue'
export { default as DocHeaderCard } from './components/doc/DocHeaderCard.vue'
export { default as DocKvField } from './components/doc/DocKvField.vue'
export { default as DocBodyCard } from './components/doc/DocBodyCard.vue'
export type { DocBodyTabDef, DocTotalItem } from './components/doc/DocBodyCard.vue'
export { default as DocAuditInfo } from './components/doc/DocAuditInfo.vue'
export { default as DocAttachmentsPanel } from './components/doc/DocAttachmentsPanel.vue'
export { default as DocLogsPanel } from './components/doc/DocLogsPanel.vue'
export { default as TaxModeSwitch } from './components/doc/TaxModeSwitch.vue'
export { default as DocActionBar } from './components/doc/DocActionBar.vue'
export type { DocActionItem, DocActionMoreGroup } from './components/doc/DocActionBar.vue'
export { default as TableRowActions } from './components/doc/TableRowActions.vue'
export type { TableRowActionItem } from './components/doc/TableRowActions.vue'
export { default as SplitMergeWorkbench } from './components/doc/SplitMergeWorkbench.vue'
export type {
  WorkbenchOption,
  WorkbenchSourceLine,
  WorkbenchSourceAlloc,
  WorkbenchTargetLinePayload,
  WorkbenchTargetPayload,
  WorkbenchStrategy,
} from './components/doc/SplitMergeWorkbench.vue'

// 单据关联追溯组件
export { default as DocTraceGraph } from './components/trace/DocTraceGraph.vue'
export { default as DocTraceDrawer } from './components/trace/DocTraceDrawer.vue'

// 跨模块通用交互组件
export { default as ImpExpDialog } from './components/common/ImpExpDialog.vue'
export { default as PrintDialog } from '@/modules/print/components/PrintDialog.vue'
export {
  canPrintBiz,
  ensurePrintRegistryLoaded,
  getPrintMeta,
  resetPrintRegistry,
  usePrintRegistry,
} from '@/modules/print/composables/usePrintRegistry'
export { openPrintDialog, type OpenPrintDialogOptions } from '@/modules/print/composables/usePrintDialog'
export { default as ImageGallery } from './components/common/ImageGallery.vue'
export type { GalleryItem } from './components/common/ImageGallery.vue'
export { default as RemoteSelect } from './components/common/RemoteSelect.vue'
export type {
  RemoteSelectFallback,
  RemoteSelectFetcher,
  RemoteSelectPageResult,
} from './components/common/RemoteSelect.vue'
export { default as TaxRateSelect, normalizeTaxRate } from './components/common/TaxRateSelect.vue'
export type { TaxRateOption } from './components/common/TaxRateSelect.vue'
