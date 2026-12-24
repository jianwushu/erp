import { computed, toValue, type ComputedRef, type MaybeRefOrGetter } from 'vue'
import { i18n } from '@/kernel/i18n'

export interface ActionLabelItem {
  label: string
  /** 是否包含右侧下拉图标（如「更多 ∨」） */
  hasDropdown?: boolean
  /** 额外图标宽度（px），默认 hasDropdown 时为 20 */
  iconWidth?: number
}

export type ActionLabelInput = string | ActionLabelItem

export interface RowActionLayoutLike {
  primary?: { label: string } | null
  inlineExtra?: { label: string } | null
  more?: ReadonlyArray<{ label: string }>
}

export interface ActionColWidthOptions {
  /** 最小列宽（px），保证表头「操作」完整显示，默认 88 */
  minWidth?: number
  /** 最大列宽（px），默认 260 */
  maxWidth?: number
  /** 按钮间距（px），与 .erp-row-actions gap 一致，默认 10 */
  gap?: number
  /** 单元格左右内边距总和（px），Element Plus 默认 24 */
  cellPadding?: number
  /** 兼容 DPI 缩放的安全余量（px），默认 8 */
  buffer?: number
}

export interface RowActionLayoutWidthOptions extends ActionColWidthOptions {
  /** 固定前置按钮文案，默认 ['详情'] */
  leadingLabels?: ActionLabelInput[]
  /** 下拉按钮文案，默认 '更多' */
  moreLabel?: string
}

const CJK_OR_FULLWIDTH_RE = /[\u2E80-\u9FFF\uF900-\uFAFF\uFF00-\uFFEF]/

function estimateTextWidth(text: string): number {
  let width = 0
  for (const ch of text) {
    width += CJK_OR_FULLWIDTH_RE.test(ch) ? 13.5 : 7.5
  }
  return width
}

/** 计算单行操作按钮组合所需像素宽度（含单元格左右 padding 与安全余量） */
export function measureActionRowWidth(
  items: ReadonlyArray<ActionLabelInput>,
  options: ActionColWidthOptions = {},
): number {
  const gap = options.gap ?? 10
  const cellPadding = options.cellPadding ?? 24
  const buffer = options.buffer ?? 8

  const normalized = items
    .map((item) => (typeof item === 'string' ? { label: item } : item))
    .filter((item) => item.label.length > 0)

  if (normalized.length === 0) {
    return options.minWidth ?? 88
  }

  let contentWidth = 0
  for (const item of normalized) {
    contentWidth += estimateTextWidth(item.label)
    if (item.iconWidth !== undefined) {
      contentWidth += item.iconWidth
    } else if (item.hasDropdown) {
      contentWidth += 20
    }
  }
  contentWidth += (normalized.length - 1) * gap

  return Math.ceil(cellPadding + contentWidth + buffer)
}

/** 根据多行操作按钮文案列表计算当前页操作列宽 */
export function calcActionColWidth(
  rowLabelLists: ReadonlyArray<ReadonlyArray<ActionLabelInput>>,
  options: ActionColWidthOptions = {},
): number {
  const minWidth = options.minWidth ?? 88
  const maxWidth = options.maxWidth ?? 260
  let maxRowWidth = minWidth

  for (const labels of rowLabelLists) {
    const w = measureActionRowWidth(labels, options)
    if (w > maxRowWidth) maxRowWidth = w
  }

  return Math.min(maxWidth, Math.max(minWidth, maxRowWidth))
}

export type RowsSource<T> =
  | MaybeRefOrGetter<ReadonlyArray<T>>
  | { readonly value: ReadonlyArray<T> }

function unwrapRows<T>(rows: RowsSource<T>): ReadonlyArray<T> {
  if (typeof rows === 'function') return rows()
  if (Array.isArray(rows)) return rows
  if (rows && typeof rows === 'object' && 'value' in rows) return rows.value
  return toValue(rows as MaybeRefOrGetter<ReadonlyArray<T>>)
}

/** 响应式操作列宽：传入行数据与每行实际渲染的按钮文案提取函数 */
export function useActionColWidth<T>(
  rows: RowsSource<T>,
  getLabels: (row: T) => ReadonlyArray<ActionLabelInput>,
  options: ActionColWidthOptions = {},
): ComputedRef<number> {
  return computed(() => {
    const list = unwrapRows(rows)
    if (!list || list.length === 0) {
      return options.minWidth ?? 88
    }
    return calcActionColWidth(
      list.map((row) => getLabels(row)),
      options,
    )
  })
}

/** 响应式操作列宽（专用于 { primary, inlineExtra, more } 结构化行操作） */
export function useRowActionColWidth<T>(
  rows: RowsSource<T>,
  getLayout: (row: T) => RowActionLayoutLike,
  options: RowActionLayoutWidthOptions = {},
): ComputedRef<number> {
  return useActionColWidth(
    rows,
    (row) => {
      const leadingLabels = options.leadingLabels ?? [String(i18n.global.t('erpKit.actions.detail'))]
      const moreLabel = options.moreLabel ?? String(i18n.global.t('erpKit.actions.more'))
      const layout = getLayout(row)
      const labels: ActionLabelInput[] = [...leadingLabels]
      if (layout.primary?.label) labels.push(layout.primary.label)
      if (layout.inlineExtra?.label) labels.push(layout.inlineExtra.label)
      if (layout.more && layout.more.length > 0) {
        labels.push({ label: moreLabel, hasDropdown: true })
      }
      return labels
    },
    options,
  )
}
