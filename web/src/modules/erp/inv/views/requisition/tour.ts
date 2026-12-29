import type { DocFormPageTourCtx, TourStepConfig } from '@/erp-kit'

type TranslateFn = (key: string) => string

export const INV_REQUISITION_FORM_TOUR_KEY = 'inv.requisition.form'
export const INV_REQUISITION_LIST_TOUR_KEY = 'inv.requisition.list'

/**
 * 领用申请单新建 / 编辑 / 查看页专属业务漫游引导。
 * 随业务页面就近放置于 views/requisition/tour.ts，通过 DocFormPage 的 :tour-steps 注入。
 */
export function buildRequisitionFormTourSteps(
  t: TranslateFn,
  ctx: DocFormPageTourCtx,
): TourStepConfig[] {
  return [
    {
      target: () => ctx.titleBarEl,
      title: t('inv.requisition.tour.formTitleBarTitle'),
      description: t('inv.requisition.tour.formTitleBarDesc'),
      placement: 'bottom-start',
    },
    {
      target: () =>
        ctx.pageEl?.querySelector<HTMLElement>('[data-tour="req-purpose"]') ??
        ctx.pageEl?.querySelector<HTMLElement>('.erp-header-card') ??
        null,
      title: t('inv.requisition.tour.formPurposeTitle'),
      description: t('inv.requisition.tour.formPurposeDesc'),
      placement: 'bottom-start',
    },
    {
      target: () => ctx.pageEl?.querySelector<HTMLElement>('[data-tour="req-warehouse"]') ?? null,
      title: t('inv.requisition.tour.formWarehouseTitle'),
      description: t('inv.requisition.tour.formWarehouseDesc'),
      placement: 'bottom',
    },
    {
      target: () => ctx.pageEl?.querySelector<HTMLElement>('.erp-detail-tabs-wrap') ?? null,
      title: t('inv.requisition.tour.formItemsTitle'),
      description: t('inv.requisition.tour.formItemsDesc'),
      placement: 'top',
    },
    {
      target: () => ctx.actionsBarEl,
      title: t('inv.requisition.tour.formActionsTitle'),
      description: t('inv.requisition.tour.formActionsDesc'),
      placement: 'bottom-end',
    },
  ]
}

/**
 * 领用申请列表页专属业务漫游引导。
 */
export function buildRequisitionListTourSteps(t: TranslateFn): TourStepConfig[] {
  return [
    {
      target: '[data-tour="req-list-search"]',
      title: t('inv.requisition.tour.listSearchTitle'),
      description: t('inv.requisition.tour.listSearchDesc'),
      placement: 'bottom-start',
    },
    {
      target: '[data-tour="req-list-create"]',
      title: t('inv.requisition.tour.listCreateTitle'),
      description: t('inv.requisition.tour.listCreateDesc'),
      placement: 'bottom-start',
    },
    {
      target: '[data-tour="req-list-table"]',
      title: t('inv.requisition.tour.listTableTitle'),
      description: t('inv.requisition.tour.listTableDesc'),
      placement: 'top',
    },
  ]
}
