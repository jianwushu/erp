<script setup lang="ts">
/**
 * 列表表格行操作列统一组件（严格 ≤ 2 槽：1 主动作 + 1 更多）。
 * - 支持主动作本身为多下推下拉（如「下推 ▼」）
 * - 当 more 仅剩 1 项且无主下拉时自动平铺为第二个文字按钮，避免「更多」里只有一个选项
 */
import { computed, getCurrentInstance } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDown } from '@element-plus/icons-vue'

const { t } = useI18n()

export interface TableRowActionItem {
  key: string
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  disabled?: boolean
  tooltip?: string
  danger?: boolean
  divided?: boolean
}

const props = withDefaults(
  defineProps<{
    /** 主动作（单个文字按钮；当 primaryMenu 非空时作为下拉触发标题） */
    primary?: TableRowActionItem | null
    /** 多下游路径时，主动作展开为下拉（如「下推 ▼」） */
    primaryMenu?: TableRowActionItem[]
    /** 更多下拉项 */
    more?: TableRowActionItem[]
    moreLabel?: string
    /** 空操作列兜底显示的「详情」按钮文案（仅在绑定 @detail 且无其他动作时显示） */
    detailLabel?: string
  }>(),
  {
    primary: null,
    primaryMenu: () => [],
    more: () => [],
    moreLabel: '',
    detailLabel: '',
  },
)

const resolvedMoreLabel = computed(() => props.moreLabel || t('erpKit.actions.more'))
const resolvedDetailLabel = computed(() => props.detailLabel || t('erpKit.actions.detail'))

const emit = defineEmits<{
  (e: 'action', key: string): void
  (e: 'detail'): void
}>()

const instance = getCurrentInstance()
const hasDetailListener = computed(() => Boolean(instance?.vnode.props?.onDetail))

const hasPrimaryMenu = computed(() => props.primaryMenu.length > 0)

/** 对 more 列表去重，且无主下拉时过滤掉与 primary 重复的动作 key */
const dedupedMore = computed<TableRowActionItem[]>(() => {
  const seen = new Set<string>()
  if (!hasPrimaryMenu.value && props.primary?.key) {
    seen.add(props.primary.key)
  }
  const out: TableRowActionItem[] = []
  for (const item of props.more) {
    if (!item?.key || seen.has(item.key)) continue
    seen.add(item.key)
    out.push(item)
  }
  return out
})

/** 当更多菜单只有 1 项且主动作不是下拉时，直接平铺展示 */
const singleInlineMore = computed<TableRowActionItem | null>(() => {
  if (!hasPrimaryMenu.value && dedupedMore.value.length === 1) {
    return dedupedMore.value[0]
  }
  return null
})

const dropdownMore = computed<TableRowActionItem[]>(() => {
  if (singleInlineMore.value) return []
  return dedupedMore.value
})

/** 当本行没有任何业务动作且父组件绑定了 @detail 时，兜底展示「详情」按钮，避免操作列空白 */
const showEmptyDetail = computed(
  () =>
    hasDetailListener.value &&
    !hasPrimaryMenu.value &&
    !props.primary &&
    !singleInlineMore.value &&
    dropdownMore.value.length === 0,
)
</script>

<template>
  <div class="ba-row-actions inline-flex items-center justify-center gap-2">
    <!-- 空态兜底：无任何业务动作时显示「详情」 -->
    <el-button
      v-if="showEmptyDetail"
      link
      type="primary"
      size="small"
      @click="emit('detail')"
    >
      {{ resolvedDetailLabel }}
    </el-button>

    <!-- 槽位 1：唯一主动作（单按钮 或 下推 ▼ 下拉） -->
    <template v-if="hasPrimaryMenu">
      <el-dropdown trigger="click" @command="(cmd: string) => emit('action', cmd)">
        <el-button link type="primary" size="small">
          {{ primary?.label || t('erpKit.actions.push') }}
          <el-icon class="ml-0.5"><ArrowDown /></el-icon>
        </el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item
              v-for="item in primaryMenu"
              :key="item.key"
              :command="item.key"
              :disabled="item.disabled"
              :divided="item.divided"
            >
              {{ item.label }}
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </template>
    <el-tooltip v-else-if="primary && primary.tooltip" :content="primary.tooltip" placement="top">
      <span class="inline-flex">
        <el-button
          link
          size="small"
          :type="primary.danger ? 'danger' : primary.type || 'primary'"
          :disabled="primary.disabled"
          @click="emit('action', primary.key)"
        >
          {{ primary.label }}
        </el-button>
      </span>
    </el-tooltip>
    <el-button
      v-else-if="primary"
      link
      size="small"
      :type="primary.danger ? 'danger' : primary.type || 'primary'"
      :disabled="primary.disabled"
      @click="emit('action', primary.key)"
    >
      {{ primary.label }}
    </el-button>

    <!-- 槽位 2：平铺单次项 或 「更多 ▼」 -->
    <el-tooltip v-if="singleInlineMore && singleInlineMore.tooltip" :content="singleInlineMore.tooltip" placement="top">
      <span class="inline-flex">
        <el-button
          link
          size="small"
          :type="singleInlineMore.danger ? 'danger' : singleInlineMore.type || 'primary'"
          :disabled="singleInlineMore.disabled"
          @click="emit('action', singleInlineMore.key)"
        >
          {{ singleInlineMore.label }}
        </el-button>
      </span>
    </el-tooltip>
    <el-button
      v-else-if="singleInlineMore"
      link
      size="small"
      :type="singleInlineMore.danger ? 'danger' : singleInlineMore.type || 'primary'"
      :disabled="singleInlineMore.disabled"
      @click="emit('action', singleInlineMore.key)"
    >
      {{ singleInlineMore.label }}
    </el-button>

    <el-dropdown
      v-else-if="dropdownMore.length > 0"
      trigger="click"
      @command="(cmd: string) => emit('action', cmd)"
    >
      <el-button link type="primary" size="small">
        {{ resolvedMoreLabel }}
        <el-icon class="ml-0.5"><ArrowDown /></el-icon>
      </el-button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            v-for="item in dropdownMore"
            :key="item.key"
            :command="item.key"
            :disabled="item.disabled"
            :divided="item.divided"
            :class="item.danger ? '!text-red-600' : ''"
          >
            <el-tooltip v-if="item.tooltip" :content="item.tooltip" placement="left">
              <span>{{ item.label }}</span>
            </el-tooltip>
            <span v-else>{{ item.label }}</span>
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </div>
</template>
