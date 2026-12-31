<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import {
  fetchPrintRenderData,
  listPrintOptions,
  recordPrintLogs,
  type PrintMode,
  type PrintTemplateOption,
  type RenderDataItem,
} from '@/modules/print/api'
import {
  exportToPdf,
  getClientPrinters,
  isSilentClientConnected,
  loadLocalPrintPref,
  prepareRenderSchema,
  printInBrowser,
  printInClient,
  renderPreviewHtml,
  saveLocalPrintPref,
  type ClientPrinterInfo,
} from '@/modules/print/engine/hiprint'
import { buildCalibrationSchema } from '@/modules/print/engine/presets'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    bizType: string
    ids: string[]
    title?: string
    params?: Record<string, any>
    editableLineRemark?: boolean
  }>(),
  {
    title: '打印预览',
    editableLineRemark: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'printed'): void
}>()

const router = useRouter()
const canManageTemplate = computed(() => hasPerm('print:template:list'))

function goConfigureTemplate() {
  visible.value = false
  void router.push({ path: '/print/templates', query: props.bizType ? { bizType: props.bizType } : undefined })
}

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const loading = ref(false)
const printing = ref(false)
const templates = ref<PrintTemplateOption[]>([])
const selectedTemplateId = ref('')
const items = ref<RenderDataItem[]>([])

const clientOnline = ref(false)
const clientPrinters = ref<ClientPrinterInfo[]>([])

const localPref = reactive({
  offsetXMm: 0,
  offsetYMm: 0,
  printerName: '',
})

const copies = ref(1)

// 预览界面手动编辑明细备注与对账汇总（仅在 editableLineRemark=true 时启用）
const editPanelTab = ref<'lines' | 'summary'>('lines')
const globalRemark = ref('')
const lineRemarks = reactive<Record<number, string>>({})
const summaryEdits = reactive({
  summaryRemarkShipment: '',
  summaryRemarkReturn: '',
  summaryRemarkConfirm: '',
  summaryRemarkInvoiced: '',
  summaryRemarkReceived: '',
  summaryRemarkPayable: '',
})

const editableLines = computed<Record<string, any>[]>(() => {
  if (!props.editableLineRemark) return []
  const first = items.value[0]?.data?.items
  return Array.isArray(first) ? first : []
})

const isStatementBiz = computed(() => props.bizType === 'sal.statement')

function applyGlobalRemarkToAll() {
  const val = globalRemark.value.trim()
  editableLines.value.forEach((_, idx) => {
    lineRemarks[idx] = val
  })
}

function resetSummaryEdits() {
  summaryEdits.summaryRemarkShipment = ''
  summaryEdits.summaryRemarkReturn = ''
  summaryEdits.summaryRemarkConfirm = ''
  summaryEdits.summaryRemarkInvoiced = ''
  summaryEdits.summaryRemarkReceived = ''
  summaryEdits.summaryRemarkPayable = ''
}

// 热敏标签拆标参数
const labelSplit = reactive({
  enabled: false,
  totalQty: 1,
  packSize: 1,
  batchNo: '',
})

const currentTemplate = computed(() => templates.value.find((t) => t.id === selectedTemplateId.value) || null)
const isOverlay = computed(() => currentTemplate.value?.templateType === 'overlay')
const isLabel = computed(() => currentTemplate.value?.templateType === 'label')

const repeatedWarning = computed(() => {
  const printed = items.value.filter((it) => it.printCount > 0)
  if (printed.length === 0) return ''
  if (printed.length === 1) {
    const p = printed[0]
    return `单据 ${p.bizNo} 已打印过 ${p.printCount} 次${p.lastPrintedBy ? `（最近：${p.lastPrintedBy} ${p.lastPrintedAt || ''}）` : ''}`
  }
  return `当前选中记录中有 ${printed.length} 条已打印过，请注意避免重复打单`
})

/**
 * 根据标签拆标或份数展开最终渲染数据列表。
 */
const expandedDataList = computed<Record<string, any>[]>(() => {
  const base: Record<string, any>[] = []
  for (const item of items.value) {
    if (isLabel.value && labelSplit.enabled) {
      const total = Math.max(1, Number(labelSplit.totalQty || 1))
      const perPack = Math.max(1, Number(labelSplit.packSize || 1))
      const packCount = Math.ceil(total / perPack)
      for (let i = 1; i <= packCount; i++) {
        const qty = i === packCount ? total - perPack * (packCount - 1) : perPack
        const d = { ...item.data }
        if (labelSplit.batchNo) d.batchNo = labelSplit.batchNo
        d.packQty = String(qty)
        d.packSeq = `${i}/${packCount}`
        if (d.itemCode) {
          d.qrPayload = JSON.stringify({
            code: d.itemCode,
            batch: d.batchNo || '',
            qty,
            seq: d.packSeq,
          })
        }
        base.push(d)
      }
    } else {
      const repeat = isLabel.value ? Math.max(1, copies.value) : 1
      for (let c = 0; c < repeat; c++) {
        const d = { ...item.data }
        if (isLabel.value && labelSplit.batchNo) d.batchNo = labelSplit.batchNo
        if (props.editableLineRemark) {
          d.remark = globalRemark.value.trim()
          if (Array.isArray(d.items)) {
            d.items = d.items.map((row: Record<string, any>, idx: number) => ({
              ...row,
              remark: (lineRemarks[idx] ?? '').trim(),
            }))
          }
          if (isStatementBiz.value) {
            d.summaryRemarkShipment = summaryEdits.summaryRemarkShipment.trim()
            d.summaryRemarkReturn = summaryEdits.summaryRemarkReturn.trim()
            d.summaryRemarkConfirm = summaryEdits.summaryRemarkConfirm.trim()
            d.summaryRemarkInvoiced = summaryEdits.summaryRemarkInvoiced.trim()
            d.summaryRemarkReceived = summaryEdits.summaryRemarkReceived.trim()
            d.summaryRemarkPayable = summaryEdits.summaryRemarkPayable.trim()
          }
        }
        base.push(d)
      }
    }
  }
  return base
})

const previewHtml = computed(() => {
  const tpl = currentTemplate.value
  if (!tpl || expandedDataList.value.length === 0) return ''
  const { schema, dataList } = prepareRenderSchema(tpl.schemaJson, {
    totalOffsetXMm: Number(tpl.offsetXMm || 0) + Number(localPref.offsetXMm || 0),
    totalOffsetYMm: Number(tpl.offsetYMm || 0) + Number(localPref.offsetYMm || 0),
    hideOverlayBg: true,
    labelConfig: tpl.templateType === 'label' ? tpl.labelConfig : undefined,
    batchItems: expandedDataList.value,
  })
  return renderPreviewHtml(schema, dataList)
})

function refreshClientStatus() {
  clientOnline.value = isSilentClientConnected()
  clientPrinters.value = clientOnline.value ? getClientPrinters() : []
}

function loadPrefForTemplate(tplId: string) {
  if (!tplId) return
  const pref = loadLocalPrintPref(tplId)
  localPref.offsetXMm = pref.offsetXMm
  localPref.offsetYMm = pref.offsetYMm
  localPref.printerName = pref.printerName
}

function persistLocalPref() {
  if (!selectedTemplateId.value) return
  saveLocalPrintPref(selectedTemplateId.value, {
    offsetXMm: Number(localPref.offsetXMm || 0),
    offsetYMm: Number(localPref.offsetYMm || 0),
    printerName: localPref.printerName || '',
  })
}

async function initDialog() {
  if (!props.bizType || props.ids.length === 0) return
  loading.value = true
  refreshClientStatus()
  try {
    const [opts, renderResp] = await Promise.all([
      listPrintOptions(props.bizType),
      fetchPrintRenderData({ bizType: props.bizType, ids: props.ids, params: props.params }),
    ])
    templates.value = opts || []
    items.value = renderResp.items || []
    const def = templates.value.find((t) => t.isDefault) || templates.value[0]
    selectedTemplateId.value = def?.id || ''
    if (selectedTemplateId.value) {
      loadPrefForTemplate(selectedTemplateId.value)
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      copies.value = 1
      labelSplit.enabled = false
      editPanelTab.value = 'lines'
      globalRemark.value = ''
      resetSummaryEdits()
      for (const k of Object.keys(lineRemarks)) {
        delete lineRemarks[Number(k)]
      }
      initDialog()
    }
  },
)

watch(selectedTemplateId, (id) => {
  if (id) loadPrefForTemplate(id)
})

function buildPrepared() {
  const tpl = currentTemplate.value
  if (!tpl) return null
  return prepareRenderSchema(tpl.schemaJson, {
    totalOffsetXMm: Number(tpl.offsetXMm || 0) + Number(localPref.offsetXMm || 0),
    totalOffsetYMm: Number(tpl.offsetYMm || 0) + Number(localPref.offsetYMm || 0),
    hideOverlayBg: true,
    labelConfig: tpl.templateType === 'label' ? tpl.labelConfig : undefined,
    batchItems: expandedDataList.value,
  })
}

async function writePrintLog(mode: PrintMode) {
  const tpl = currentTemplate.value
  if (!tpl || items.value.length === 0) return
  try {
    await recordPrintLogs({
      templateId: tpl.id,
      bizType: props.bizType,
      items: items.value.map((i) => ({ bizId: i.bizId, bizNo: i.bizNo })),
      copies: isLabel.value ? expandedDataList.value.length : Math.max(1, copies.value),
      printMode: mode,
      printerName: mode === 'client' ? localPref.printerName : '',
    })
  } catch {
    // 审计日志写入失败不阻塞打印主流程
  }
}

async function handlePrintBrowser() {
  const prepared = buildPrepared()
  if (!prepared) return
  persistLocalPref()
  printing.value = true
  try {
    printInBrowser(prepared.schema, prepared.dataList, currentTemplate.value?.name || props.title)
    await writePrintLog('browser')
    emit('printed')
  } finally {
    printing.value = false
  }
}

async function handlePrintClient() {
  const prepared = buildPrepared()
  if (!prepared) return
  persistLocalPref()
  printing.value = true
  try {
    await printInClient(prepared.schema, prepared.dataList, {
      printer: localPref.printerName || undefined,
      copies: isLabel.value ? 1 : Math.max(1, copies.value),
      title: currentTemplate.value?.name || props.title,
    })
    await writePrintLog('client')
    ElMessage.success('已发送至本地静默打印机')
    emit('printed')
  } catch (err: any) {
    ElMessage.warning(err?.message || '静默打印不可用，请使用浏览器打印')
  } finally {
    printing.value = false
  }
}

async function handleExportPdf() {
  const prepared = buildPrepared()
  if (!prepared) return
  printing.value = true
  try {
    const filename = items.value[0]?.bizNo || currentTemplate.value?.code || 'print'
    await exportToPdf(prepared.schema, prepared.dataList, filename)
    await writePrintLog('pdf')
    emit('printed')
  } finally {
    printing.value = false
  }
}

function handleCalibrationPrint() {
  const tpl = currentTemplate.value
  if (!tpl) return
  const cal = buildCalibrationSchema(Number(tpl.paperWidthMm), Number(tpl.paperHeightMm))
  const { schema } = prepareRenderSchema(cal, {
    totalOffsetXMm: Number(tpl.offsetXMm || 0) + Number(localPref.offsetXMm || 0),
    totalOffsetYMm: Number(tpl.offsetYMm || 0) + Number(localPref.offsetYMm || 0),
  })
  printInBrowser(schema, [{}], '偏移校准测试页')
}
</script>

<template>
  <el-dialog v-model="visible" :title="title" width="84%" top="4vh" destroy-on-close>
    <div v-loading="loading" class="flex flex-col gap-3">
      <!-- 防重复打单提示 -->
      <el-alert v-if="repeatedWarning" :title="repeatedWarning" type="warning" show-icon :closable="false" />

      <el-empty v-if="!loading && templates.length === 0" description="该业务类型尚未配置启用的打印模板，请先前往「打印中心 -> 打印模板」创建">
        <el-button v-if="canManageTemplate" type="primary" size="small" @click="goConfigureTemplate">
          前往配置打印模板
        </el-button>
      </el-empty>

      <template v-else-if="currentTemplate">
        <!-- 顶部控制条 -->
        <div class="flex flex-wrap items-center gap-3 p-3 bg-slate-50 rounded border">
          <div class="flex items-center gap-1.5">
            <span class="text-xs text-slate-600">打印模板</span>
            <el-select v-model="selectedTemplateId" style="width: 220px" size="small">
              <el-option
                v-for="t in templates"
                :key="t.id"
                :label="`${t.name}${t.isDefault ? '（默认）' : ''}`"
                :value="t.id"
              />
            </el-select>
          </div>

          <div class="flex items-center gap-1.5">
            <span class="text-xs text-slate-600">份数</span>
            <el-input-number v-model="copies" :min="1" :max="99" size="small" style="width: 96px" />
          </div>

          <!-- 套打 / 标签本机偏移微调 -->
          <div v-if="isOverlay || isLabel" class="flex items-center gap-1.5">
            <span class="text-xs text-slate-600">本机微调(mm)</span>
            <span class="text-xs text-slate-400">X</span>
            <el-input-number
              v-model="localPref.offsetXMm"
              :min="-30"
              :max="30"
              :step="0.5"
              :precision="1"
              size="small"
              :controls="false"
              style="width: 58px"
              @change="persistLocalPref"
            />
            <span class="text-xs text-slate-400">Y</span>
            <el-input-number
              v-model="localPref.offsetYMm"
              :min="-30"
              :max="30"
              :step="0.5"
              :precision="1"
              size="small"
              :controls="false"
              style="width: 58px"
              @change="persistLocalPref"
            />
            <el-button size="small" link type="primary" @click="handleCalibrationPrint">校准页</el-button>
          </div>

          <!-- 静默打印客户端打印机选择 -->
          <div class="flex items-center gap-1.5 ml-auto">
            <el-tag :type="clientOnline ? 'success' : 'info'" size="small">
              {{ clientOnline ? '静默助手已连接' : '浏览器模式' }}
            </el-tag>
            <el-select
              v-if="clientOnline"
              v-model="localPref.printerName"
              clearable
              placeholder="选择物理打印机"
              size="small"
              style="width: 190px"
              @change="persistLocalPref"
            >
              <el-option
                v-for="p in clientPrinters"
                :key="p.name"
                :label="p.displayName || p.name"
                :value="p.name"
              />
            </el-select>
          </div>
        </div>

        <!-- 标签按数量自动拆标控制条 -->
        <div v-if="isLabel" class="flex flex-wrap items-center gap-3 px-3 py-2 bg-emerald-50/70 rounded border border-emerald-200 text-xs">
          <el-checkbox v-model="labelSplit.enabled" size="small">按数量自动拆箱出标</el-checkbox>
          <template v-if="labelSplit.enabled">
            <div class="flex items-center gap-1">
              <span>总数量</span>
              <el-input-number v-model="labelSplit.totalQty" :min="1" :max="100000" size="small" style="width: 96px" />
            </div>
            <div class="flex items-center gap-1">
              <span>每箱/每标</span>
              <el-input-number v-model="labelSplit.packSize" :min="1" :max="100000" size="small" style="width: 96px" />
            </div>
            <span class="text-emerald-700 font-medium">
              将生成 {{ Math.ceil(Math.max(1, labelSplit.totalQty) / Math.max(1, labelSplit.packSize)) }} 张/条记录
            </span>
          </template>
          <div class="flex items-center gap-1 ml-auto">
            <span>批次号(可选)</span>
            <el-input v-model="labelSplit.batchNo" size="small" placeholder="填入后同步写入二维码" style="width: 160px" />
          </div>
        </div>

        <!-- 预览界面手动填写明细备注与对账汇总 -->
        <div
          v-if="editableLineRemark && (editableLines.length > 0 || isStatementBiz)"
          class="flex flex-col gap-2 px-3 py-2 bg-amber-50/60 rounded border border-amber-200 text-xs"
        >
          <div class="flex flex-wrap items-center gap-2">
            <el-radio-group v-if="isStatementBiz" v-model="editPanelTab" size="small">
              <el-radio-button value="lines">明细备注 ({{ editableLines.length }})</el-radio-button>
              <el-radio-button value="summary">对账汇总备注</el-radio-button>
            </el-radio-group>
            <span v-else class="font-medium text-slate-700">明细备注（手动填写，实时同步至下方预览）</span>

            <div v-if="editPanelTab === 'lines' && editableLines.length > 0" class="flex items-center gap-1.5 ml-auto">
              <el-input
                v-model="globalRemark"
                size="small"
                clearable
                placeholder="统一备注内容（选填）"
                style="width: 220px"
              />
              <el-button size="small" @click="applyGlobalRemarkToAll">填充全部行</el-button>
            </div>
            <span v-else-if="editPanelTab === 'summary'" class="text-slate-500 ml-auto">
              手动填写对账汇总各行备注（选填），实时同步至下方预览
            </span>
          </div>

          <!-- 一、明细逐行备注 -->
          <div
            v-if="editPanelTab === 'lines' && editableLines.length > 0"
            class="max-h-32 overflow-auto grid grid-cols-1 md:grid-cols-2 gap-1.5"
          >
            <div
              v-for="(line, idx) in editableLines"
              :key="idx"
              class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100"
            >
              <span class="text-slate-500 shrink-0">#{{ line.lineNo ?? idx + 1 }}</span>
              <span class="text-slate-700 truncate max-w-[160px]" :title="`${line.orderBillNo || ''} ${line.itemName || ''}`">
                {{ line.itemName || line.orderBillNo || '-' }}
              </span>
              <el-input
                v-model="lineRemarks[idx]"
                size="small"
                clearable
                placeholder="输入该行备注"
                class="flex-1"
              />
            </div>
          </div>

          <!-- 二、对账汇总手动填写 -->
          <div
            v-else-if="editPanelTab === 'summary' && isStatementBiz"
            class="grid grid-cols-1 md:grid-cols-2 gap-1.5"
          >
            <div class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100">
              <span class="text-slate-600 w-36 shrink-0">本期发货含税金额</span>
              <el-input
                v-model="summaryEdits.summaryRemarkShipment"
                size="small"
                clearable
                placeholder="备注（选填）"
                class="flex-1"
              />
            </div>
            <div class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100">
              <span class="text-slate-600 w-36 shrink-0">本期退货/折让（减项）</span>
              <el-input
                v-model="summaryEdits.summaryRemarkReturn"
                size="small"
                clearable
                placeholder="备注（选填）"
                class="flex-1"
              />
            </div>
            <div class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100">
              <span class="text-slate-600 w-36 shrink-0">本期对账确认金额</span>
              <el-input
                v-model="summaryEdits.summaryRemarkConfirm"
                size="small"
                clearable
                placeholder="备注（选填）"
                class="flex-1"
              />
            </div>
            <div class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100">
              <span class="text-slate-600 w-36 shrink-0">本期已开票金额</span>
              <el-input
                v-model="summaryEdits.summaryRemarkInvoiced"
                size="small"
                clearable
                placeholder="备注（选填）"
                class="flex-1"
              />
            </div>
            <div class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100">
              <span class="text-slate-600 w-36 shrink-0">本期已收款金额</span>
              <el-input
                v-model="summaryEdits.summaryRemarkReceived"
                size="small"
                clearable
                placeholder="备注（选填）"
                class="flex-1"
              />
            </div>
            <div class="flex items-center gap-2 bg-white px-2 py-1 rounded border border-amber-100">
              <span class="text-slate-600 w-36 shrink-0">本期尚需支付金额</span>
              <el-input
                v-model="summaryEdits.summaryRemarkPayable"
                size="small"
                clearable
                placeholder="备注（选填）"
                class="flex-1"
              />
            </div>
          </div>
        </div>

        <!-- 所见即所得预览区 -->
        <div class="max-h-[62vh] overflow-auto bg-slate-100 p-4 rounded border">
          <div class="mx-auto w-fit bg-white shadow" v-html="previewHtml" />
        </div>
      </template>
    </div>

    <template #footer>
      <div class="flex items-center justify-between w-full">
        <span class="text-xs text-slate-400">
          共 {{ items.length }} 条业务数据 · 预计输出 {{ expandedDataList.length }} 份/张
        </span>
        <div class="flex items-center gap-2">
          <el-button @click="visible = false">取消</el-button>
          <el-button :disabled="!currentTemplate" :loading="printing" @click="handleExportPdf">导出 PDF</el-button>
          <el-button
            v-if="clientOnline"
            type="success"
            :disabled="!currentTemplate"
            :loading="printing"
            @click="handlePrintClient"
          >
            静默直打
          </el-button>
          <el-button type="primary" :disabled="!currentTemplate" :loading="printing" @click="handlePrintBrowser">
            浏览器打印
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>
