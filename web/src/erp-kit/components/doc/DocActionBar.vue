<script setup lang="ts">
/**
 * 单据详情/编辑页顶部统一操作栏（DocFormPage #actions 专用）。
 * 强制视觉顺序：弱/次操作 → 唯一蓝色主按钮（支持分裂下拉） → 最右侧「更多 ▼」（固定 3 段分组）。
 */
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDown, MoreFilled } from '@element-plus/icons-vue'

const { t } = useI18n()

export interface DocActionItem {
  key: string
  label: string
  badge?: string | number
  disabled?: boolean
  tooltip?: string
  loading?: boolean
  danger?: boolean
  divided?: boolean
}

export interface DocActionMoreGroup {
  items: DocActionItem[]
}

const props = withDefaults(
  defineProps<{
    /** 左侧弱/次要按钮（最多 1 个，如「编辑」或「追溯」） */
    secondary?: DocActionItem | null
    /** 唯一蓝色主按钮（如「提交审核」「下推收料」「下达生产」） */
    primary?: DocActionItem | null
    /** 多下游路径时，附加在主按钮右侧的分裂下拉菜单 */
    pushOptions?: DocActionItem[]
    /** 最右侧「更多 ▼」菜单的语义分组（最多 3 段：业务扩展 / 状态管控 / 工具与危险操作） */
    moreGroups?: DocActionMoreGroup[]
    moreLabel?: string
  }>(),
  {
    secondary: null,
    primary: null,
    pushOptions: () => [],
    moreGroups: () => [],
    moreLabel: '',
  },
)

const resolvedMoreLabel = computed(() => props.moreLabel || t('erpKit.actions.more'))

const emit = defineEmits<{
  (e: 'action', key: string): void
}>()

const nonEmptyMoreGroups = computed(() =>
  props.moreGroups.filter((g) => g.items && g.items.length > 0),
)

const visiblePushOptions = computed(() => props.pushOptions.filter((o) => o && o.key))
</script>

<template>
  <div class="inline-flex flex-wrap items-center gap-2">
    <!-- 槽位 1：弱 / 次要按钮 -->
    <el-button
      v-if="secondary"
      size="small"
      :disabled="secondary.disabled"
      :loading="secondary.loading"
      @click="emit('action', secondary.key)"
    >
      {{ secondary.label }}
    </el-button>

    <!-- 槽位 2：唯一蓝色主按钮（支持单按钮或分裂下推按钮） -->
    <template v-if="primary">
      <el-button-group v-if="visiblePushOptions.length > 0">
        <el-button
          size="small"
          type="primary"
          :disabled="primary.disabled"
          :loading="primary.loading"
          @click="emit('action', primary.key)"
        >
          <span>{{ primary.label }}</span>
          <span
            v-if="primary.badge !== undefined && primary.badge !== ''"
            class="ml-1.5 rounded-full bg-white/20 px-1.5 py-0.5 text-[11px] font-medium leading-none"
          >
            {{ primary.badge }}
          </span>
        </el-button>
        <el-dropdown trigger="click" @command="(cmd: string) => emit('action', cmd)">
          <el-button size="small" type="primary" class="!px-2">
            <el-icon><ArrowDown /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item
                v-for="opt in visiblePushOptions"
                :key="opt.key"
                :command="opt.key"
                :disabled="opt.disabled"
                :divided="opt.divided"
              >
                {{ opt.label }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </el-button-group>

      <el-button
        v-else
        size="small"
        type="primary"
        :disabled="primary.disabled"
        :loading="primary.loading"
        @click="emit('action', primary.key)"
      >
        <span>{{ primary.label }}</span>
        <span
          v-if="primary.badge !== undefined && primary.badge !== ''"
          class="ml-1.5 rounded-full bg-white/20 px-1.5 py-0.5 text-[11px] font-medium leading-none"
        >
          {{ primary.badge }}
        </span>
      </el-button>
    </template>

    <!-- 槽位 3：最右侧「更多 ▼」3 段语义分组菜单 -->
    <el-dropdown
      v-if="nonEmptyMoreGroups.length > 0"
      trigger="click"
      @command="(cmd: string) => emit('action', cmd)"
    >
      <el-button size="small">
        <span>{{ resolvedMoreLabel }}</span>
        <el-icon class="ml-1"><MoreFilled /></el-icon>
      </el-button>
      <template #dropdown>
        <el-dropdown-menu>
          <template v-for="(grp, gi) in nonEmptyMoreGroups" :key="gi">
            <el-dropdown-item
              v-for="(item, ii) in grp.items"
              :key="item.key"
              :command="item.key"
              :disabled="item.disabled"
              :divided="gi > 0 && ii === 0"
              :class="item.danger ? '!text-red-600' : ''"
            >
              <el-tooltip v-if="item.tooltip" :content="item.tooltip" placement="left">
                <span>{{ item.label }}</span>
              </el-tooltip>
              <span v-else>{{ item.label }}</span>
            </el-dropdown-item>
          </template>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </div>
</template>
