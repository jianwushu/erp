import type { TraceEdge, TraceGraph, TraceNode } from '@/modules/bill/api'

export type TraceViewMode = 'focus' | 'full'

export interface AggregatedEdge {
  id: string
  from: string
  to: string
  /** 占量数量合计（countQty !== false） */
  activeQty: number
  /** 仅追溯数量合计（countQty === false） */
  traceQty: number
  /** 总展示数量（优先占量，否则仅追溯） */
  displayQty: number
  lineCount: number
  /** 是否存在占量流转关系 */
  hasActive: boolean
  /** 是否纯仅追溯（不占量） */
  traceOnly: boolean
  /** 拆单占比（父节点有多个占量下游时有意义） */
  ratioPct: number
  /** 父节点活跃下游总数 */
  parentActiveOutCount: number
  ruleCodes: string[]
  tgtStatus: string
}

export interface MindmapNodeLayout {
  key: string
  node: TraceNode
  depth: number
  x: number
  y: number
  width: number
  height: number
  parentKey: string | null
  /** 该节点在当前子图中的直接树子节点 */
  treeChildKeys: string[]
  /** 折叠时隐藏的后代节点数 */
  hiddenDescendantCount: number
  /** 在“当前主链路”模式下，该节点在完整图中未展示的其他分支节点数 */
  hiddenBranchCount: number
  /** 是否处于当前单据的上下游主路径上 */
  onCenterPath: boolean
  /** 活跃出度（拆单判断） */
  activeOutCount: number
  /** 活跃入度（合单判断） */
  activeInCount: number
  /** 是否已折叠 */
  collapsed: boolean
}

export interface MindmapEdgeLayout {
  id: string
  from: string
  to: string
  edge: AggregatedEdge
  /** 是否是跨分支的合单/DAG连线（非树边） */
  isCrossEdge: boolean
  /** 是否处于当前单据主路径上 */
  onCenterPath: boolean
  /** SVG 路径 d 属性 */
  path: string
  /** 标签位置 */
  labelX: number
  labelY: number
}

export interface MindmapLayoutResult {
  nodes: MindmapNodeLayout[]
  edges: MindmapEdgeLayout[]
  width: number
  height: number
  centerNodeKey: string | null
  /** 中心单据主路径上的所有节点 key */
  centerPathNodeKeys: Set<string>
  /** 完整图的节点总数与边总数 */
  totalNodeCount: number
  totalEdgeCount: number
  /** 当前模式过滤后的可见节点总数（含折叠隐藏） */
  modeNodeCount: number
  /** 含拆单节点数 */
  splitNodeCount: number
  /** 含合单节点数 */
  mergeNodeCount: number
}

// 节点卡片与画布排版常量
export const NODE_WIDTH = 252
export const NODE_HEIGHT = 90
export const COL_GAP = 108
export const ROW_GAP = 22
export const CANVAS_PAD_X = 40
export const CANVAS_PAD_Y = 36

// 业务单据天然阶段权重（用于同层级节点排序）
export const STAGE_WEIGHT: Record<string, number> = {
  plan_demand: 5,
  plan_order: 10,
  sal_opportunity: 12,
  sal_quotation: 15,
  sal_order: 20,
  sal_order_change: 25,
  mfg_order: 30,
  mfg_order_change: 33,
  mfg_pick: 36,
  mfg_return: 38,
  mfg_receipt: 40,
  pur_price_list: 42,
  pur_price_change: 44,
  pur_requisition: 46,
  pur_rfq: 48,
  pur_quote: 50,
  pur_compare: 52,
  pur_order: 55,
  pur_order_change: 58,
  pur_shipment: 60,
  pur_receipt: 62,
  pur_return: 66,
  sal_outbound: 62,
  sal_shipment: 66,
  sal_return: 70,
  fin_ap: 80,
  fin_ar: 80,
}

/**
 * 将同一对 (from, to) 的多条边聚合成单条展示边，避免两节点间重复连线。
 */
export function aggregateEdges(edges: TraceEdge[]): AggregatedEdge[] {
  const map = new Map<
    string,
    {
      from: string
      to: string
      activeQty: number
      traceQty: number
      lineCount: number
      hasActive: boolean
      ruleCodes: Set<string>
      tgtStatus: string
    }
  >()

  for (const e of edges) {
    if (!e.from || !e.to || e.from === e.to) continue
    const id = `${e.from}->${e.to}`
    let acc = map.get(id)
    if (!acc) {
      acc = {
        from: e.from,
        to: e.to,
        activeQty: 0,
        traceQty: 0,
        lineCount: 0,
        hasActive: false,
        ruleCodes: new Set<string>(),
        tgtStatus: e.tgtStatus || '',
      }
      map.set(id, acc)
    }
    const qty = Number(e.qty) || 0
    const isActive = e.countQty !== false
    if (isActive) {
      acc.activeQty += qty
      acc.hasActive = true
    } else {
      acc.traceQty += qty
    }
    acc.lineCount += e.lineCount || 1
    if (e.ruleCode) acc.ruleCodes.add(e.ruleCode)
    if (e.tgtStatus) acc.tgtStatus = e.tgtStatus
  }

  // 计算每个父节点的活跃下游总数量（用于拆单占比）
  const parentActiveTotal = new Map<string, number>()
  const parentActiveOut = new Map<string, number>()
  for (const acc of map.values()) {
    if (acc.hasActive) {
      parentActiveTotal.set(acc.from, (parentActiveTotal.get(acc.from) || 0) + acc.activeQty)
      parentActiveOut.set(acc.from, (parentActiveOut.get(acc.from) || 0) + 1)
    }
  }

  const result: AggregatedEdge[] = []
  for (const [id, acc] of map.entries()) {
    const total = parentActiveTotal.get(acc.from) || 0
    const activeOut = parentActiveOut.get(acc.from) || 0
    const ratioPct =
      acc.hasActive && total > 0 ? Math.round((acc.activeQty / total) * 1000) / 10 : 0
    result.push({
      id,
      from: acc.from,
      to: acc.to,
      activeQty: acc.activeQty,
      traceQty: acc.traceQty,
      displayQty: acc.hasActive ? acc.activeQty : acc.traceQty,
      lineCount: acc.lineCount,
      hasActive: acc.hasActive,
      traceOnly: !acc.hasActive,
      ratioPct,
      parentActiveOutCount: activeOut,
      ruleCodes: Array.from(acc.ruleCodes),
      tgtStatus: acc.tgtStatus,
    })
  }
  return result
}

/**
 * 找出从指定节点出发的所有上游祖先 + 所有下游后代（即经过该节点的完整流转路径）。
 */
export function collectNodePath(
  targetKey: string,
  edges: AggregatedEdge[],
): { nodes: Set<string>; edges: Set<string> } {
  const outAdj = new Map<string, AggregatedEdge[]>()
  const inAdj = new Map<string, AggregatedEdge[]>()
  for (const e of edges) {
    if (!outAdj.has(e.from)) outAdj.set(e.from, [])
    outAdj.get(e.from)!.push(e)
    if (!inAdj.has(e.to)) inAdj.set(e.to, [])
    inAdj.get(e.to)!.push(e)
  }

  const ancestors = new Set<string>([targetKey])
  const upQueue = [targetKey]
  while (upQueue.length > 0) {
    const cur = upQueue.shift()!
    for (const e of inAdj.get(cur) || []) {
      if (!ancestors.has(e.from)) {
        ancestors.add(e.from)
        upQueue.push(e.from)
      }
    }
  }

  const descendants = new Set<string>([targetKey])
  const downQueue = [targetKey]
  while (downQueue.length > 0) {
    const cur = downQueue.shift()!
    for (const e of outAdj.get(cur) || []) {
      if (!descendants.has(e.to)) {
        descendants.add(e.to)
        downQueue.push(e.to)
      }
    }
  }

  const pathNodes = new Set<string>([...ancestors, ...descendants])
  const pathEdges = new Set<string>()
  for (const e of edges) {
    // 上游路径边：两端都在 ancestors 中；下游路径边：两端都在 descendants 中
    if (
      (ancestors.has(e.from) && ancestors.has(e.to)) ||
      (descendants.has(e.from) && descendants.has(e.to))
    ) {
      pathEdges.add(e.id)
    }
  }
  return { nodes: pathNodes, edges: pathEdges }
}

function compareNodes(a: TraceNode, b: TraceNode, centerPathNodes: Set<string>): number {
  // 处于当前主路径的分支优先排在上方，便于视觉聚焦
  const aOnPath = centerPathNodes.has(a.key) ? 0 : 1
  const bOnPath = centerPathNodes.has(b.key) ? 0 : 1
  if (aOnPath !== bOnPath) return aOnPath - bOnPath

  const wa = STAGE_WEIGHT[a.billType] ?? 50
  const wb = STAGE_WEIGHT[b.billType] ?? 50
  if (wa !== wb) return wa - wb

  return (a.billNo || a.key).localeCompare(b.billNo || b.key)
}

/**
 * 计算全景模式下推荐默认折叠的非主路径分支节点（节点较多时避免一屏爆炸）。
 */
export function computeDefaultCollapsedKeys(
  graph: TraceGraph,
  threshold = 8,
): Set<string> {
  const collapsed = new Set<string>()
  if (graph.nodes.length <= threshold) return collapsed

  const allEdges = aggregateEdges(graph.edges)
  const center = graph.nodes.find((n) => n.isCenter)
  if (!center) return collapsed

  const { nodes: centerPath } = collectNodePath(center.key, allEdges)
  const outMap = new Map<string, string[]>()
  for (const e of allEdges) {
    if (!outMap.has(e.from)) outMap.set(e.from, [])
    outMap.get(e.from)!.push(e.to)
  }

  // 对非主路径且有子节点的分支节点，默认折叠以保持全景整洁
  for (const n of graph.nodes) {
    if (!centerPath.has(n.key) && (outMap.get(n.key)?.length || 0) > 0) {
      collapsed.add(n.key)
    }
  }
  return collapsed
}

/**
 * 构建横向脑图（左→右层层递进）布局，严格保证每个单据节点只渲染一次。
 */
export function buildMindmapLayout(
  graph: TraceGraph,
  mode: TraceViewMode,
  collapsedKeys: Set<string>,
): MindmapLayoutResult {
  const allNodes = graph.nodes
  const allAggEdges = aggregateEdges(graph.edges)
  const nodeMap = new Map<string, TraceNode>()
  for (const n of allNodes) nodeMap.set(n.key, n)

  // 过滤两端都存在的有效边
  const validAllEdges = allAggEdges.filter((e) => nodeMap.has(e.from) && nodeMap.has(e.to))

  const centerNode = allNodes.find((n) => n.isCenter) || allNodes[0] || null
  const centerKey = centerNode?.key || null

  const centerPath = centerKey
    ? collectNodePath(centerKey, validAllEdges)
    : { nodes: new Set<string>(), edges: new Set<string>() }

  // 完整图各节点的直接下游集合（用于计算 focus 模式下被隐藏的其他分支数）
  const fullOutMap = new Map<string, Set<string>>()
  const fullActiveOut = new Map<string, number>()
  const fullActiveIn = new Map<string, number>()
  for (const e of validAllEdges) {
    if (!fullOutMap.has(e.from)) fullOutMap.set(e.from, new Set())
    fullOutMap.get(e.from)!.add(e.to)
    if (e.hasActive) {
      fullActiveOut.set(e.from, (fullActiveOut.get(e.from) || 0) + 1)
      fullActiveIn.set(e.to, (fullActiveIn.get(e.to) || 0) + 1)
    }
  }

  // 1. 根据视图模式筛选子图节点与边
  const activeNodeKeys =
    mode === 'focus' && centerKey ? centerPath.nodes : new Set(allNodes.map((n) => n.key))
  const modeNodes = allNodes.filter((n) => activeNodeKeys.has(n.key))
  const modeEdges = validAllEdges.filter(
    (e) => activeNodeKeys.has(e.from) && activeNodeKeys.has(e.to),
  )

  if (modeNodes.length === 0) {
    return {
      nodes: [],
      edges: [],
      width: 0,
      height: 0,
      centerNodeKey: centerKey,
      centerPathNodeKeys: centerPath.nodes,
      totalNodeCount: allNodes.length,
      totalEdgeCount: validAllEdges.length,
      modeNodeCount: 0,
      splitNodeCount: 0,
      mergeNodeCount: 0,
    }
  }

  // 2. 构建邻接表并计算入度，找出脑图根节点
  const outEdgesMap = new Map<string, AggregatedEdge[]>()
  const inCount = new Map<string, number>()
  for (const n of modeNodes) {
    outEdgesMap.set(n.key, [])
    inCount.set(n.key, 0)
  }
  for (const e of modeEdges) {
    outEdgesMap.get(e.from)!.push(e)
    inCount.set(e.to, (inCount.get(e.to) || 0) + 1)
  }

  // 对每个节点的出边按目标节点排序
  for (const [k, list] of outEdgesMap.entries()) {
    list.sort((a, b) => {
      const na = nodeMap.get(a.to)!
      const nb = nodeMap.get(b.to)!
      return compareNodes(na, nb, centerPath.nodes)
    })
    outEdgesMap.set(k, list)
  }

  let roots = modeNodes
    .filter((n) => (inCount.get(n.key) || 0) === 0)
    .sort((a, b) => compareNodes(a, b, centerPath.nodes))

  // 兜底：若存在环导致没有入度为 0 的根，选权重最小或中心节点
  if (roots.length === 0) {
    const sorted = [...modeNodes].sort((a, b) => compareNodes(a, b, centerPath.nodes))
    roots = [sorted[0]!]
  }

  // 3. 将 DAG 转化为无重复节点的生成森林（每个节点仅归属一个主父节点）
  const parentOf = new Map<string, string | null>()
  const treeChildren = new Map<string, string[]>()
  const depthOf = new Map<string, number>()
  const visited = new Set<string>()
  const treeEdgeIds = new Set<string>()

  const bfsQueue: string[] = []
  for (const r of roots) {
    visited.add(r.key)
    parentOf.set(r.key, null)
    depthOf.set(r.key, 0)
    treeChildren.set(r.key, [])
    bfsQueue.push(r.key)
  }

  // BFS 保证节点尽量挂载在最短/最早的上游父节点下，且每个节点只访问一次
  while (bfsQueue.length > 0) {
    const cur = bfsQueue.shift()!
    const curDepth = depthOf.get(cur) || 0
    for (const e of outEdgesMap.get(cur) || []) {
      if (!visited.has(e.to)) {
        visited.add(e.to)
        parentOf.set(e.to, cur)
        depthOf.set(e.to, curDepth + 1)
        treeChildren.set(e.to, [])
        treeChildren.get(cur)!.push(e.to)
        treeEdgeIds.add(e.id)
        bfsQueue.push(e.to)
      }
    }
  }

  // 处理孤立或环路中未被 BFS 覆盖的残余节点
  for (const n of modeNodes) {
    if (!visited.has(n.key)) {
      visited.add(n.key)
      parentOf.set(n.key, null)
      depthOf.set(n.key, 0)
      treeChildren.set(n.key, [])
      roots.push(n)
    }
  }

  // 若存在跨层合单边 (u -> v) 且 depth(v) <= depth(u)，将 v 及其子树推至 depth(u)+1，保证流向一律从左到右
  const maxIter = modeNodes.length
  for (let iter = 0; iter < maxIter; iter++) {
    let changed = false
    for (const e of modeEdges) {
      const du = depthOf.get(e.from) ?? 0
      const dv = depthOf.get(e.to) ?? 0
      if (dv <= du && du + 1 < modeNodes.length) {
        depthOf.set(e.to, du + 1)
        changed = true
      }
    }
    if (!changed) break
  }

  // 计算每个节点的后代总数（用于折叠时显示 +N）
  const descendantCountMap = new Map<string, number>()
  function countDescendants(key: string): number {
    if (descendantCountMap.has(key)) return descendantCountMap.get(key)!
    let total = 0
    for (const ch of treeChildren.get(key) || []) {
      total += 1 + countDescendants(ch)
    }
    descendantCountMap.set(key, total)
    return total
  }
  for (const r of roots) countDescendants(r.key)

  // 4. 递归计算可见子树的纵向高度与坐标（左→右脑图排版）
  const visibleKeys = new Set<string>()
  const subtreeHeight = new Map<string, number>()

  function measure(key: string): number {
    visibleKeys.add(key)
    const isCollapsed = collapsedKeys.has(key)
    const children = isCollapsed ? [] : treeChildren.get(key) || []
    if (children.length === 0) {
      subtreeHeight.set(key, NODE_HEIGHT)
      return NODE_HEIGHT
    }
    let totalH = 0
    for (let i = 0; i < children.length; i++) {
      if (i > 0) totalH += ROW_GAP
      totalH += measure(children[i]!)
    }
    const h = Math.max(NODE_HEIGHT, totalH)
    subtreeHeight.set(key, h)
    return h
  }

  for (const r of roots) measure(r.key)

  const layoutNodes: MindmapNodeLayout[] = []
  const posMap = new Map<string, { x: number; y: number }>()

  function assignPosition(key: string, topY: number) {
    const depth = depthOf.get(key) || 0
    const x = CANVAS_PAD_X + depth * (NODE_WIDTH + COL_GAP)
    const mySubtreeH = subtreeHeight.get(key) || NODE_HEIGHT
    const isCollapsed = collapsedKeys.has(key)
    const children = isCollapsed ? [] : treeChildren.get(key) || []

    let y = topY + (mySubtreeH - NODE_HEIGHT) / 2
    if (children.length > 0) {
      let curY = topY
      const childCenters: number[] = []
      for (const ch of children) {
        const chH = subtreeHeight.get(ch) || NODE_HEIGHT
        assignPosition(ch, curY)
        const chPos = posMap.get(ch)!
        childCenters.push(chPos.y + NODE_HEIGHT / 2)
        curY += chH + ROW_GAP
      }
      // 父节点对齐首尾子节点中点，脑图视觉最平衡
      const midCenter = (childCenters[0]! + childCenters[childCenters.length - 1]!) / 2
      y = midCenter - NODE_HEIGHT / 2
    }

    posMap.set(key, { x, y })

    // 在 focus 模式下，统计该节点在完整图中还有多少未展示的直接下游分支
    let hiddenBranchCount = 0
    if (mode === 'focus') {
      const fullOuts = fullOutMap.get(key)
      if (fullOuts) {
        for (const outKey of fullOuts) {
          if (!activeNodeKeys.has(outKey)) hiddenBranchCount++
        }
      }
    }

    layoutNodes.push({
      key,
      node: nodeMap.get(key)!,
      depth,
      x,
      y,
      width: NODE_WIDTH,
      height: NODE_HEIGHT,
      parentKey: parentOf.get(key) ?? null,
      treeChildKeys: treeChildren.get(key) || [],
      hiddenDescendantCount: isCollapsed ? descendantCountMap.get(key) || 0 : 0,
      hiddenBranchCount,
      onCenterPath: centerPath.nodes.has(key),
      activeOutCount: fullActiveOut.get(key) || 0,
      activeInCount: fullActiveIn.get(key) || 0,
      collapsed: isCollapsed,
    })
  }

  let rootCursorY = CANVAS_PAD_Y
  for (let i = 0; i < roots.length; i++) {
    if (i > 0) rootCursorY += ROW_GAP * 2
    const r = roots[i]!
    assignPosition(r.key, rootCursorY)
    rootCursorY += subtreeHeight.get(r.key) || NODE_HEIGHT
  }

  // 5. 生成平滑三次贝塞尔连线与边标签坐标
  const layoutEdges: MindmapEdgeLayout[] = []
  for (const e of modeEdges) {
    if (!visibleKeys.has(e.from) || !visibleKeys.has(e.to)) continue
    const p1 = posMap.get(e.from)
    const p2 = posMap.get(e.to)
    if (!p1 || !p2) continue

    const isCrossEdge = !treeEdgeIds.has(e.id)
    const x1 = p1.x + NODE_WIDTH
    const y1 = p1.y + NODE_HEIGHT / 2
    const x2 = p2.x
    const y2 = p2.y + NODE_HEIGHT / 2
    const dx = Math.max(48, (x2 - x1) * 0.5)

    // 树边使用标准水平入出三次贝塞尔曲线；跨分支合单边增加轻微曲率方便辨识
    const c1x = x1 + dx
    const c1y = y1
    const c2x = x2 - dx
    const c2y = y2
    const path = `M ${x1} ${y1} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${x2} ${y2}`

    // 三次贝塞尔曲线在 t=0.55 处的精确点（略偏向目标节点，避开父节点展开圆钮）
    const t = isCrossEdge ? 0.42 : 0.56
    const mt = 1 - t
    const labelX =
      mt * mt * mt * x1 +
      3 * mt * mt * t * c1x +
      3 * mt * t * t * c2x +
      t * t * t * x2
    const labelY =
      mt * mt * mt * y1 +
      3 * mt * mt * t * c1y +
      3 * mt * t * t * c2y +
      t * t * t * y2

    layoutEdges.push({
      id: e.id,
      from: e.from,
      to: e.to,
      edge: e,
      isCrossEdge,
      onCenterPath: centerPath.edges.has(e.id),
      path,
      labelX,
      labelY,
    })
  }

  let maxRight = 0
  let maxBottom = 0
  for (const n of layoutNodes) {
    if (n.x + n.width > maxRight) maxRight = n.x + n.width
    if (n.y + n.height > maxBottom) maxBottom = n.y + n.height
  }

  const splitNodeCount = allNodes.filter((n) => (fullActiveOut.get(n.key) || 0) > 1).length
  const mergeNodeCount = allNodes.filter((n) => (fullActiveIn.get(n.key) || 0) > 1).length

  return {
    nodes: layoutNodes,
    edges: layoutEdges,
    width: Math.max(480, maxRight + CANVAS_PAD_X + 24),
    height: Math.max(220, maxBottom + CANVAS_PAD_Y),
    centerNodeKey: centerKey,
    centerPathNodeKeys: centerPath.nodes,
    totalNodeCount: allNodes.length,
    totalEdgeCount: validAllEdges.length,
    modeNodeCount: modeNodes.length,
    splitNodeCount,
    mergeNodeCount,
  }
}
