import type { TourScenario } from '@erp/admin-kit'

export const ERP_TOUR_SCENARIOS: TourScenario[] = [
  {
    id: 'quick-start',
    name: '3 分钟快速上手',
    description: '从零认识驾驶舱、物料建档、采购入库与实时库存',
    steps: [
      {
        id: 'qs-1',
        route: '/dashboard',
        target: '[data-tour="dashboard-kpis"]',
        title: '供应链驾驶舱',
        description: '这里实时汇总您的物料总数、待处理采购/销售订单与低库存预警，一眼掌握经营状态。'
      },
      {
        id: 'qs-2',
        route: '/dashboard',
        target: '[data-tour="topbar-tour-btn"]',
        title: '随时重放操作引导',
        description: '忘记某项业务怎么流转？随时点击顶栏「操作引导」按场景重新演示，绝不迷路。',
        placement: 'bottom'
      },
      {
        id: 'qs-3',
        route: '/scm/master/items',
        target: '[data-tour="item-btn-create"]',
        title: '第一步：建立物料档案',
        description: '点击「新建物料」录入编码、规格、基本单位、批次/序列号追踪模式与参考价格。'
      },
      {
        id: 'qs-4',
        route: '/scm/inv/stocks',
        target: '[data-tour="stock-table"]',
        title: '核心：四维实时库存',
        description: '所有采购入库、销售出库都由库存核心统一记账，清晰区分现有、预留锁定、在途与可用库存。'
      }
    ]
  },
  {
    id: 'purchase-flow',
    name: '采购入库全流程',
    description: '采购订单 → 审核 → 一键下推收货 → 过账入库',
    steps: [
      {
        id: 'pf-1',
        route: '/scm/pur/orders',
        target: '[data-tour="po-flow-steps"]',
        title: '清晰的单据流转导航',
        description: '每张业务单据顶部都有固定流程条，清楚标明「当前位置」与「下一步操作」，告别多层页面迷失。'
      },
      {
        id: 'pf-2',
        route: '/scm/pur/orders',
        target: '[data-tour="po-btn-create"]',
        title: '创建采购订单',
        description: '选择供应商、物料与含税/未税单价，系统自动精确计算税额与价税合计。'
      },
      {
        id: 'pf-3',
        route: '/scm/pur/orders',
        target: '[data-tour="po-status-tabs"]',
        title: '按状态快速筛选并下推收货',
        description: '切换「待审核 / 已审核」标签快速处理审批与一键下推收货单，过账后自动增加库存并重算移动加权均价。'
      },
      {
        id: 'pf-4',
        route: '/scm/inv/ledgers',
        target: '[data-tour="ledger-table"]',
        title: '不可变库存流水追溯',
        description: '每一笔采购入库都会生成永久不可篡改的库存台账记录，保障账实严密一致。'
      }
    ]
  },
  {
    id: 'sales-flow',
    name: '销售锁库与发货流程',
    description: '销售订单 → 审核自动锁库 → 下推出库核销',
    steps: [
      {
        id: 'sf-1',
        route: '/scm/sal/orders',
        target: '[data-tour="so-flow-steps"]',
        title: '销售与锁库闭环',
        description: '销售订单审核通过瞬间会自动锁定仓库可用库存，彻底杜绝多客户并发超卖。'
      },
      {
        id: 'sf-2',
        route: '/scm/sal/orders',
        target: '[data-tour="so-btn-create"]',
        title: '新建销售订单',
        description: '选择客户、发货仓库与物料明细，提交审核后即可一键下推销售出库单并核销锁库。'
      },
      {
        id: 'sf-3',
        route: '/scm/inv/stocks',
        target: '[data-tour="stock-table"]',
        title: '查看锁定与可用量变化',
        description: '订单审核后「预留锁定」增加、「可用库存」减少；出库过账后自动核销锁定并扣减现有库存。'
      }
    ]
  }
]
