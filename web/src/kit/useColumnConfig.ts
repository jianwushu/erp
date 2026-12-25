import { computed, ref, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { hasPerm } from '@/kernel/directives/perm'

/** 字段权限要求：单个权限码或权限码数组（数组表示任一满足即可见）。 */
export type ColumnPerm = string | readonly string[]

export interface ColumnDef {
  key: string
  label: string
  /** 所属分组（如 核心 / 价税财务 / 交货执行 / 扩展） */
  group?: string
  /** 默认是否显示，未传时为 true */
  defaultVisible?: boolean
  /** 是否锁定不可隐藏（如物料、数量） */
  locked?: boolean
  /** 字段权限要求（传数组表示任一满足即可见）；无权时自动从列筛选、预设及表格中隐藏 */
  perm?: ColumnPerm
}

export interface ColumnPreset {
  key: string
  label: string
  /** 选中此预设时显示的列 key 列表；传 '*' 表示全部显示 */
  keys: string[] | '*'
  /** 预设权限要求（可选；未传时也会在过滤掉无权列后若无非锁定列则自动隐藏） */
  perm?: ColumnPerm
}

/**
 * 明细表 / 列表列显隐筛选与本地持久化 composable。
 * - columns / presets 支持传入 computed，语言切换时列标题可响应式更新；
 * - 列/预设支持声明 perm（字段权限），无权列自动从筛选、预设与表格中隐藏。
 */
export function useColumnConfig(
  storageKey: string,
  columnsSource: MaybeRefOrGetter<ColumnDef[]>,
  presetsSource: MaybeRefOrGetter<ColumnPreset[]> = [],
) {
  const rawColumns = computed(() => toValue(columnsSource))
  const rawPresets = computed(() => toValue(presetsSource))

  const checkPerm = (perm?: ColumnPerm): boolean => {
    if (!perm) return true
    if (typeof perm === 'string') return hasPerm(perm)
    if (perm.length === 0) return true
    return perm.some((p) => !p || hasPerm(p))
  }

  const columns = computed<ColumnDef[]>(() => rawColumns.value.filter((c) => checkPerm(c.perm)))
  const authorizedKeySet = computed(() => new Set(columns.value.map((c) => c.key)))
  const authorizedLockedKeys = computed(() => new Set(columns.value.filter((c) => c.locked).map((c) => c.key)))
  const defaultKeys = computed(() =>
    rawColumns.value.filter((c) => c.locked || c.defaultVisible !== false).map((c) => c.key),
  )
  const lockedKeys = computed(() => new Set(rawColumns.value.filter((c) => c.locked).map((c) => c.key)))
  const validKeySet = computed(() => new Set(rawColumns.value.map((c) => c.key)))
  // 当前列结构快照：用于识别「上次保存后新增的列」，保证新列不被历史本地配置永久隐藏。
  const schema = computed(() => rawColumns.value.map((c) => c.key).join(','))

  function resolvePresetKeySet(preset: ColumnPreset): Set<string> {
    if (preset.keys === '*') {
      return new Set(columns.value.map((c) => c.key))
    }
    return new Set([
      ...authorizedLockedKeys.value,
      ...preset.keys.filter((k) => authorizedKeySet.value.has(k)),
    ])
  }

  function isSameKeySet(a: Set<string>, b: Set<string>): boolean {
    if (a.size !== b.size) return false
    for (const k of a) {
      if (!b.has(k)) return false
    }
    return true
  }

  const presets = computed<ColumnPreset[]>(() => {
    const source = rawPresets.value
    if (!source.length) return []
    const allKeySet = authorizedKeySet.value
    const hasStarPreset = source.some((p) => p.keys === '*' && checkPerm(p.perm))

    const filtered: ColumnPreset[] = []
    for (const p of source) {
      if (!checkPerm(p.perm)) continue
      if (p.keys === '*') {
        filtered.push(p)
        continue
      }
      const resolved = resolvePresetKeySet(p)
      // 过滤无权列后若不含任何非锁定列，说明该预设对当前用户无意义，自动隐藏
      const hasUnlocked = Array.from(resolved).some((k) => !authorizedLockedKeys.value.has(k))
      if (!hasUnlocked) continue
      // 若已存在「全部」预设且该预设在当前权限下的可见列与「全部」完全一致，则跳过该冗余预设
      if (hasStarPreset && isSameKeySet(resolved, allKeySet)) continue
      filtered.push({
        ...p,
        keys: Array.from(resolved),
      })
    }

    // 仅剩 1 个预设（例如只剩「全部」）时无需展示预设切换组
    return filtered.length > 1 ? filtered : []
  })

  function loadSaved(): string[] {
    if (!storageKey || typeof window === 'undefined') return [...defaultKeys.value]
    try {
      const raw = window.localStorage.getItem(`ba_col_cfg:${storageKey}`)
      if (!raw) return [...defaultKeys.value]
      const parsed = JSON.parse(raw)
      let savedKeys: string[] = []
      let savedSchemaKeys: Set<string> | null = null
      if (Array.isArray(parsed)) {
        savedKeys = parsed.filter((k): k is string => typeof k === 'string')
      } else if (parsed && Array.isArray(parsed.keys)) {
        savedKeys = parsed.keys.filter((k: unknown): k is string => typeof k === 'string')
        if (typeof parsed.schema === 'string') {
          savedSchemaKeys = new Set(parsed.schema.split(',').filter(Boolean))
        }
      } else {
        return [...defaultKeys.value]
      }
      const merged = new Set<string>(lockedKeys.value)
      for (const k of savedKeys) {
        if (validKeySet.value.has(k)) merged.add(k)
      }
      // 旧版配置只有 key 数组，无法区分「用户主动隐藏」与「新增列未保存」，
      // 因此对旧版按默认可见性补齐；新版按列结构快照只补真正新增的列。
      for (const col of rawColumns.value) {
        if (col.locked || merged.has(col.key)) continue
        const isNewColumn = savedSchemaKeys ? !savedSchemaKeys.has(col.key) : col.defaultVisible !== false
        if (isNewColumn && col.defaultVisible !== false) merged.add(col.key)
      }
      return Array.from(merged)
    } catch {
      return [...defaultKeys.value]
    }
  }

  const visibleKeys = ref<string[]>(loadSaved())

  watch(
    visibleKeys,
    (vals) => {
      if (!storageKey || typeof window === 'undefined') return
      try {
        window.localStorage.setItem(
          `ba_col_cfg:${storageKey}`,
          JSON.stringify({ keys: vals, schema: schema.value }),
        )
      } catch {
        // ignore quota errors
      }
    },
    { deep: true },
  )

  const visibleSet = computed(() => new Set(visibleKeys.value))

  function isVisible(key: string): boolean {
    if (!authorizedKeySet.value.has(key)) return false
    if (lockedKeys.value.has(key)) return true
    return visibleSet.value.has(key)
  }

  function setVisibleKeys(keys: string[]) {
    const merged = new Set<string>(lockedKeys.value)
    // 保留当前用户无权列的原有持久化状态，避免同浏览器切换账号后互相覆盖
    for (const k of visibleKeys.value) {
      if (validKeySet.value.has(k) && !authorizedKeySet.value.has(k)) {
        merged.add(k)
      }
    }
    for (const k of keys) {
      if (authorizedKeySet.value.has(k)) merged.add(k)
    }
    visibleKeys.value = Array.from(merged)
  }

  function applyPreset(presetKey: string) {
    const preset = presets.value.find((p) => p.key === presetKey)
    if (!preset) return
    if (preset.keys === '*') {
      setVisibleKeys(columns.value.map((c) => c.key))
    } else {
      setVisibleKeys(preset.keys)
    }
  }

  function resetColumns() {
    visibleKeys.value = [...defaultKeys.value]
  }

  const hiddenCount = computed(
    () => columns.value.filter((c) => !c.locked && !visibleSet.value.has(c.key)).length,
  )

  const authorizedVisibleSet = computed(
    () => new Set(columns.value.filter((c) => c.locked || visibleSet.value.has(c.key)).map((c) => c.key)),
  )

  const activePresetKey = computed(() => {
    for (const p of presets.value) {
      const target = resolvePresetKeySet(p)
      if (isSameKeySet(target, authorizedVisibleSet.value)) {
        return p.key
      }
    }
    return ''
  })

  return {
    columns,
    presets,
    visibleKeys,
    visibleSet,
    hiddenCount,
    activePresetKey,
    isVisible,
    setVisibleKeys,
    applyPreset,
    resetColumns,
  }
}
