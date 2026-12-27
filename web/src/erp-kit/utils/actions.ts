import { ElMessage, ElMessageBox } from 'element-plus'
import { i18n } from '@/kernel/i18n'
import { withdrawInstance } from '@/modules/workflow/api'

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

export interface CompactableActionItem {
  key: string
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  disabled?: boolean
  tooltip?: string
  danger?: boolean
  divided?: boolean
}

/**
 * 将旧版 { primary, inlineExtra, more } 行操作布局收口为严格 ≤ 2 槽的精简布局：
 * - 列表不再展示重复的「详情」按钮（点击单号直接进详情）；
 * - 低频管理动作（默认 unaudit / change）沉入详情页；
 * - inlineExtra 自动归并入 more，由 TableRowActions 自动控制单按钮平铺或下拉。
 */
export function compactRowActions(
  layout: {
    primary?: CompactableActionItem | null
    inlineExtra?: CompactableActionItem | null
    more?: CompactableActionItem[]
  },
  sinkKeys: string[] = ['unaudit', 'change'],
): { primary: CompactableActionItem | null; more: CompactableActionItem[] } {
  const sink = new Set(sinkKeys)
  const rest: CompactableActionItem[] = []
  if (layout.inlineExtra && !sink.has(layout.inlineExtra.key)) {
    rest.push(layout.inlineExtra)
  }
  for (const item of layout.more || []) {
    if (!sink.has(item.key)) {
      rest.push(item)
    }
  }
  let primary = layout.primary && !sink.has(layout.primary.key) ? layout.primary : null
  if (!primary && rest.length > 0) {
    primary = rest.shift() || null
  }
  return { primary, more: rest }
}

/**
 * 统一撤回审批中单据的工作流实例（供各业务单据列表与详情页复用）。
 * 返回 true 表示已成功撤回，false 表示用户取消或缺少实例 ID。
 */
export async function confirmWithdrawWorkflow(wfInstanceId?: string | null, billNo?: string): Promise<boolean> {
  if (!wfInstanceId) {
    ElMessage.warning('未找到关联的审批实例，无法撤回')
    return false
  }
  try {
    await ElMessageBox.confirm(
      `确认撤回单据 ${billNo || ''} 的审批申请？撤回后单据将退回可编辑状态。`,
      '撤回审批',
      { type: 'warning', confirmButtonText: '确认撤回' },
    )
  } catch {
    return false
  }
  await withdrawInstance(wfInstanceId, '')
  ElMessage.success('已撤回审批')
  return true
}
