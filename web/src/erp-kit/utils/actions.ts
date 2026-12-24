import { i18n } from '@/kernel/i18n'

const t = (key: string) => String(i18n.global.t(key))

/**
 * ERP 全模块业务生命周期按钮统一文案规范
 */
export const ERP_ACTION_LABELS = {
  get detail() { return t('erpKit.actions.detail') },
  get edit() { return t('erpKit.actions.edit') },
  get submit() { return t('erpKit.actions.submit') },
  get directAudit() { return t('erpKit.actions.directAudit') },
  get postAudit() { return t('erpKit.actions.postAudit') },
  get unaudit() { return t('erpKit.actions.unaudit') },
  get trace() { return t('erpKit.actions.trace') },
  get close() { return t('erpKit.actions.close') },
  get reopen() { return t('erpKit.actions.reopen') },
  get delete() { return t('erpKit.actions.delete') },
}

export function submitResultMessage(docStatus?: string): string {
  return docStatus === 'pending'
    ? t('erpKit.actions.submittedPending')
    : t('erpKit.actions.submittedAutoApproved')
}
