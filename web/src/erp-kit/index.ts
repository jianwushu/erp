import './styles/bill-detail.css'

// 工具函数与常量
export * from './utils/actions'
export * from './utils/date'
export * from './utils/pricing'
export * from './utils/status'

// 组合式函数 (Composables)
export * from './composables/useDocPricing'
export * from './composables/useFieldPerm'
export * from './composables/useColumnConfig'
export * from './composables/useActionColWidth'

// 列表页与表格组件
export { default as ListPageLayout } from './components/list/ListPageLayout.vue'
export { default as ListRightToolbar } from './components/list/ListRightToolbar.vue'
export { default as DocColumnSelector } from './components/list/DocColumnSelector.vue'
export { default as DocProgressCell } from './components/list/DocProgressCell.vue'

// 单据详情/表单页面与部件
export { default as DocFormPage } from './components/doc/DocFormPage.vue'
export type {
  DocFormPageStatusType,
  DocFormPageStatusMeta,
  DocFormPageBadge,
  DocFormPageSourceRef,
} from './components/doc/DocFormPage.vue'
export { default as DocHeaderCard } from './components/doc/DocHeaderCard.vue'
export { default as DocKvField } from './components/doc/DocKvField.vue'
export { default as DocBodyCard } from './components/doc/DocBodyCard.vue'
export type { DocBodyTabDef, DocTotalItem } from './components/doc/DocBodyCard.vue'
export { default as DocAuditInfo } from './components/doc/DocAuditInfo.vue'
export { default as DocAttachmentsPanel } from './components/doc/DocAttachmentsPanel.vue'
export { default as DocLogsPanel } from './components/doc/DocLogsPanel.vue'
export { default as TaxModeSwitch } from './components/doc/TaxModeSwitch.vue'

// 单据关联追溯组件
export { default as DocTraceGraph } from './components/trace/DocTraceGraph.vue'
export { default as DocTraceDrawer } from './components/trace/DocTraceDrawer.vue'

// 跨模块通用交互组件
export { default as ImpExpDialog } from './components/common/ImpExpDialog.vue'
export { default as ImageGallery } from './components/common/ImageGallery.vue'
export type { GalleryItem } from './components/common/ImageGallery.vue'
