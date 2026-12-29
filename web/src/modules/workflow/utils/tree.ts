import type {
  ApproverConfig,
  ApproverResolverMeta,
  FlowBranch,
  FlowNode,
  NodePresetMeta,
  NodeType,
  RoleOption,
  UserOption,
} from '@/modules/workflow/api'

let seq = 1
export function genId(prefix: string): string {
  seq += 1
  return `${prefix}_${Date.now().toString(36)}_${seq}`
}

export function cloneTree<T>(obj: T): T {
  return JSON.parse(JSON.stringify(obj))
}

export function createDefaultFlow(): FlowNode {
  return {
    id: 'start',
    type: 'start',
    name: '发起申请',
    next: {
      id: genId('approve'),
      type: 'approve',
      name: '直属主管审批',
      approver: { type: 'dept_leader', leaderLevel: 1 },
      multiMode: 'any',
      emptyAction: 'assign_admin',
      rejectStrategy: 'to_start',
    },
  }
}

export function createNodeByType(type: NodeType, preset?: NodePresetMeta): FlowNode {
  if (preset) {
    const bizConfig: Record<string, any> = {}
    for (const f of preset.configSchema || []) {
      if (f.defaultValue !== undefined) bizConfig[f.key] = f.defaultValue
    }
    return {
      id: genId(preset.nodeType === 'service' ? 'svc' : 'approve'),
      type: preset.nodeType === 'service' ? 'service' : 'approve',
      name: preset.name,
      presetKey: preset.key,
      bizConfig,
      approver:
        preset.nodeType === 'service'
          ? undefined
          : { type: 'dept_leader', leaderLevel: 1 },
      multiMode: 'any',
      emptyAction: 'assign_admin',
      rejectStrategy: 'to_start',
      next: null,
    }
  }
  switch (type) {
    case 'approve':
      return {
        id: genId('approve'),
        type: 'approve',
        name: '审批节点',
        approver: { type: 'dept_leader', leaderLevel: 1 },
        multiMode: 'any',
        emptyAction: 'assign_admin',
        rejectStrategy: 'to_start',
        next: null,
      }
    case 'cc':
      return {
        id: genId('cc'),
        type: 'cc',
        name: '抄送节点',
        approver: { type: 'dept_leader', leaderLevel: 1 },
        next: null,
      }
    case 'service':
      return {
        id: genId('svc'),
        type: 'service',
        name: '自动业务节点',
        presetKey: '',
        bizConfig: {},
        next: null,
      }
    case 'condition':
      return {
        id: genId('cond'),
        type: 'condition',
        name: '条件分支',
        branches: [
          {
            id: genId('br'),
            name: '条件 1',
            priority: 1,
            condition: { logic: 'and', rules: [] },
            next: null,
          },
          {
            id: genId('br'),
            name: '默认分支',
            isDefault: true,
            next: null,
          },
        ],
        next: null,
      }
    case 'parallel':
      return {
        id: genId('para'),
        type: 'parallel',
        name: '并行分支',
        branches: [
          { id: genId('pbr'), name: '并行分支 1', next: createNodeByType('approve') },
          { id: genId('pbr'), name: '并行分支 2', next: createNodeByType('approve') },
        ],
        next: null,
      }
    default:
      return { id: 'start', type: 'start', name: '发起申请', next: null }
  }
}

/** 在指定节点之后插入新节点（原 next 挂接到新节点之后） */
export function insertAfterNode(root: FlowNode, targetNodeId: string, newNode: FlowNode): FlowNode {
  const tree = cloneTree(root)
  const walk = (n: FlowNode | null | undefined): boolean => {
    for (let cur: FlowNode | null | undefined = n; cur; cur = cur.next) {
      if (cur.id === targetNodeId) {
        newNode.next = cur.next || null
        cur.next = newNode
        return true
      }
      if (cur.branches) {
        for (const br of cur.branches) {
          if (walk(br.next)) return true
        }
      }
    }
    return false
  }
  walk(tree)
  return tree
}

/** 在某个分支头部插入新节点 */
export function insertInBranchHead(root: FlowNode, branchId: string, newNode: FlowNode): FlowNode {
  const tree = cloneTree(root)
  const walk = (n: FlowNode | null | undefined): boolean => {
    for (let cur: FlowNode | null | undefined = n; cur; cur = cur.next) {
      if (cur.branches) {
        for (const br of cur.branches) {
          if (br.id === branchId) {
            newNode.next = br.next || null
            br.next = newNode
            return true
          }
          if (walk(br.next)) return true
        }
      }
    }
    return false
  }
  walk(tree)
  return tree
}

/** 删除指定节点（将其 next 接回父级） */
export function removeNode(root: FlowNode, targetNodeId: string): FlowNode {
  const tree = cloneTree(root)
  const removeFromChain = (head: FlowNode | null | undefined): FlowNode | null => {
    if (!head) return null
    if (head.id === targetNodeId && head.type !== 'start') {
      return head.next || null
    }
    head.next = removeFromChain(head.next)
    if (head.branches) {
      for (const br of head.branches) {
        br.next = removeFromChain(br.next)
      }
    }
    return head
  }
  return removeFromChain(tree) || tree
}

/** 更新指定节点属性（保留其 next 与 branches 结构，除非显式更新） */
export function updateNode(root: FlowNode, updated: FlowNode): FlowNode {
  const tree = cloneTree(root)
  const walk = (n: FlowNode | null | undefined): boolean => {
    for (let cur: FlowNode | null | undefined = n; cur; cur = cur.next) {
      if (cur.id === updated.id) {
        Object.assign(cur, updated)
        return true
      }
      if (cur.branches) {
        for (const br of cur.branches) {
          if (walk(br.next)) return true
        }
      }
    }
    return false
  }
  walk(tree)
  return tree
}

/** 更新指定分支属性（名称、优先级、条件规则） */
export function updateBranch(root: FlowNode, branchId: string, patch: Partial<FlowBranch>): FlowNode {
  const tree = cloneTree(root)
  const walk = (n: FlowNode | null | undefined): boolean => {
    for (let cur: FlowNode | null | undefined = n; cur; cur = cur.next) {
      if (cur.branches) {
        for (const br of cur.branches) {
          if (br.id === branchId) {
            Object.assign(br, patch)
            return true
          }
          if (walk(br.next)) return true
        }
      }
    }
    return false
  }
  walk(tree)
  return tree
}

/** 为条件/并行容器新增一个分支（条件分支插在默认分支之前） */
export function addBranchToContainer(root: FlowNode, containerId: string): FlowNode {
  const tree = cloneTree(root)
  const walk = (n: FlowNode | null | undefined): boolean => {
    for (let cur: FlowNode | null | undefined = n; cur; cur = cur.next) {
      if (cur.id === containerId && cur.branches) {
        if (cur.type === 'condition') {
          const idx = cur.branches.findIndex((b) => b.isDefault)
          const br: FlowBranch = {
            id: genId('br'),
            name: `条件 ${cur.branches.length}`,
            priority: cur.branches.length,
            condition: { logic: 'and', rules: [] },
            next: null,
          }
          if (idx >= 0) cur.branches.splice(idx, 0, br)
          else cur.branches.push(br)
        } else {
          cur.branches.push({
            id: genId('pbr'),
            name: `并行分支 ${cur.branches.length + 1}`,
            next: createNodeByType('approve'),
          })
        }
        return true
      }
      if (cur.branches) {
        for (const br of cur.branches) {
          if (walk(br.next)) return true
        }
      }
    }
    return false
  }
  walk(tree)
  return tree
}

/** 删除分支（若剩余分支不足 2 条则移除容器，同时保留剩余分支内已编排的节点链） */
export function removeBranchFromContainer(root: FlowNode, containerId: string, branchId: string): FlowNode {
  const tree = cloneTree(root)
  const spliceChain = (head: FlowNode | null | undefined, tail: FlowNode | null | undefined): FlowNode | null => {
    if (!head) return tail || null
    let end: FlowNode = head
    while (end.next) end = end.next
    end.next = tail || null
    return head
  }
  const transform = (head: FlowNode | null | undefined): FlowNode | null => {
    if (!head) return null
    if (head.id === containerId && head.branches) {
      const remain = head.branches.filter((b) => b.id !== branchId)
      if (remain.length < 2) {
        const keptHead = remain[0]?.next || null
        return spliceChain(keptHead, head.next)
      }
      head.branches = remain
      return head
    }
    head.next = transform(head.next)
    if (head.branches) {
      for (const br of head.branches) {
        br.next = transform(br.next)
      }
    }
    return head
  }
  return transform(tree) || tree
}

/** 结构化槽位移动：将单个业务节点（approve/cc/service）移动到指定节点之后 */
export function moveNodeAfter(root: FlowNode, dragNodeId: string, targetNodeId: string): FlowNode {
  if (!dragNodeId || !targetNodeId || dragNodeId === targetNodeId) return root
  const moving = findNodeById(root, dragNodeId)
  if (!moving || moving.type === 'start' || moving.type === 'condition' || moving.type === 'parallel') {
    return root
  }
  const detached: FlowNode = { ...cloneTree(moving), next: null }
  const without = removeNode(root, dragNodeId)
  return insertAfterNode(without, targetNodeId, detached)
}

/** 结构化槽位移动：将单个业务节点移动到指定分支头部 */
export function moveNodeToBranchHead(root: FlowNode, dragNodeId: string, targetBranchId: string): FlowNode {
  if (!dragNodeId || !targetBranchId) return root
  const moving = findNodeById(root, dragNodeId)
  if (!moving || moving.type === 'start' || moving.type === 'condition' || moving.type === 'parallel') {
    return root
  }
  const detached: FlowNode = { ...cloneTree(moving), next: null }
  const without = removeNode(root, dragNodeId)
  return insertInBranchHead(without, targetBranchId, detached)
}

export function findNodeById(root: FlowNode | null | undefined, id: string): FlowNode | null {
  if (!root || !id) return null
  for (let cur: FlowNode | null | undefined = root; cur; cur = cur.next) {
    if (cur.id === id) return cur
    if (cur.branches) {
      for (const br of cur.branches) {
        const hit = findNodeById(br.next, id)
        if (hit) return hit
      }
    }
  }
  return null
}

export function findBranchById(root: FlowNode | null | undefined, branchId: string): { container: FlowNode; branch: FlowBranch } | null {
  if (!root || !branchId) return null
  for (let cur: FlowNode | null | undefined = root; cur; cur = cur.next) {
    if (cur.branches) {
      for (const br of cur.branches) {
        if (br.id === branchId) return { container: cur, branch: br }
        const hit = findBranchById(br.next, branchId)
        if (hit) return hit
      }
    }
  }
  return null
}

export function summarizeApprover(
  a: ApproverConfig | undefined,
  users: UserOption[] = [],
  roles: RoleOption[] = [],
  resolvers: ApproverResolverMeta[] = [],
  t?: (key: string, params?: Record<string, any>) => string,
): string {
  const tr = (key: string, fallback: string, params?: Record<string, any>) => (t ? t(key, params) : fallback)
  if (!a || !a.type) return tr('workflow.flow.summaryUnconfigured', '请配置处理人')
  switch (a.type) {
    case 'user': {
      const ids = a.userIds || []
      if (!ids.length) return tr('workflow.flow.summaryUserEmpty', '指定成员（未选择）')
      const names = ids.map((id) => {
        const u = users.find((x) => x.id === id)
        return u ? u.nickname || u.username : id.slice(0, 6)
      })
      return (
        names.slice(0, 3).join('、') +
        (names.length > 3 ? tr('workflow.flow.summaryMoreUsers', ` 等${names.length}人`, { count: names.length }) : '')
      )
    }
    case 'role': {
      const ids = a.roleIds || []
      const codes = a.roleCodes || []
      if (!ids.length && !codes.length) return tr('workflow.flow.summaryRoleEmpty', '指定角色（未选择）')
      const names = ids.length
        ? ids.map((id) => roles.find((r) => r.id === id)?.name || id.slice(0, 6))
        : codes
      return tr('workflow.flow.summaryRolePrefix', `角色：${names.join('、')}`, { names: names.join('、') })
    }
    case 'dept_leader':
      return a.leaderLevel && a.leaderLevel > 1
        ? tr('workflow.flow.summaryDeptLeaderN', `第 ${a.leaderLevel} 级部门主管`, { level: a.leaderLevel })
        : tr('workflow.flow.summaryDeptLeader1', '直属部门主管')
    case 'multi_dept_leader':
      return tr('workflow.flow.summaryMultiDeptLeader', `多级部门主管（从第 ${a.leaderLevel || 1} 级起）`, {
        level: a.leaderLevel || 1,
      })
    case 'form_field':
      return a.formField
        ? tr('workflow.flow.summaryFormField', `表单字段：${a.formField}`, { field: a.formField })
        : tr('workflow.flow.summaryFormFieldEmpty', '表单内人员字段（未选）')
    case 'custom_resolver': {
      if (!a.resolverKey) return tr('workflow.flow.summaryResolverEmpty', '自定义解析器（未选）')
      const r = resolvers.find((x) => x.key === a.resolverKey)
      return tr('workflow.flow.summaryResolverPrefix', `解析器：${r ? r.name : a.resolverKey}`, {
        name: r ? r.name : a.resolverKey,
      })
    }
    case 'initiator_self':
      return tr('workflow.flow.summaryInitiatorSelf', '发起人自选')
    default:
      return a.type
  }
}

/** 前端受限算术公式实时预览计算（最终以服务端 math/big.Rat 精确复算为准） */
export function evalRowFormula(expr: string, row: Record<string, any>): number {
  if (!expr) return 0
  const safe = expr.replace(/[a-zA-Z_][a-zA-Z0-9_]*/g, (ident) => {
    const n = Number(row[ident])
    return Number.isFinite(n) ? String(n) : '0'
  })
  if (!/^[\d\s+\-*/().]+$/.test(safe)) return 0
  try {
    const val = Function(`"use strict"; return (${safe});`)()
    return typeof val === 'number' && Number.isFinite(val) ? val : 0
  } catch {
    return 0
  }
}
