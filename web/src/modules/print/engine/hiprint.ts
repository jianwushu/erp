import 'vue-plugin-hiprint/dist/print-lock.css'
import './hiprint-fix.css'
import { hiprint, defaultElementTypeProvider } from 'vue-plugin-hiprint'
import type { LabelConfig } from '@/modules/print/api'

const MM_TO_PT = 2.8346
const LOCAL_PREF_KEY = 'erp_print_local_prefs_v1'

export interface LocalPrintPref {
  offsetXMm: number
  offsetYMm: number
  printerName: string
}

export interface ClientPrinterInfo {
  name: string
  displayName?: string
  isDefault?: boolean
}

let initialized = false

/**
 * 幂等初始化 hiprint（自动尝试连接本地 electron-hiprint 静默打印服务，未安装则静默忽略）。
 */
export function ensureHiprintInit(host = 'http://localhost:17521'): void {
  if (initialized) return
  initialized = true
  try {
    hiprint.init({
      providers: [new defaultElementTypeProvider()],
      lang: 'cn',
      host,
    })
  } catch {
    // 忽略非关键初始化异常
  }
}

export function getHiprint() {
  ensureHiprintInit()
  return hiprint
}

/**
 * 检测本地 electron-hiprint 静默打印客户端是否在线。
 */
export function isSilentClientConnected(): boolean {
  try {
    ensureHiprintInit()
    return Boolean((hiprint as any).hiwebSocket?.opened)
  } catch {
    return false
  }
}

/**
 * 获取本地静默打印客户端已安装的物理打印机列表。
 */
export function getClientPrinters(): ClientPrinterInfo[] {
  try {
    if (!isSilentClientConnected()) return []
    const list = (hiprint as any).hiwebSocket?.getPrinterList?.() || []
    return Array.isArray(list) ? list : []
  } catch {
    return []
  }
}

/**
 * 读取当前终端针对指定模板的本机物理微调偏移量与默认打印机。
 */
export function loadLocalPrintPref(templateId: string): LocalPrintPref {
  try {
    const raw = localStorage.getItem(LOCAL_PREF_KEY)
    if (!raw) return { offsetXMm: 0, offsetYMm: 0, printerName: '' }
    const map = JSON.parse(raw) as Record<string, LocalPrintPref>
    return map[templateId] || { offsetXMm: 0, offsetYMm: 0, printerName: '' }
  } catch {
    return { offsetXMm: 0, offsetYMm: 0, printerName: '' }
  }
}

export function saveLocalPrintPref(templateId: string, pref: LocalPrintPref): void {
  try {
    const raw = localStorage.getItem(LOCAL_PREF_KEY)
    const map = raw ? (JSON.parse(raw) as Record<string, LocalPrintPref>) : {}
    map[templateId] = pref
    localStorage.setItem(LOCAL_PREF_KEY, JSON.stringify(map))
  } catch {
    // ignore quota error
  }
}

/**
 * 深拷贝模板 JSON 并应用：
 * 1) 模板级 + 本机级总毫米偏移（offsetXMm / offsetYMm）
 * 2) 套打底图清理（打印态强制隐藏底图，避免把扫描底图打到预印纸上）
 * 3) 标签多排联打拼版（当 cols > 1 时将多个元素横向复制拼版）
 */
export function prepareRenderSchema(
  rawSchema: Record<string, any>,
  opts: {
    totalOffsetXMm?: number
    totalOffsetYMm?: number
    hideOverlayBg?: boolean
    labelConfig?: Partial<LabelConfig>
    batchItems?: Record<string, any>[]
  } = {},
): { schema: Record<string, any>; dataList: Record<string, any>[] } {
  const schema = JSON.parse(JSON.stringify(rawSchema || { panels: [] }))
  const dxPt = Number(opts.totalOffsetXMm || 0) * MM_TO_PT
  const dyPt = Number(opts.totalOffsetYMm || 0) * MM_TO_PT
  const items = opts.batchItems || [{}]

  if (!Array.isArray(schema.panels)) {
    return { schema, dataList: items }
  }

  for (const panel of schema.panels) {
    if (opts.hideOverlayBg) {
      delete panel.backgroundImage
      delete panel.bgImage
    }
    if (Array.isArray(panel.printElements)) {
      // 移除设计态专用底图占位元素
      if (opts.hideOverlayBg) {
        panel.printElements = panel.printElements.filter((el: any) => !el?.options?._isOverlayBg)
      }
      if (dxPt !== 0 || dyPt !== 0) {
        for (const el of panel.printElements) {
          if (el?.options) {
            el.options.left = Number((Number(el.options.left || 0) + dxPt).toFixed(2))
            el.options.top = Number((Number(el.options.top || 0) + dyPt).toFixed(2))
          }
        }
      }
    }
  }

  // 标签多排联打（cols > 1）：将 N 列标签拼成单行多列面板，数据按每行 cols 条分组
  const cols = Number(opts.labelConfig?.cols || 1)
  if (cols > 1 && schema.panels.length > 0 && items.length > 0) {
    const basePanel = schema.panels[0]
    const singleW = Number(basePanel.width || 50)
    const gapX = Number(opts.labelConfig?.gapXMm || 2)
    const marginLeft = Number(opts.labelConfig?.marginLeftMm || 0)
    const marginTop = Number(opts.labelConfig?.marginTopMm || 0)
    const baseElements: any[] = Array.isArray(basePanel.printElements) ? basePanel.printElements : []

    const combinedElements: any[] = []
    for (let c = 0; c < cols; c++) {
      const colShiftPt = (marginLeft + c * (singleW + gapX)) * MM_TO_PT
      const topShiftPt = marginTop * MM_TO_PT
      for (const el of baseElements) {
        const cloned = JSON.parse(JSON.stringify(el))
        if (cloned.options) {
          cloned.options.left = Number((Number(cloned.options.left || 0) + colShiftPt).toFixed(2))
          cloned.options.top = Number((Number(cloned.options.top || 0) + topShiftPt).toFixed(2))
          if (cloned.options.field) {
            cloned.options.field = `col${c}_${cloned.options.field}`
          }
        }
        combinedElements.push(cloned)
      }
    }

    basePanel.width = Number((marginLeft + cols * singleW + (cols - 1) * gapX).toFixed(2))
    basePanel.printElements = combinedElements

    const groupedData: Record<string, any>[] = []
    for (let i = 0; i < items.length; i += cols) {
      const rowObj: Record<string, any> = {}
      for (let c = 0; c < cols; c++) {
        const src = items[i + c]
        if (!src) continue
        for (const [k, v] of Object.entries(src)) {
          rowObj[`col${c}_${k}`] = v
        }
      }
      groupedData.push(rowObj)
    }
    return { schema, dataList: groupedData }
  }

  return { schema, dataList: items }
}

/**
 * 渲染预览 HTML 字符串数组（用于弹窗内所见即所得预览）。
 */
export function renderPreviewHtml(
  schema: Record<string, any>,
  dataList: Record<string, any>[],
): string {
  const hp = getHiprint()
  const tpl = new hp.PrintTemplate({ template: schema })
  const $html = tpl.getHtml(dataList.length === 1 ? dataList[0] : dataList)
  if (typeof $html === 'string') return $html
  if ($html && typeof $html.html === 'function') {
    const wrapper = document.createElement('div')
    $html.each?.((_: number, node: HTMLElement) => {
      wrapper.appendChild(node.cloneNode(true))
    })
    return wrapper.innerHTML || $html.html() || ''
  }
  return ''
}

/**
 * 浏览器原生打印（零安装默认模式）。
 */
export function printInBrowser(
  schema: Record<string, any>,
  dataList: Record<string, any>[],
  title = '打印预览',
): void {
  const hp = getHiprint()
  const tpl = new hp.PrintTemplate({ template: schema })
  tpl.print(dataList.length === 1 ? dataList[0] : dataList, {}, { title })
}

/**
 * 通过本地 electron-hiprint 客户端静默直打（支持指定打印机与份数）。
 */
export function printInClient(
  schema: Record<string, any>,
  dataList: Record<string, any>[],
  opts: { printer?: string; copies?: number; title?: string } = {},
): Promise<void> {
  return new Promise((resolve, reject) => {
    if (!isSilentClientConnected()) {
      reject(new Error('未检测到本地静默打印助手（electron-hiprint）'))
      return
    }
    const hp = getHiprint()
    const tpl = new hp.PrintTemplate({ template: schema })
    tpl.print2(dataList.length === 1 ? dataList[0] : dataList, {
      printer: opts.printer || undefined,
      title: opts.title || 'ERP Print Job',
      copies: opts.copies || 1,
    })
    tpl.on?.('printSuccess', () => resolve())
    tpl.on?.('printError', (err: any) => reject(err || new Error('静默打印失败')))
    // 兜底：部分客户端版本不触发事件，1.2 秒后视作已提交队列
    setTimeout(() => resolve(), 1200)
  })
}

/**
 * 导出 PDF 文件。
 */
export async function exportToPdf(
  schema: Record<string, any>,
  dataList: Record<string, any>[],
  filename = 'print-document',
): Promise<void> {
  const hp = getHiprint()
  const tpl = new hp.PrintTemplate({ template: schema })
  await tpl.toPdf(dataList.length === 1 ? dataList[0] : dataList, filename, {
    bgcolor: '#ffffff',
  })
}
