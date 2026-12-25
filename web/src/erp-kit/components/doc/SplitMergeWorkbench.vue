<script setup lang="ts">
/**
 * 前台左右双栏「手动拆合单工作台」（SplitMergeWorkbench.vue）
 *
 * 设计理念：
 * - 不依赖后台自动拆合单规则；默认 1 对 1，顶部提供纯前端辅助分组策略按钮，用户可随时手工微调。
 * - 左侧「源单池」实时追踪每条源单行的 已分配量 / 待分配余额，支持同一行拆给多张目标单。
 * - 右侧「目标单预览」支持新建空白单、跨单移动行、按供应商/客户/仓库/物料类型一键重排。
 * - 可选「相同物料且单价/税率一致合并为同一行」；合并行内保留每条源单行及分摊量，支持展开查看、调整分摊量或一键拆开。
 */
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Plus, Delete, ArrowRight, RefreshLeft, Search, ArrowDown, ArrowUp } from '@element-plus/icons-vue'

const { t } = useI18n()

export interface WorkbenchOption {
  id: string
  label: string
}

export interface WorkbenchSourceLine {
  srcId: string
  srcBillNo: string
  srcLineId: string
  lineNo: number
  itemId: string
  itemCode?: string
  itemName: string
  itemType?: string
  itemTypeLabel?: string
  unitId: string
  unitName?: string
  partnerId?: string
  partnerName?: string
  warehouseId?: string
  warehouseName?: string
  remainQty: number
  price?: number
  priceWithTax?: number
  taxRate?: number
  discountRate?: number
  batchNo?: string
  expectedDate?: string
  remark?: string
}

export interface WorkbenchSourceAlloc {
  srcId: string
  srcBillNo: string
  srcLineId: string
  lineNo: number
  qty: number
}

export interface WorkbenchTargetLinePayload {
  itemId: string
  unitId: string
  qty: number
  price: number
  priceWithTax: number
  taxRate: number
  warehouseId?: string
  batchNo?: string
  expectedDate?: string
  remark?: string
  sources: Array<{
    srcId: string
    srcLineId: string
    qty: number
  }>
}

export interface WorkbenchTargetPayload {
  partnerId?: string
  warehouseId?: string
  billDate?: string
  remark?: string
  items: WorkbenchTargetLinePayload[]
}

interface InternalTargetLine {
  uid: string
  itemId: string
  itemCode?: string
  itemName: string
  itemType?: string
  unitId: string
  unitName?: string
  price: number
  priceWithTax: number
  taxRate: number
  discountRate: number
  batchNo: string
  warehouseId?: string
  expectedDate?: string
  remark: string
  sources: WorkbenchSourceAlloc[]
  expanded?: boolean
}

interface InternalTargetCard {
  uid: string
  title: string
  partnerId?: string
  warehouseId?: string
  remark: string
  items: InternalTargetLine[]
}

export type WorkbenchStrategy = 'one_to_one' | 'by_partner' | 'by_warehouse' | 'by_item_type' | 'by_partner_wh'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    title: string
    targetLabel: string
    partnerLabel?: string
    /** 是否要求每张目标单头必须具备单一往来单位（如采订/收料/入库/出库为 true，生产领料为 false） */
    requirePartner?: boolean
    /** 是否允许用户在目标单头手工选供应商/客户（如请购→采订为 true，采订→入库由源单锁定为 false） */
    editablePartner?: boolean
    /** 是否要求目标单头或明细具备仓库 */
    requireWarehouse?: boolean
    /** 是否展示“相同物料合并为同一行”选项（生产领料按 BOM 行通常可关） */
    allowMergeSameItem?: boolean
    partnerOptions?: WorkbenchOption[]
    warehouseOptions?: WorkbenchOption[]
    sourceLines: WorkbenchSourceLine[]
    submitting?: boolean
  }>(),
  {
    partnerLabel: '',
    requirePartner: true,
    editablePartner: false,
    requireWarehouse: false,
    allowMergeSameItem: true,
    partnerOptions: () => [],
    warehouseOptions: () => [],
    submitting: false,
  },
)

const resolvedPartnerLabel = computed(() => props.partnerLabel || t('erpKit.workbench.defaultPartnerLabel'))

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submit', targets: WorkbenchTargetPayload[]): void
}>()

let uidSeq = 1
const nextUid = (prefix: string) => `${prefix}_${uidSeq++}`

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const activeStrategy = ref<WorkbenchStrategy>('one_to_one')
const mergeSameItem = ref(true)
const searchKeyword = ref('')
const onlyUnassigned = ref(false)
const activeCardUid = ref<string>('')
const cards = ref<InternalTargetCard[]>([])
const collapsedSrcDocs = reactive<Record<string, boolean>>({})

const sourceLineMap = computed(() => {
  const map = new Map<string, WorkbenchSourceLine>()
  for (const l of props.sourceLines) {
    map.set(l.srcLineId, l)
  }
  return map
})

/** 按源单分组展示左侧源单池 */
const sourceGroups = computed(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  const groups = new Map<
    string,
    { srcId: string; srcBillNo: string; partnerName: string; multiPartner: boolean; lines: WorkbenchSourceLine[] }
  >()
  for (const l of props.sourceLines) {
    if (kw) {
      const hay = `${l.srcBillNo} ${l.itemCode || ''} ${l.itemName} ${l.partnerName || ''} ${l.warehouseName || ''}`.toLowerCase()
      if (!hay.includes(kw)) continue
    }
    if (onlyUnassigned.value && remainingUnassigned(l.srcLineId) <= 1e-9) continue
    let g = groups.get(l.srcId)
    if (!g) {
      g = { srcId: l.srcId, srcBillNo: l.srcBillNo, partnerName: '', multiPartner: false, lines: [] }
      groups.set(l.srcId, g)
    }
    g.lines.push(l)
  }
  for (const g of groups.values()) {
    const names = new Set(g.lines.map((x) => (x.partnerName || '').trim()).filter(Boolean))
    const hasEmpty = g.lines.some((x) => !(x.partnerName || '').trim())
    // 行级意向供应商（editablePartner）或同单存在多个不同供应商时，不在单头挂单一供应商，由各明细行统一展示
    if (props.editablePartner || names.size > 1 || (names.size === 1 && hasEmpty)) {
      g.partnerName = ''
      g.multiPartner = true
    } else if (names.size === 1) {
      g.partnerName = Array.from(names)[0]
      g.multiPartner = false
    }
  }
  return Array.from(groups.values())
})

/** 实时计算每条源单行已分配给右侧的总量 */
const assignedQtyMap = computed(() => {
  const map = new Map<string, number>()
  for (const card of cards.value) {
    for (const item of card.items) {
      for (const s of item.sources) {
        map.set(s.srcLineId, Number(((map.get(s.srcLineId) || 0) + Number(s.qty || 0)).toFixed(6)))
      }
    }
  }
  return map
})

function assignedQtyOf(srcLineId: string): number {
  return assignedQtyMap.value.get(srcLineId) || 0
}

function remainingUnassigned(srcLineId: string): number {
  const src = sourceLineMap.value.get(srcLineId)
  if (!src) return 0
  return Math.max(0, Number((src.remainQty - assignedQtyOf(srcLineId)).toFixed(6)))
}

function lineMergeKey(line: Pick<InternalTargetLine, 'itemId' | 'unitId' | 'price' | 'priceWithTax' | 'taxRate' | 'discountRate' | 'batchNo'>): string {
  return [
    line.itemId,
    line.unitId,
    Number(line.price || 0).toFixed(6),
    Number(line.priceWithTax || 0).toFixed(6),
    Number(line.taxRate || 0).toFixed(4),
    Number(line.discountRate || 0).toFixed(4),
    (line.batchNo || '').trim(),
  ].join('|')
}

function buildLineFromSource(src: WorkbenchSourceLine, qty: number): InternalTargetLine {
  return {
    uid: nextUid('line'),
    itemId: src.itemId,
    itemCode: src.itemCode,
    itemName: src.itemName,
    itemType: src.itemType,
    unitId: src.unitId,
    unitName: src.unitName,
    price: Number(src.price || 0),
    priceWithTax: Number(src.priceWithTax || 0),
    taxRate: Number(src.taxRate || 0),
    discountRate: Number(src.discountRate || 0),
    batchNo: src.batchNo || '',
    warehouseId: src.warehouseId,
    expectedDate: src.expectedDate,
    remark: src.remark || '',
    sources: [
      {
        srcId: src.srcId,
        srcBillNo: src.srcBillNo,
        srcLineId: src.srcLineId,
        lineNo: src.lineNo,
        qty,
      },
    ],
    expanded: false,
  }
}

function compactCardItems(card: InternalTargetCard) {
  if (!props.allowMergeSameItem || !mergeSameItem.value) return
  const merged = new Map<string, InternalTargetLine>()
  const out: InternalTargetLine[] = []
  for (const item of card.items) {
    const key = lineMergeKey(item)
    const hit = merged.get(key)
    if (!hit) {
      const cloned: InternalTargetLine = {
        ...item,
        sources: item.sources.map((s) => ({ ...s })),
      }
      merged.set(key, cloned)
      out.push(cloned)
    } else {
      for (const s of item.sources) {
        const existingSrc = hit.sources.find((x) => x.srcLineId === s.srcLineId)
        if (existingSrc) {
          existingSrc.qty = Number((existingSrc.qty + s.qty).toFixed(6))
        } else {
          hit.sources.push({ ...s })
        }
      }
    }
  }
  card.items = out
}

function unmergeCardItems(card: InternalTargetCard) {
  const out: InternalTargetLine[] = []
  for (const item of card.items) {
    if (item.sources.length <= 1) {
      out.push(item)
      continue
    }
    for (const s of item.sources) {
      out.push({
        ...item,
        uid: nextUid('line'),
        sources: [{ ...s }],
        expanded: false,
      })
    }
  }
  card.items = out
}

function lineTotalQty(item: InternalTargetLine): number {
  return Number(item.sources.reduce((acc, s) => acc + Number(s.qty || 0), 0).toFixed(6))
}

function cardTotalQty(card: InternalTargetCard): number {
  return Number(card.items.reduce((acc, it) => acc + lineTotalQty(it), 0).toFixed(6))
}

/** 校验单张目标卡片的伙伴/仓库合法性 */
function cardError(card: InternalTargetCard): string {
  if (card.items.length === 0) return t('erpKit.workbench.errEmptyItems')
  if (props.requirePartner) {
    if (!props.editablePartner) {
      const partners = new Set<string>()
      for (const it of card.items) {
        for (const s of it.sources) {
          const src = sourceLineMap.value.get(s.srcLineId)
          if (src?.partnerId) partners.add(src.partnerId)
        }
      }
      if (partners.size > 1) return t('erpKit.workbench.errMixedPartner', { partnerLabel: resolvedPartnerLabel.value })
    } else if (!card.partnerId) {
      return t('erpKit.workbench.errSelectPartner', { partnerLabel: resolvedPartnerLabel.value })
    }
  }
  if (props.requireWarehouse) {
    const missingWh = card.items.some((it) => !it.warehouseId && !card.warehouseId)
    if (missingWh) return t('erpKit.workbench.errSelectWarehouse')
  }
  return ''
}

function groupKeyOf(src: WorkbenchSourceLine, strategy: WorkbenchStrategy): string {
  switch (strategy) {
    case 'one_to_one':
      return `doc:${src.srcId}`
    case 'by_partner':
      return `partner:${src.partnerId || '__unassigned__'}`
    case 'by_warehouse':
      return `wh:${src.warehouseId || '__unassigned__'}`
    case 'by_item_type':
      // 若单头强约束单一伙伴且不可手改，则按「伙伴 + 物料类型」兜底避免非法混伙伴
      if (props.requirePartner && !props.editablePartner) {
        return `p_type:${src.partnerId || '__none__'}|${src.itemType || '__none__'}`
      }
      return `type:${src.itemType || '__unassigned__'}`
    case 'by_partner_wh':
      return `p_wh:${src.partnerId || '__none__'}|${src.warehouseId || '__none__'}`
  }
}

function applyStrategy(strategy: WorkbenchStrategy) {
  activeStrategy.value = strategy
  const buckets = new Map<string, { partnerId?: string; warehouseId?: string; items: InternalTargetLine[] }>()
  for (const src of props.sourceLines) {
    if (src.remainQty <= 1e-9) continue
    const key = groupKeyOf(src, strategy)
    let b = buckets.get(key)
    if (!b) {
      b = { partnerId: src.partnerId || undefined, warehouseId: src.warehouseId || undefined, items: [] }
      buckets.set(key, b)
    }
    if (!b.partnerId && src.partnerId) b.partnerId = src.partnerId
    if (!b.warehouseId && src.warehouseId) b.warehouseId = src.warehouseId
    b.items.push(buildLineFromSource(src, src.remainQty))
  }
  const built: InternalTargetCard[] = []
  let idx = 1
  for (const b of buckets.values()) {
    const card: InternalTargetCard = {
      uid: nextUid('card'),
      title: `${props.targetLabel} #${idx++}`,
      partnerId: b.partnerId,
      warehouseId: b.warehouseId,
      remark: '',
      items: b.items,
    }
    compactCardItems(card)
    built.push(card)
  }
  cards.value = built
  activeCardUid.value = built[0]?.uid || ''
}

function createEmptyCard() {
  const card: InternalTargetCard = {
    uid: nextUid('card'),
    title: `${props.targetLabel} #${cards.value.length + 1}`,
    partnerId: undefined,
    warehouseId: props.warehouseOptions[0]?.id,
    remark: '',
    items: [],
  }
  cards.value.push(card)
  activeCardUid.value = card.uid
}

function removeCard(cardUid: string) {
  cards.value = cards.value.filter((c) => c.uid !== cardUid)
  if (activeCardUid.value === cardUid) {
    activeCardUid.value = cards.value[0]?.uid || ''
  }
}

function addSourceLineToActiveCard(src: WorkbenchSourceLine, customQty?: number) {
  const avail = remainingUnassigned(src.srcLineId)
  if (avail <= 1e-9) {
    ElMessage.warning(t('erpKit.workbench.warnLineFullyAssigned'))
    return
  }
  const qty = customQty && customQty > 0 ? Math.min(customQty, avail) : avail
  if (cards.value.length === 0) {
    createEmptyCard()
  }
  const target = cards.value.find((c) => c.uid === activeCardUid.value) || cards.value[0]
  if (!target.partnerId && src.partnerId) target.partnerId = src.partnerId
  if (!target.warehouseId && src.warehouseId) target.warehouseId = src.warehouseId
  target.items.push(buildLineFromSource(src, qty))
  compactCardItems(target)
}

function addWholeSourceDocToActiveCard(srcId: string) {
  const lines = props.sourceLines.filter((l) => l.srcId === srcId && remainingUnassigned(l.srcLineId) > 1e-9)
  if (lines.length === 0) {
    ElMessage.info(t('erpKit.workbench.infoNoPendingLines'))
    return
  }
  for (const l of lines) {
    addSourceLineToActiveCard(l)
  }
}

function removeLineFromCard(card: InternalTargetCard, lineUid: string) {
  card.items = card.items.filter((x) => x.uid !== lineUid)
}

function moveLineToCard(fromCard: InternalTargetCard, line: InternalTargetLine, toCardUid: string) {
  if (fromCard.uid === toCardUid) return
  const dest = cards.value.find((c) => c.uid === toCardUid)
  if (!dest) return
  fromCard.items = fromCard.items.filter((x) => x.uid !== line.uid)
  dest.items.push({ ...line, sources: line.sources.map((s) => ({ ...s })) })
  compactCardItems(dest)
}

function splitMergedLine(card: InternalTargetCard, line: InternalTargetLine) {
  if (line.sources.length <= 1) return
  const idx = card.items.findIndex((x) => x.uid === line.uid)
  if (idx < 0) return
  const expanded: InternalTargetLine[] = line.sources.map((s) => ({
    ...line,
    uid: nextUid('line'),
    sources: [{ ...s }],
    expanded: false,
  }))
  card.items.splice(idx, 1, ...expanded)
}

function maxAllocForSource(srcLineId: string, currentVal: number): number {
  return Number((currentVal + remainingUnassigned(srcLineId)).toFixed(6))
}

function onToggleMergeSameItem(val: boolean) {
  for (const card of cards.value) {
    if (val) {
      compactCardItems(card)
    } else {
      unmergeCardItems(card)
    }
  }
}

const totalAssignedLines = computed(() =>
  props.sourceLines.filter((l) => assignedQtyOf(l.srcLineId) > 1e-9).length,
)

const validCards = computed(() => cards.value.filter((c) => c.items.length > 0))

const hasAnyCardError = computed(() =>
  validCards.value.some((c) => Boolean(cardError(c))),
)

function handleSubmit() {
  if (validCards.value.length === 0) {
    ElMessage.warning(t('erpKit.workbench.warnAssignAtLeastOne'))
    return
  }
  for (const c of validCards.value) {
    const err = cardError(c)
    if (err) {
      ElMessage.error(`${c.title}：${err}`)
      return
    }
  }
  const payload: WorkbenchTargetPayload[] = validCards.value.map((c) => ({
    partnerId: c.partnerId || undefined,
    warehouseId: c.warehouseId || undefined,
    remark: c.remark.trim() || undefined,
    items: c.items.map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId,
      qty: lineTotalQty(it),
      price: it.price,
      priceWithTax: it.priceWithTax,
      taxRate: it.taxRate,
      warehouseId: it.warehouseId || c.warehouseId || undefined,
      batchNo: it.batchNo || undefined,
      expectedDate: it.expectedDate || undefined,
      remark: it.remark || undefined,
      sources: it.sources
        .filter((s) => Number(s.qty) > 0)
        .map((s) => ({
          srcId: s.srcId,
          srcLineId: s.srcLineId,
          qty: Number(s.qty),
        })),
    })),
  }))
  emit('submit', payload)
}

watch(
  () => [props.modelValue, props.sourceLines] as const,
  ([open]) => {
    if (open) {
      searchKeyword.value = ''
      onlyUnassigned.value = false
      mergeSameItem.value = props.allowMergeSameItem
      applyStrategy('one_to_one')
    }
  },
  { immediate: true },
)
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="title"
    width="92%"
    top="3vh"
    :close-on-click-modal="false"
    destroy-on-close
    class="erp-split-merge-dialog"
  >
    <!-- 顶部纯前端辅助分组工具栏 -->
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="mr-1 text-xs font-medium text-slate-600">{{ t('erpKit.workbench.strategyLabel') }}</span>
        <el-button
          size="small"
          :type="activeStrategy === 'one_to_one' ? 'primary' : 'default'"
          @click="applyStrategy('one_to_one')"
        >
          {{ t('erpKit.workbench.strategyOneToOne') }}
        </el-button>
        <el-button
          v-if="requirePartner"
          size="small"
          :type="activeStrategy === 'by_partner' ? 'primary' : 'default'"
          @click="applyStrategy('by_partner')"
        >
          {{ t('erpKit.workbench.strategyByPartner', { partnerLabel: resolvedPartnerLabel }) }}
        </el-button>
        <el-button
          size="small"
          :type="activeStrategy === 'by_warehouse' ? 'primary' : 'default'"
          @click="applyStrategy('by_warehouse')"
        >
          {{ t('erpKit.workbench.strategyByWarehouse') }}
        </el-button>
        <el-button
          size="small"
          :type="activeStrategy === 'by_item_type' ? 'primary' : 'default'"
          @click="applyStrategy('by_item_type')"
        >
          {{ t('erpKit.workbench.strategyByItemType') }}
        </el-button>
        <el-button
          v-if="requirePartner"
          size="small"
          :type="activeStrategy === 'by_partner_wh' ? 'primary' : 'default'"
          @click="applyStrategy('by_partner_wh')"
        >
          {{ t('erpKit.workbench.strategyByPartnerWh', { partnerLabel: resolvedPartnerLabel }) }}
        </el-button>
        <el-button size="small" :icon="RefreshLeft" @click="applyStrategy('one_to_one')">
          {{ t('erpKit.workbench.reset') }}
        </el-button>
      </div>

      <div class="flex flex-wrap items-center gap-3">
        <el-checkbox
          v-if="allowMergeSameItem"
          v-model="mergeSameItem"
          size="small"
          @change="(v: any) => onToggleMergeSameItem(Boolean(v))"
        >
          {{ t('erpKit.workbench.mergeSameItem') }}
        </el-checkbox>
        <el-button size="small" type="primary" plain :icon="Plus" @click="createEmptyCard">
          {{ t('erpKit.workbench.createEmptyCard', { targetLabel }) }}
        </el-button>
      </div>
    </div>

    <!-- 左右双栏主体 -->
    <div class="grid h-[64vh] grid-cols-12 gap-3">
      <!-- 左栏：源单池 -->
      <div class="col-span-5 flex min-h-0 flex-col rounded-lg border border-slate-200 bg-white">
        <div class="flex items-center justify-between gap-2 border-b border-slate-200 bg-slate-50/70 px-3 py-2">
          <span class="text-xs font-semibold text-slate-700">
            {{ t('erpKit.workbench.sourcePoolTitle', { docs: sourceGroups.length, lines: sourceLines.length }) }}
          </span>
          <div class="flex items-center gap-2">
            <el-input
              v-model="searchKeyword"
              size="small"
              clearable
              :prefix-icon="Search"
              :placeholder="t('erpKit.workbench.searchPlaceholder')"
              class="!w-36"
            />
            <el-checkbox v-model="onlyUnassigned" size="small">{{ t('erpKit.workbench.onlyUnassigned') }}</el-checkbox>
          </div>
        </div>

        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto p-2.5">
          <div v-if="sourceGroups.length === 0" class="py-10 text-center text-xs text-slate-400">
            {{ t('erpKit.workbench.emptySource') }}
          </div>
          <div
            v-for="grp in sourceGroups"
            :key="grp.srcId"
            class="rounded-md border border-slate-200 bg-white"
          >
            <div class="flex items-center justify-between bg-slate-50 px-2.5 py-1.5 text-xs">
              <button
                type="button"
                class="flex items-center gap-1 font-mono font-semibold text-slate-800 hover:text-blue-600"
                @click="collapsedSrcDocs[grp.srcId] = !collapsedSrcDocs[grp.srcId]"
              >
                <el-icon><component :is="collapsedSrcDocs[grp.srcId] ? ArrowDown : ArrowUp" /></el-icon>
                <span>{{ grp.srcBillNo }}</span>
                <span v-if="grp.partnerName" class="ml-1 font-sans font-normal text-slate-500">
                  · {{ grp.partnerName }}
                </span>
              </button>
              <el-button
                link
                type="primary"
                size="small"
                @click="addWholeSourceDocToActiveCard(grp.srcId)"
              >
                {{ t('erpKit.workbench.addWholeDoc') }} <el-icon class="ml-0.5"><ArrowRight /></el-icon>
              </el-button>
            </div>

            <div v-if="!collapsedSrcDocs[grp.srcId]" class="divide-y divide-slate-100">
              <div
                v-for="line in grp.lines"
                :key="line.srcLineId"
                class="flex items-center justify-between gap-2 px-2.5 py-1.5 text-xs hover:bg-blue-50/40"
              >
                <div class="min-w-0 flex-1">
                  <div class="truncate font-medium text-slate-800">
                    <span class="mr-1 font-mono text-[11px] text-slate-400">#{{ line.lineNo }}</span>
                    {{ line.itemName }}
                  </div>
                  <div class="mt-0.5 flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
                    <span v-if="grp.multiPartner">
                      {{ resolvedPartnerLabel }}: {{ line.partnerName || t('erpKit.workbench.unassignedPartner') }}
                    </span>
                    <span v-if="line.warehouseName">{{ t('erpKit.workbench.warehouseShort') }}{{ line.warehouseName }}</span>
                    <span v-if="line.itemTypeLabel">{{ t('erpKit.workbench.itemTypeShort') }}{{ line.itemTypeLabel }}</span>
                    <span v-if="line.priceWithTax || line.price">
                      {{ t('erpKit.workbench.priceShort') }}{{ Number(line.priceWithTax || line.price || 0).toFixed(2) }}
                    </span>
                  </div>
                </div>
                <div class="shrink-0 text-right font-mono text-[11px]">
                  <div class="text-slate-600">{{ t('erpKit.workbench.pushableQty', { qty: line.remainQty }) }}</div>
                  <div :class="remainingUnassigned(line.srcLineId) > 0 ? 'text-amber-600' : 'text-emerald-600'">
                    {{ t('erpKit.workbench.unassignedQty', { qty: remainingUnassigned(line.srcLineId) }) }}
                  </div>
                </div>
                <el-button
                  size="small"
                  link
                  type="primary"
                  :disabled="remainingUnassigned(line.srcLineId) <= 0"
                  :title="t('erpKit.workbench.addToActiveCardTitle', { targetLabel })"
                  @click="addSourceLineToActiveCard(line)"
                >
                  <el-icon><ArrowRight /></el-icon>
                </el-button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 右栏：目标单预览区 -->
      <div class="col-span-7 flex min-h-0 flex-col rounded-lg border border-slate-200 bg-white">
        <div class="flex items-center justify-between border-b border-slate-200 bg-slate-50/70 px-3 py-2">
          <span class="text-xs font-semibold text-slate-700">
            {{ t('erpKit.workbench.targetPreviewTitle', { count: validCards.length, targetLabel }) }}
          </span>
          <span class="text-[11px] text-slate-500">{{ t('erpKit.workbench.targetPreviewHint') }}</span>
        </div>

        <div class="min-h-0 flex-1 space-y-2.5 overflow-y-auto p-2.5">
          <div v-if="cards.length === 0" class="py-12 text-center text-xs text-slate-400">
            {{ t('erpKit.workbench.emptyCardsHint', { targetLabel }) }}
          </div>

          <div
            v-for="card in cards"
            :key="card.uid"
            class="rounded-lg border transition"
            :class="
              activeCardUid === card.uid
                ? 'border-blue-400 ring-1 ring-blue-200'
                : 'border-slate-200 hover:border-slate-300'
            "
            @click="activeCardUid = card.uid"
          >
            <!-- 卡片头部 -->
            <div class="flex flex-wrap items-center justify-between gap-2 rounded-t-lg border-b border-slate-100 bg-slate-50/80 px-3 py-2">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-xs font-semibold text-slate-800">{{ card.title }}</span>
                <el-tag v-if="cardError(card)" type="danger" size="small" effect="plain">
                  {{ cardError(card) }}
                </el-tag>
                <el-tag v-else type="success" size="small" effect="plain">
                  {{ t('erpKit.workbench.cardSummary', { lines: card.items.length, qty: cardTotalQty(card) }) }}
                </el-tag>
              </div>

              <div class="flex flex-wrap items-center gap-2" @click.stop>
                <el-select
                  v-if="requirePartner && editablePartner"
                  v-model="card.partnerId"
                  size="small"
                  filterable
                  clearable
                  :placeholder="t('erpKit.workbench.selectPartnerPlaceholder', { partnerLabel: resolvedPartnerLabel })"
                  class="!w-40"
                >
                  <el-option v-for="p in partnerOptions" :key="p.id" :label="p.label" :value="p.id" />
                </el-select>
                <el-select
                  v-if="warehouseOptions.length > 0"
                  v-model="card.warehouseId"
                  size="small"
                  filterable
                  clearable
                  :placeholder="t('erpKit.workbench.targetWarehousePlaceholder')"
                  class="!w-32"
                >
                  <el-option v-for="w in warehouseOptions" :key="w.id" :label="w.label" :value="w.id" />
                </el-select>
                <el-button link type="danger" size="small" :icon="Delete" @click="removeCard(card.uid)">
                  {{ t('erpKit.workbench.removeCard') }}
                </el-button>
              </div>
            </div>

            <!-- 卡片明细 -->
            <div v-if="card.items.length === 0" class="px-3 py-4 text-center text-xs text-slate-400">
              {{ t('erpKit.workbench.emptyCardItemsHint') }}
            </div>

            <div v-else class="divide-y divide-slate-100">
              <div v-for="item in card.items" :key="item.uid" class="px-3 py-2 text-xs">
                <div class="flex items-center justify-between gap-2">
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-1.5">
                      <span class="truncate font-medium text-slate-800">{{ item.itemName }}</span>
                      <span v-if="item.unitName" class="text-[11px] text-slate-400">({{ item.unitName }})</span>
                      <button
                        v-if="item.sources.length > 1"
                        type="button"
                        class="inline-flex items-center gap-0.5 rounded bg-blue-50 px-1.5 py-0.5 text-[11px] font-medium text-blue-600 hover:bg-blue-100"
                        @click.stop="item.expanded = !item.expanded"
                      >
                        {{ t('erpKit.workbench.mergedFromCount', { count: item.sources.length }) }}
                        <el-icon :size="10"><component :is="item.expanded ? ArrowUp : ArrowDown" /></el-icon>
                      </button>
                      <span v-else class="font-mono text-[11px] text-slate-400">
                        {{ item.sources[0]?.srcBillNo }}#{{ item.sources[0]?.lineNo }}
                      </span>
                    </div>
                  </div>

                  <!-- 数量：单源行直接改量，多源合并行显示汇总量（展开修改各源分摊） -->
                  <div class="flex shrink-0 items-center gap-2" @click.stop>
                    <el-input-number
                      v-if="item.sources.length === 1"
                      v-model="item.sources[0].qty"
                      size="small"
                      :min="0.0001"
                      :max="maxAllocForSource(item.sources[0].srcLineId, item.sources[0].qty)"
                      :precision="4"
                      :controls="false"
                      class="!w-24"
                    />
                    <span
                      v-else
                      class="inline-flex h-6 w-24 items-center justify-end rounded border border-slate-200 bg-slate-50 px-2 font-mono text-xs font-semibold text-slate-700"
                      :title="t('erpKit.workbench.mergedQtyTitle')"
                    >
                      {{ lineTotalQty(item) }}
                    </span>

                    <el-dropdown
                      v-if="cards.length > 1"
                      trigger="click"
                      @command="(toUid: string) => moveLineToCard(card, item, toUid)"
                    >
                      <el-button link type="primary" size="small">{{ t('erpKit.workbench.moveTo') }}</el-button>
                      <template #dropdown>
                        <el-dropdown-menu>
                          <el-dropdown-item
                            v-for="other in cards.filter((x) => x.uid !== card.uid)"
                            :key="other.uid"
                            :command="other.uid"
                          >
                            {{ other.title }}
                          </el-dropdown-item>
                        </el-dropdown-menu>
                      </template>
                    </el-dropdown>

                    <el-button
                      v-if="item.sources.length > 1"
                      link
                      type="warning"
                      size="small"
                      @click="splitMergedLine(card, item)"
                    >
                      {{ t('erpKit.workbench.splitLine') }}
                    </el-button>

                    <el-button
                      link
                      type="danger"
                      size="small"
                      @click="removeLineFromCard(card, item.uid)"
                    >
                      {{ t('erpKit.workbench.removeLine') }}
                    </el-button>
                  </div>
                </div>

                <!-- 合并行溯源展开区：逐条展示源单行并精确调整分摊数量 -->
                <div
                  v-if="item.sources.length > 1 && item.expanded"
                  class="mt-1.5 space-y-1 rounded border border-blue-100 bg-blue-50/40 px-2.5 py-1.5"
                  @click.stop
                >
                  <div
                    v-for="s in item.sources"
                    :key="s.srcLineId"
                    class="flex items-center justify-between gap-2 text-[11px]"
                  >
                    <span class="font-mono text-slate-600">
                      ├─ {{ s.srcBillNo }} #{{ s.lineNo }}
                      <span class="ml-1 font-sans text-slate-400">
                        ({{ t('erpKit.workbench.unassignedBalance', { qty: remainingUnassigned(s.srcLineId) }) }})
                      </span>
                    </span>
                    <el-input-number
                      v-model="s.qty"
                      size="small"
                      :min="0.0001"
                      :max="maxAllocForSource(s.srcLineId, s.qty)"
                      :precision="4"
                      :controls="false"
                      class="!w-24"
                    />
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="flex items-center justify-between">
        <span class="text-xs text-slate-500">
          {{ t('erpKit.workbench.footerSummaryPrefix', { assigned: totalAssignedLines, total: sourceLines.length }) }}
          <b class="mx-1 text-slate-800">{{ validCards.length }}</b>
          {{ t('erpKit.workbench.footerSummarySuffix', { targetLabel }) }}
        </span>
        <div class="flex items-center gap-2">
          <el-button @click="visible = false">{{ t('erpKit.workbench.cancel') }}</el-button>
          <el-button
            type="primary"
            :loading="submitting"
            :disabled="validCards.length === 0 || hasAnyCardError"
            @click="handleSubmit"
          >
            {{ t('erpKit.workbench.confirmGenerate', { count: validCards.length }) }}
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>
