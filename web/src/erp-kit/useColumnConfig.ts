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

  function loadSaved(): string[] {
    if (!storageKey || typeof window === 'undefined') return [...defaultKeys]
    try {
      const raw = window.localStorage.getItem(`erp_col_cfg:${storageKey}`)
      if (!raw) return [...defaultKeys]
      const parsed = JSON.parse(raw)
      if (!Array.isArray(parsed)) return [...defaultKeys]
      const merged = new Set<string>(lockedKeys)
      for (const k of parsed) {
        if (typeof k === 'string' && validKeySet.has(k)) merged.add(k)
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
        window.localStorage.setItem(`erp_col_cfg:${storageKey}`, JSON.stringify(vals))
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
