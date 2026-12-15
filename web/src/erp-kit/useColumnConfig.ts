import { computed, ref, watch } from 'vue'

export interface ColumnDef {
  key: string
  label: string
  /** 所属分组（如 核心 / 价税财务 / 交货执行 / 扩展） */
  group?: string
  /** 默认是否显示，未传时为 true */
  defaultVisible?: boolean
  /** 是否锁定不可隐藏（如物料、数量） */
  locked?: boolean
}

export interface ColumnPreset {
  key: string
  label: string
  /** 选中此预设时显示的列 key 列表；传 '*' 表示全部显示 */
  keys: string[] | '*'
}

/**
 * 明细表 / 列表列显隐筛选与本地持久化 composable。
 */
export function useColumnConfig(storageKey: string, columns: ColumnDef[], presets: ColumnPreset[] = []) {
  const defaultKeys = columns
    .filter((c) => c.locked || c.defaultVisible !== false)
    .map((c) => c.key)

  const lockedKeys = new Set(columns.filter((c) => c.locked).map((c) => c.key))
  const validKeySet = new Set(columns.map((c) => c.key))
  // 当前列结构快照：用于识别「上次保存后新增的列」，保证新列不被历史本地配置永久隐藏。
  const columnKeys = columns.map((c) => c.key)
  const schema = columnKeys.join(',')

  function loadSaved(): string[] {
    if (!storageKey || typeof window === 'undefined') return [...defaultKeys]
    try {
      const raw = window.localStorage.getItem(`erp_col_cfg:${storageKey}`)
      if (!raw) return [...defaultKeys]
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
        return [...defaultKeys]
      }
      const merged = new Set<string>(lockedKeys)
      for (const k of savedKeys) {
        if (validKeySet.has(k)) merged.add(k)
      }
      // 旧版配置只有 key 数组，无法区分「用户主动隐藏」与「新增列未保存」，
      // 因此对旧版按默认可见性补齐；新版按列结构快照只补真正新增的列。
      for (const col of columns) {
        if (col.locked || merged.has(col.key)) continue
        const isNewColumn = savedSchemaKeys ? !savedSchemaKeys.has(col.key) : col.defaultVisible !== false
        if (isNewColumn && col.defaultVisible !== false) merged.add(col.key)
      }
      return Array.from(merged)
    } catch {
      return [...defaultKeys]
    }
  }

  const visibleKeys = ref<string[]>(loadSaved())

  watch(
    visibleKeys,
    (vals) => {
      if (!storageKey || typeof window === 'undefined') return
      try {
        window.localStorage.setItem(
          `erp_col_cfg:${storageKey}`,
          JSON.stringify({ keys: vals, schema }),
        )
      } catch {
        // ignore quota errors
      }
    },
    { deep: true },
  )

  const visibleSet = computed(() => new Set(visibleKeys.value))

  function isVisible(key: string): boolean {
    if (lockedKeys.has(key)) return true
    return visibleSet.value.has(key)
  }

  function setVisibleKeys(keys: string[]) {
    const merged = new Set<string>(lockedKeys)
    for (const k of keys) {
      if (validKeySet.has(k)) merged.add(k)
    }
    visibleKeys.value = Array.from(merged)
  }

  function applyPreset(presetKey: string) {
    const preset = presets.find((p) => p.key === presetKey)
    if (!preset) return
    if (preset.keys === '*') {
      setVisibleKeys(columns.map((c) => c.key))
    } else {
      setVisibleKeys(preset.keys)
    }
  }

  function resetColumns() {
    visibleKeys.value = [...defaultKeys]
  }

  const hiddenCount = computed(() =>
    columns.filter((c) => !c.locked && !visibleSet.value.has(c.key)).length,
  )

  const activePresetKey = computed(() => {
    for (const p of presets) {
      const target =
        p.keys === '*'
          ? new Set(columns.map((c) => c.key))
          : new Set([...lockedKeys, ...p.keys.filter((k) => validKeySet.has(k))])
      if (target.size === visibleSet.value.size) {
        let same = true
        for (const k of target) {
          if (!visibleSet.value.has(k)) {
            same = false
            break
          }
        }
        if (same) return p.key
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
