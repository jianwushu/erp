<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { uploadFile } from '@/modules/platform/api'
import {
  fetchBgFileBlob,
  getPrintBizSchema,
  getPrintTemplate,
  savePrintTemplateDesign,
  type LabelConfig,
  type PrintBizMeta,
  type PrintTemplateDetail,
} from '@/modules/print/api'
import {
  getHiprint,
  prepareRenderSchema,
  printInBrowser,
  renderPreviewHtml,
} from '@/modules/print/engine/hiprint'
import { buildCalibrationSchema, buildPresetSchema } from '@/modules/print/engine/presets'

const route = useRoute()
const router = useRouter()

const loading = ref(true)
const saving = ref(false)
const template = ref<PrintTemplateDetail | null>(null)
const bizMeta = ref<PrintBizMeta | null>(null)

const canvasEl = ref<HTMLElement | null>(null)
const settingEl = ref<HTMLElement | null>(null)
const bgUploadRef = ref<HTMLInputElement | null>(null)
const imageUploadRef = ref<HTMLInputElement | null>(null)

let hiprintTemplate: any = null
let pendingImageTarget: any = null

const paper = reactive({
  widthMm: 210,
  heightMm: 297,
  orientation: 'portrait' as 'portrait' | 'landscape',
  offsetXMm: 0,
  offsetYMm: 0,
  bgFileId: '' as string,
  bgOpacity: 45,
  showBgInDesigner: true,
})

const labelCfg = reactive<LabelConfig>({
  cols: 1,
  gapXMm: 2,
  gapYMm: 2,
  marginLeftMm: 0,
  marginTopMm: 0,
})

const bgObjectUrl = ref('')
const zoom = ref(1)
const previewVisible = ref(false)
const previewHtml = ref('')
const previewShowBg = ref(false)

const paperPresets = [
  { label: 'A4 (210×297mm)', w: 210, h: 297 },
  { label: 'A5 横向 (210×148mm)', w: 210, h: 148 },
  { label: '针打二等分 (241×140mm)', w: 241, h: 140 },
  { label: '针打三等分 (241×93mm)', w: 241, h: 93 },
  { label: '热敏标签 (40×30mm)', w: 40, h: 30 },
  { label: '热敏标签 (60×40mm)', w: 60, h: 40 },
  { label: '热敏标签 (80×50mm)', w: 80, h: 50 },
  { label: '面单标签 (100×150mm)', w: 100, h: 150 },
]

const systemFields = [
  { key: '_printTime', label: '打印时间', type: 'text', example: '2026-12-30 11:00:00' },
  { key: '_printUser', label: '打印操作人', type: 'text', example: '管理员' },
  { key: '_printCount', label: '第N次打印', type: 'text', example: '1' },
]

const templateTypeLabel = computed(() => {
  const t = template.value?.templateType
  if (t === 'overlay') return '套打模板'
  if (t === 'label') return '热敏标签'
  return '普通单据'
})

function revokeBgUrl() {
  if (bgObjectUrl.value) {
    URL.revokeObjectURL(bgObjectUrl.value)
    bgObjectUrl.value = ''
  }
}

async function loadBgPreview(fileId?: string) {
  revokeBgUrl()
  if (!fileId) return
  try {
    const blob = await fetchBgFileBlob(fileId)
    bgObjectUrl.value = URL.createObjectURL(blob)
    applyBgOverlayToCanvas()
  } catch {
    // 忽略底图加载失败
  }
}

function applyBgOverlayToCanvas() {
  if (!canvasEl.value) return
  const paperDom = canvasEl.value.querySelector('.hiprint-printPaper') as HTMLElement | null
  if (!paperDom) return
  let bgLayer = paperDom.querySelector('.erp-print-overlay-bg') as HTMLImageElement | null
  if (!paper.bgFileId || !bgObjectUrl.value || !paper.showBgInDesigner) {
    bgLayer?.remove()
    return
  }
  if (!bgLayer) {
    bgLayer = document.createElement('img')
    bgLayer.className = 'erp-print-overlay-bg'
    bgLayer.style.position = 'absolute'
    bgLayer.style.inset = '0'
    bgLayer.style.width = '100%'
    bgLayer.style.height = '100%'
    bgLayer.style.objectFit = 'fill'
    bgLayer.style.pointerEvents = 'none'
    bgLayer.style.zIndex = '0'
    paperDom.prepend(bgLayer)
  }
  bgLayer.src = bgObjectUrl.value
  bgLayer.style.opacity = String((paper.bgOpacity || 45) / 100)
}

function buildDesignerFields(): Array<{ text: string; field: string }> {
  const out: Array<{ text: string; field: string }> = []
  const seen = new Set<string>()
  const push = (field: string, text: string) => {
    if (!field || seen.has(field)) return
    seen.add(field)
    out.push({ field, text })
  }
  for (const f of bizMeta.value?.headerFields || []) {
    push(f.key, `${f.label} (${f.key})`)
  }
  for (const tb of bizMeta.value?.tables || []) {
    push(tb.key, `[明细表] ${tb.label} (${tb.key})`)
  }
  for (const sf of systemFields) {
    push(sf.key, `[系统] ${sf.label} (${sf.key})`)
  }
  return out
}

function handleImageChooseClick(target: any) {
  pendingImageTarget = target
  imageUploadRef.value?.click()
}

function onElementImageSelected(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  const target = pendingImageTarget
  pendingImageTarget = null
  if (!file || !target) return
  if (!file.type.startsWith('image/')) {
    ElMessage.warning('请选择图片格式文件（PNG / JPG / SVG / WEBP）')
    return
  }
  if (file.size > 2 * 1024 * 1024) {
    ElMessage.warning('单张模板图片不能超过 2MB，请压缩后再选择')
    return
  }
  const reader = new FileReader()
  reader.onload = () => {
    const dataUrl = typeof reader.result === 'string' ? reader.result : ''
    if (!dataUrl) {
      ElMessage.error('图片读取失败')
      return
    }
    if (typeof target.refresh === 'function') {
      target.refresh(dataUrl, { auto: true })
    } else if (typeof target.setValue === 'function') {
      target.setValue(dataUrl)
    }
    ElMessage.success('图片已载入画布')
  }
  reader.onerror = () => {
    ElMessage.error('图片读取失败')
  }
  reader.readAsDataURL(file)
}

function mountDesigner(schema: Record<string, any>) {
  if (!canvasEl.value || !settingEl.value) return
  canvasEl.value.innerHTML = ''
  settingEl.value.innerHTML = ''

  const hp = getHiprint()
  hiprintTemplate = new hp.PrintTemplate({
    template: schema,
    settingContainer: settingEl.value,
    paginationContainer: undefined,
    fields: buildDesignerFields(),
    onImageChooseClick: handleImageChooseClick,
    fontList: [
      { title: '微软雅黑', value: 'Microsoft YaHei' },
      { title: '宋体', value: 'SimSun' },
      { title: '黑体', value: 'SimHei' },
      { title: 'Arial', value: 'Arial' },
      { title: '等宽字体', value: 'monospace' },
    ],
  })
  hiprintTemplate.design(canvasEl.value)
  nextTick(() => {
    applyBgOverlayToCanvas()
  })
}

function addTextField(field: { key: string; label: string; type?: string; example?: string }) {
  if (!hiprintTemplate) return
  const panel = hiprintTemplate.getPanel?.(0) || hiprintTemplate.printPanels?.[0]
  if (!panel) return

  const isOverlay = template.value?.templateType === 'overlay'
  const baseOpts: Record<string, any> = {
    left: 20,
    top: 20,
    width: field.type === 'qrcode' ? 56 : 130,
    height: field.type === 'barcode' ? 36 : field.type === 'qrcode' ? 56 : 18,
    field: field.key,
    title: field.label,
    testData: field.example || field.label,
    fontSize: 9.5,
    hideTitle: isOverlay || field.type === 'barcode' || field.type === 'qrcode',
  }
  if (field.type === 'barcode') {
    baseOpts.textType = 'barcode'
    baseOpts.barcodeMode = 'CODE128'
  } else if (field.type === 'qrcode') {
    baseOpts.textType = 'qrcode'
  }
  panel.addPrintText(baseOpts)
}

function addGenericElement(kind: 'text' | 'longText' | 'barcode' | 'qrcode' | 'hline' | 'vline' | 'rect' | 'image') {
  if (!hiprintTemplate) return
  const panel = hiprintTemplate.getPanel?.(0) || hiprintTemplate.printPanels?.[0]
  if (!panel) return
  switch (kind) {
    case 'text':
      panel.addPrintText({ left: 24, top: 24, width: 120, height: 18, title: '静态文本', fontSize: 10 })
      break
    case 'longText':
      panel.addPrintLongText({ left: 24, top: 24, width: 180, height: 42, title: '长文本段落', fontSize: 9.5 })
      break
    case 'barcode':
      panel.addPrintText({
        left: 24, top: 24, width: 140, height: 38,
        title: '条形码', testData: 'CODE128001', textType: 'barcode', barcodeMode: 'CODE128', hideTitle: true,
      })
      break
    case 'qrcode':
      panel.addPrintText({
        left: 24, top: 24, width: 56, height: 56,
        title: '二维码', testData: 'https://erp.example.com', textType: 'qrcode', hideTitle: true,
      })
      break
    case 'hline':
      if (typeof panel.addPrintHline === 'function') {
        panel.addPrintHline({ left: 20, top: 40, width: 180, height: 9 })
      } else {
        appendRawElement({ options: { left: 20, top: 40, width: 180, height: 9 }, printElementType: { title: '横线', type: 'hline' } })
      }
      break
    case 'vline':
      appendRawElement({ options: { left: 40, top: 20, width: 9, height: 80 }, printElementType: { title: '竖线', type: 'vline' } })
      break
    case 'rect':
      appendRawElement({ options: { left: 24, top: 24, width: 100, height: 50, borderWidth: '0.75' }, printElementType: { title: '矩形框', type: 'rect' } })
      break
    case 'image':
      appendRawElement({ options: { left: 24, top: 24, width: 64, height: 64, src: '' }, printElementType: { title: '图片', type: 'image' } })
      break
  }
}

function addTableElement(tableKey: string) {
  const tb = bizMeta.value?.tables?.find((t) => t.key === tableKey)
  if (!tb) return
  const cols = tb.columns.map((c) => ({
    title: c.label,
    field: c.key,
    width: 60,
    align: c.type === 'number' || c.type === 'money' ? 'right' : 'left',
    checked: true,
  }))
  appendRawElement({
    options: {
      left: 20,
      top: 90,
      height: 80,
      width: Math.max(120, Math.round(paper.widthMm * 2.8346) - 40),
      field: tb.key,
      tableHeaderRepeat: 'page',
      tableBorder: 'border',
      tableHeaderCellBorder: 'border',
      tableBodyCellBorder: 'border',
      columns: [cols],
    },
    printElementType: { title: tb.label, type: 'table' },
  })
}

function appendRawElement(el: Record<string, any>) {
  if (!hiprintTemplate) return
  const current = hiprintTemplate.getJson()
  if (current?.panels?.[0]) {
    current.panels[0].printElements = current.panels[0].printElements || []
    current.panels[0].printElements.push(el)
    mountDesigner(current)
  }
}

function applyPaperSize(w: number, h: number) {
  paper.widthMm = w
  paper.heightMm = h
  if (hiprintTemplate) {
    hiprintTemplate.setPaper(w, h)
    nextTick(() => applyBgOverlayToCanvas())
  }
}

function handleZoom(delta: number) {
  const next = Number(Math.min(2, Math.max(0.5, zoom.value + delta)).toFixed(2))
  zoom.value = next
  hiprintTemplate?.zoom?.(next)
}

async function applyPresetLayout() {
  if (!template.value) return
  await ElMessageBox.confirm('一键套用推荐布局将覆盖当前画布内容，是否继续？', '套用预置布局', { type: 'warning' })
  const preset = buildPresetSchema(bizMeta.value, template.value.templateType, paper.widthMm, paper.heightMm)
  mountDesigner(preset)
}

async function clearCanvas() {
  await ElMessageBox.confirm('确定清空当前画布所有元素吗？', '清空画布', { type: 'warning' })
  hiprintTemplate?.clear()
  nextTick(() => applyBgOverlayToCanvas())
}

function triggerBgUpload() {
  bgUploadRef.value?.click()
}

async function onBgFileSelected(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !template.value) return
  try {
    const meta = await uploadFile(file, {
      bizType: 'print_template',
      bizId: template.value.id,
      tag: 'overlay_bg',
    })
    paper.bgFileId = meta.id
    paper.showBgInDesigner = true
    await loadBgPreview(meta.id)
    ElMessage.success('套打底图上传成功（打印时将自动隐藏底图）')
  } catch (err: any) {
    ElMessage.error(err?.message || '底图上传失败')
  }
}

function removeBgFile() {
  paper.bgFileId = ''
  revokeBgUrl()
  applyBgOverlayToCanvas()
}

function openPreview() {
  if (!hiprintTemplate) return
  const rawSchema = hiprintTemplate.getJson()
  const sample = bizMeta.value?.sampleData || {}
  const { schema, dataList } = prepareRenderSchema(rawSchema, {
    totalOffsetXMm: paper.offsetXMm,
    totalOffsetYMm: paper.offsetYMm,
    hideOverlayBg: !previewShowBg.value,
    labelConfig: template.value?.templateType === 'label' ? labelCfg : undefined,
    batchItems: template.value?.templateType === 'label' && labelCfg.cols > 1
      ? Array.from({ length: labelCfg.cols }, () => ({ ...sample }))
      : [sample],
  })
  previewHtml.value = renderPreviewHtml(schema, dataList)
  previewVisible.value = true
}

function printCalibrationPage() {
  const schema = buildCalibrationSchema(paper.widthMm, paper.heightMm)
  const { schema: shifted } = prepareRenderSchema(schema, {
    totalOffsetXMm: paper.offsetXMm,
    totalOffsetYMm: paper.offsetYMm,
  })
  printInBrowser(shifted, [{}], '偏移校准测试页')
}

async function saveDesign() {
  if (!template.value || !hiprintTemplate) return
  saving.value = true
  try {
    const schemaJson = hiprintTemplate.getJson()
    const updated = await savePrintTemplateDesign(template.value.id, {
      paperWidthMm: paper.widthMm,
      paperHeightMm: paper.heightMm,
      orientation: paper.orientation,
      bgFileId: paper.bgFileId || null,
      bgOpacity: paper.bgOpacity,
      offsetXMm: paper.offsetXMm,
      offsetYMm: paper.offsetYMm,
      labelConfig: labelCfg,
      schemaJson,
      version: template.value.version,
    })
    template.value = updated
    ElMessage.success(`设计已保存（v${updated.version}）`)
  } finally {
    saving.value = false
  }
}

onMounted(async () => {
  const id = String(route.query.id || '')
  if (!id) {
    ElMessage.error('缺少模板 ID')
    router.back()
    return
  }
  loading.value = true
  try {
    const detail = await getPrintTemplate(id)
    template.value = detail
    paper.widthMm = Number(detail.paperWidthMm) || 210
    paper.heightMm = Number(detail.paperHeightMm) || 297
    paper.orientation = detail.orientation || 'portrait'
    paper.offsetXMm = Number(detail.offsetXMm) || 0
    paper.offsetYMm = Number(detail.offsetYMm) || 0
    paper.bgFileId = detail.bgFileId || ''
    paper.bgOpacity = detail.bgOpacity ?? 45
    if (detail.labelConfig) {
      Object.assign(labelCfg, detail.labelConfig)
    }

    try {
      bizMeta.value = await getPrintBizSchema(detail.bizType)
    } catch {
      bizMeta.value = null
    }

    loading.value = false
    await nextTick()
    const initialSchema =
      detail.schemaJson && Array.isArray(detail.schemaJson.panels) && detail.schemaJson.panels.length > 0
        ? detail.schemaJson
        : buildPresetSchema(bizMeta.value, detail.templateType, paper.widthMm, paper.heightMm)
    mountDesigner(initialSchema)
    if (paper.bgFileId) {
      await loadBgPreview(paper.bgFileId)
    }
  } catch {
    loading.value = false
  }
})

onBeforeUnmount(() => {
  revokeBgUrl()
})
</script>

<template>
  <div v-loading="loading" class="print-designer flex flex-col h-[calc(100vh-110px)] bg-slate-50 border rounded overflow-hidden">
    <!-- 顶部工具栏 -->
    <div class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 bg-white border-b">
      <div class="flex items-center gap-2">
        <el-button size="small" @click="router.push('/print/templates')">返回</el-button>
        <span class="font-semibold text-sm text-slate-800">{{ template?.name || '打印模板设计器' }}</span>
        <el-tag size="small" type="primary">{{ templateTypeLabel }}</el-tag>
        <el-tag v-if="template" size="small" type="info">v{{ template.version }}</el-tag>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <el-dropdown trigger="click" @command="(p: any) => applyPaperSize(p.w, p.h)">
          <el-button size="small">纸张预设 ({{ paper.widthMm }}×{{ paper.heightMm }}mm)</el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item v-for="p in paperPresets" :key="p.label" :command="p">
                {{ p.label }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button-group size="small">
          <el-button @click="handleZoom(-0.1)">-</el-button>
          <el-button disabled>{{ Math.round(zoom * 100) }}%</el-button>
          <el-button @click="handleZoom(0.1)">+</el-button>
        </el-button-group>

        <el-button size="small" @click="applyPresetLayout">套用推荐布局</el-button>
        <el-button size="small" @click="printCalibrationPage">校准测试页</el-button>
        <el-button size="small" @click="clearCanvas">清空</el-button>
        <el-button size="small" type="success" plain @click="openPreview">预览</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="saveDesign">保存设计</el-button>
      </div>
    </div>

    <!-- 主体三栏 -->
    <div class="flex flex-1 min-h-0 overflow-hidden">
      <!-- 左侧：业务字段与组件库 -->
      <div class="w-60 bg-white border-r overflow-y-auto p-3 flex-shrink-0">
        <div class="text-xs font-semibold text-slate-500 mb-2">通用组件（点击添加）</div>
        <div class="grid grid-cols-2 gap-1.5 mb-4">
          <el-button size="small" @click="addGenericElement('text')">静态文本</el-button>
          <el-button size="small" @click="addGenericElement('longText')">长文本</el-button>
          <el-button size="small" @click="addGenericElement('barcode')">条形码</el-button>
          <el-button size="small" @click="addGenericElement('qrcode')">二维码</el-button>
          <el-button size="small" @click="addGenericElement('hline')">横线</el-button>
          <el-button size="small" @click="addGenericElement('vline')">竖线</el-button>
          <el-button size="small" @click="addGenericElement('rect')">矩形框</el-button>
          <el-button size="small" @click="addGenericElement('image')">图片</el-button>
        </div>

        <template v-if="bizMeta">
          <div class="text-xs font-semibold text-slate-500 mb-2">业务主字段（{{ bizMeta.name }}）</div>
          <div class="flex flex-col gap-1 mb-4">
            <button
              v-for="f in bizMeta.headerFields"
              :key="f.key"
              type="button"
              class="text-left px-2 py-1 text-xs rounded border border-slate-200 hover:border-blue-400 hover:bg-blue-50 flex items-center justify-between"
              @click="addTextField(f)"
            >
              <span class="truncate">{{ f.label }}</span>
              <span class="text-[10px] text-slate-400 ml-1">{{ f.type }}</span>
            </button>
          </div>

          <template v-if="bizMeta.tables && bizMeta.tables.length > 0">
            <div class="text-xs font-semibold text-slate-500 mb-2">动态明细表</div>
            <div class="flex flex-col gap-1.5 mb-4">
              <el-button
                v-for="tb in bizMeta.tables"
                :key="tb.key"
                size="small"
                type="primary"
                plain
                @click="addTableElement(tb.key)"
              >
                + {{ tb.label }}
              </el-button>
            </div>
          </template>
        </template>

        <div class="text-xs font-semibold text-slate-500 mb-2">系统内置变量</div>
        <div class="flex flex-col gap-1">
          <button
            v-for="sf in systemFields"
            :key="sf.key"
            type="button"
            class="text-left px-2 py-1 text-xs rounded border border-dashed border-slate-300 hover:border-blue-400 hover:bg-blue-50"
            @click="addTextField(sf)"
          >
            {{ sf.label }}
          </button>
        </div>
      </div>

      <!-- 中间：可视化 mm 画布 -->
      <div class="flex-1 overflow-auto p-6 bg-slate-100">
        <div ref="canvasEl" class="hiprint-designer-canvas inline-block bg-white shadow-sm" />
      </div>

      <!-- 右侧：纸张/套打/标签专项配置 + hiprint 元素属性面板 -->
      <div class="w-76 bg-white border-l overflow-y-auto p-3 flex-shrink-0">
        <el-collapse :model-value="['special', 'prop']">
          <el-collapse-item title="纸张、套打与标签配置" name="special">
            <el-form label-width="86px" size="small">
              <el-form-item label="宽 × 高(mm)">
                <div class="flex items-center gap-1">
                  <el-input-number
                    v-model="paper.widthMm"
                    :min="10"
                    :max="1000"
                    :controls="false"
                    style="width: 72px"
                    @change="applyPaperSize(paper.widthMm, paper.heightMm)"
                  />
                  <span>×</span>
                  <el-input-number
                    v-model="paper.heightMm"
                    :min="10"
                    :max="1000"
                    :controls="false"
                    style="width: 72px"
                    @change="applyPaperSize(paper.widthMm, paper.heightMm)"
                  />
                </div>
              </el-form-item>

              <el-form-item label="全局偏移(mm)">
                <div class="flex items-center gap-1">
                  <span class="text-xs text-slate-400">X</span>
                  <el-input-number v-model="paper.offsetXMm" :min="-50" :max="50" :step="0.5" :precision="1" :controls="false" style="width: 58px" />
                  <span class="text-xs text-slate-400">Y</span>
                  <el-input-number v-model="paper.offsetYMm" :min="-50" :max="50" :step="0.5" :precision="1" :controls="false" style="width: 58px" />
                </div>
              </el-form-item>

              <!-- 套打底图配置 -->
              <template v-if="template?.templateType === 'overlay'">
                <el-form-item label="套打底图">
                  <div class="flex items-center gap-1.5">
                    <el-button size="small" @click="triggerBgUpload">上传扫描图</el-button>
                    <el-button v-if="paper.bgFileId" size="small" type="danger" plain @click="removeBgFile">移除</el-button>
                  </div>
                  <input ref="bgUploadRef" type="file" accept="image/*" class="hidden" @change="onBgFileSelected" />
                </el-form-item>
                <el-form-item v-if="paper.bgFileId" label="底图透明度">
                  <el-slider v-model="paper.bgOpacity" :min="10" :max="100" @input="applyBgOverlayToCanvas" />
                </el-form-item>
                <el-form-item v-if="paper.bgFileId" label="设计态显示">
                  <el-switch v-model="paper.showBgInDesigner" @change="applyBgOverlayToCanvas" />
                </el-form-item>
              </template>

              <!-- 标签多排联打配置 -->
              <template v-if="template?.templateType === 'label'">
                <el-form-item label="每排列数">
                  <el-input-number v-model="labelCfg.cols" :min="1" :max="6" />
                </el-form-item>
                <el-form-item label="列间距(mm)">
                  <el-input-number v-model="labelCfg.gapXMm" :min="0" :max="30" :step="0.5" :precision="1" />
                </el-form-item>
                <el-form-item label="左/上边距">
                  <div class="flex items-center gap-1">
                    <el-input-number v-model="labelCfg.marginLeftMm" :min="0" :max="30" :controls="false" style="width: 58px" />
                    <el-input-number v-model="labelCfg.marginTopMm" :min="0" :max="30" :controls="false" style="width: 58px" />
                  </div>
                </el-form-item>
              </template>
            </el-form>
          </el-collapse-item>

          <el-collapse-item title="选中元素属性" name="prop">
            <div ref="settingEl" class="hiprint-setting-panel text-xs" />
          </el-collapse-item>
        </el-collapse>
        <input ref="imageUploadRef" type="file" accept="image/*" class="hidden" @change="onElementImageSelected" />
      </div>
    </div>

    <!-- 预览弹窗 -->
    <el-dialog v-model="previewVisible" title="模板渲染预览（示例数据）" width="80%" top="5vh" destroy-on-close>
      <div class="max-h-[75vh] overflow-auto bg-slate-100 p-4 rounded border">
        <div class="mx-auto w-fit bg-white shadow" v-html="previewHtml" />
      </div>
      <template #footer>
        <el-button @click="previewVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.hiprint-designer-canvas :deep(.hiprint-printPaper) {
  position: relative;
  background-color: #fff;
}
.hiprint-setting-panel :deep(.hiprint-option-items) {
  padding: 0;
}
</style>
