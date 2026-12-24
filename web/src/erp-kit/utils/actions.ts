/**
 * ERP 全模块业务生命周期按钮统一文案规范：
 * - 有审批流单据（支持 submit + audit）：提交审批 / 直审 / 反审核
 * - 无审批流过账类单据（仅支持 audit + unaudit）：审核过账 / 反审核
 * - 通用基础动作：详情 / 编辑 / 单据追溯 / 关闭 / 反关闭 / 删除
 */
export const ERP_ACTION_LABELS = {
  detail: '详情',
  edit: '编辑',
  submit: '提交审批',
  directAudit: '直审',
  postAudit: '审核过账',
  unaudit: '反审核',
  trace: '单据追溯',
  close: '关闭',
  reopen: '反关闭',
  delete: '删除',
} as const

export function submitResultMessage(docStatus?: string): string {
  return docStatus === 'pending'
    ? '已提交审批，等待审批人处理'
    : '当前未配置审批流，已自动审核通过'
}
