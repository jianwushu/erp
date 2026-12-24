import type { GraphEdge, GraphNode, NodeConfig, WorkflowGraph } from '@/modules/workflow/api'

export const NODE_WIDTH = 168
export const NODE_HEIGHT = 64

/**
 * 创建默认的基础流程 DAG：开始 -> 审批节点 -> 结束
 */
export function createDefaultGraph(): WorkflowGraph {
  return autoLayoutGraph({
    nodes: [
      { id: 'start', type: 'start', name: '发起' },
      {
        id: 'approval_1',
        type: 'approval',
        name: '审批节点 1',
        approverType: 'user',
        approverIds: [],
        approveMode: 'any',
        emptyStrategy: 'auto_pass',
      },
      { id: 'end', type: 'end', name: '结束' },
    ],
    edges: [
      { id: 'edge_start_1', from: 'start', to: 'approval_1', priority: 1 },
      { id: 'edge_1_end', from: 'approval_1', to: 'end', priority: 1 },
    ],
  })
}

/**
 * 将 V1 线性节点列表自动转换为 V2 DAG 图结构，兼容旧数据编辑
 */
export function convertV1NodesToGraph(nodes: NodeConfig[] = []): WorkflowGraph {
  if (!nodes || nodes.length === 0) {
    return createDefaultGraph()
  }

  const graphNodes: GraphNode[] = [{ id: 'start', type: 'start', name: '发起' }]
  const graphEdges: GraphEdge[] = []

  let prevId = 'start'
  nodes.forEach((n, idx) => {
    const id = n.key?.trim() || `node_${idx + 1}`
    graphNodes.push({
      id,
      type: 'approval',
      name: n.name || `审批节点 ${idx + 1}`,
      approverType: n.approverType || 'user',
      approverIds: [...(n.approverIds || [])],
      approveMode: n.approveMode || 'any',
      emptyStrategy: n.emptyStrategy || 'auto_pass',
    })
    graphEdges.push({
      id: `edge_${prevId}_${id}`,
      from: prevId,
      to: id,
      priority: 1,
      conditions: (n.conditions || []).map((c) => ({ ...c })),
    })
    prevId = id
  })

  graphNodes.push({ id: 'end', type: 'end', name: '结束' })
  graphEdges.push({
    id: `edge_${prevId}_end`,
    from: prevId,
    to: 'end',
    priority: 1,
  })

  return autoLayoutGraph({ nodes: graphNodes, edges: graphEdges })
}

/**
 * 归一化节点类型，兼容旧种子中的 approve / condition / parallel 写法
 */
export function normalizeNodeType(rawType?: string): GraphNode['type'] {
  switch ((rawType || '').trim()) {
    case 'approve':
    case 'approval':
      return 'approval'
    case 'condition':
    case 'exclusive':
    case 'exclusive_gateway':
      return 'exclusive_gateway'
    case 'parallel':
    case 'parallel_gateway':
      return 'parallel_gateway'
    case 'cc':
      return 'cc'
    case 'end':
      return 'end'
    case 'start':
      return 'start'
    default:
      return 'approval'
  }
}

/**
 * 归一化图数据并深拷贝，兼容旧字段（assigneeType/source/target/condition/op）并避免外部状态被直接污染
 */
export function cloneGraph(graph: WorkflowGraph): WorkflowGraph {
  return {
    nodes: (graph?.nodes || []).map((raw: any) => {
      const { assigneeType, assigneeIds, ...rest } = raw || {}
      const approverType = rest.approverType || assigneeType
      const approverIds = rest.approverIds ?? assigneeIds
      return {
        ...rest,
        type: normalizeNodeType(rest.type),
        ...(approverType !== undefined ? { approverType } : {}),
        ...(Array.isArray(approverIds) ? { approverIds: [...approverIds] } : {}),
        allowRejectTo: rest.allowRejectTo ? [...rest.allowRejectTo] : undefined,
      }
    }),
    edges: (graph?.edges || []).map((raw: any) => {
      const { source, target, condition, ...rest } = raw || {}
      const rawConds: any[] = Array.isArray(rest.conditions)
        ? rest.conditions
        : condition && typeof condition === 'object'
          ? [condition]
          : []
      const conditions = rawConds.map((c: any) => ({
        field: c?.field || '',
        operator: c?.operator || c?.op || 'eq',
        value: c?.value ?? '',
      }))
      return {
        ...rest,
        from: rest.from || source || '',
        to: rest.to || target || '',
        conditions: conditions.length > 0 ? conditions : rest.conditions ? [] : undefined,
        conditionGroup: rest.conditionGroup ? JSON.parse(JSON.stringify(rest.conditionGroup)) : undefined,
      }
    }),
  }
}

/**
 * 按拓扑层级从左到右自动排版计算节点 (x, y) 坐标
 */
export function autoLayoutGraph(graph: WorkflowGraph): WorkflowGraph {
  const cloned = cloneGraph(graph)
  const nodes = cloned.nodes
  const edges = cloned.edges
  if (nodes.length === 0) return cloned

  const nodeMap = new Map<string, GraphNode>()
  const inDegree = new Map<string, number>()
  const adj = new Map<string, string[]>()

  for (const n of nodes) {
    nodeMap.set(n.id, n)
    inDegree.set(n.id, 0)
    adj.set(n.id, [])
  }

  for (const e of edges) {
    if (nodeMap.has(e.from) && nodeMap.has(e.to)) {
      adj.get(e.from)!.push(e.to)
      inDegree.set(e.to, (inDegree.get(e.to) || 0) + 1)
    }
  }

  // Kahn 拓扑分层（最长路径分层，保证汇聚节点在所有前驱右侧）
  const level = new Map<string, number>()
  const queue: string[] = []
  for (const n of nodes) {
    if ((inDegree.get(n.id) || 0) === 0) {
      level.set(n.id, 0)
      queue.push(n.id)
    }
  }

  const visited = new Set<string>()
  while (queue.length > 0) {
    const curr = queue.shift()!
    visited.add(curr)
    const currLv = level.get(curr) || 0
    for (const next of adj.get(curr) || []) {
      const prevLv = level.get(next) || 0
      if (currLv + 1 > prevLv) {
        level.set(next, currLv + 1)
      }
      const deg = (inDegree.get(next) || 1) - 1
      inDegree.set(next, deg)
      if (deg === 0) {
        queue.push(next)
      }
    }
  }

  // 未被访问到的节点（如有环或孤立节点）兜底分配层级
  let maxLevel = 0
  for (const lv of level.values()) {
    if (lv > maxLevel) maxLevel = lv
  }
  for (const n of nodes) {
    if (!visited.has(n.id)) {
      if (n.type === 'end') {
        level.set(n.id, maxLevel + 1)
      } else {
        level.set(n.id, level.get(n.id) ?? maxLevel)
      }
    }
  }

  // 按层分组
  const layers = new Map<number, GraphNode[]>()
  for (const n of nodes) {
    const lv = level.get(n.id) || 0
    if (!layers.has(lv)) layers.set(lv, [])
    layers.get(lv)!.push(n)
  }

  const startX = 48
  const gapX = 236
  const startY = 48
  const gapY = 108

  // 找出最大单层节点数，用于垂直居中对齐
  let maxRows = 1
  for (const group of layers.values()) {
    if (group.length > maxRows) maxRows = group.length
  }
  const totalHeight = (maxRows - 1) * gapY + NODE_HEIGHT

  const sortedLevels = Array.from(layers.keys()).sort((a, b) => a - b)
  for (const lv of sortedLevels) {
    const group = layers.get(lv)!
    const groupHeight = (group.length - 1) * gapY + NODE_HEIGHT
    const offsetY = startY + Math.max(0, (totalHeight - groupHeight) / 2)
    group.forEach((node, idx) => {
      node.x = Math.round(startX + lv * gapX)
      node.y = Math.round(offsetY + idx * gapY)
    })
  }

  return cloned
}

/**
 * 若节点缺少坐标，则自动排版补全坐标
 */
export function ensureGraphLayout(graph: WorkflowGraph): WorkflowGraph {
  const needsLayout = (graph.nodes || []).some((n) => typeof n.x !== 'number' || typeof n.y !== 'number')
  return needsLayout ? autoLayoutGraph(graph) : cloneGraph(graph)
}

/**
 * 解析流程定义的流程图（优先 V2 DAG，兼容回退 V1 线性节点列表）
 */
export function resolveDefinitionGraph(row?: { graph?: WorkflowGraph; nodes?: NodeConfig[] }): WorkflowGraph {
  if (!row) return createDefaultGraph()
  if (row.graph && row.graph.nodes && row.graph.nodes.length > 0) {
    return ensureGraphLayout(row.graph)
  }
  return convertV1NodesToGraph(row.nodes || [])
}
