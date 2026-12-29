<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Monitor, Moon, RefreshLeft, Sunny } from '@element-plus/icons-vue'
import { THEME_PRESETS, useAppearanceStore } from '@/kernel/stores/appearance'
import type { ColorMode, SidebarTheme } from '@/overrides'

const props = defineProps<{
  modelValue: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void
}>()

const { t } = useI18n()
const appearance = useAppearanceStore()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const modeOptions = computed<{ key: ColorMode; label: string; icon: typeof Sunny }[]>(() => [
  { key: 'light', label: t('layout.theme.modeLight'), icon: Sunny },
  { key: 'dark', label: t('layout.theme.modeDark'), icon: Moon },
  { key: 'system', label: t('layout.theme.modeSystem'), icon: Monitor },
])

const sidebarOptions = computed<{ key: SidebarTheme; label: string; bg: string; bar: string }[]>(() => [
  { key: 'dark', label: t('layout.theme.sidebarDark'), bg: '#1e293b', bar: '#334155' },
  { key: 'obsidian', label: t('layout.theme.sidebarObsidian'), bg: '#0f172a', bar: '#1e293b' },
  { key: 'light', label: t('layout.theme.sidebarLight'), bg: '#ffffff', bar: '#e2e8f0' },
])

function onPickCustomColor(val: string | null) {
  if (val) appearance.setUserPrimaryColor(val)
}
</script>

<template>
  <el-drawer
    v-model="visible"
    :title="t('layout.theme.title')"
    direction="rtl"
    size="min(320px, 92vw)"
    append-to-body
  >
    <div class="space-y-6">
      <!-- 明暗模式 -->
      <section>
        <h4 class="text-sm font-medium text-slate-700 mb-3">{{ t('layout.theme.colorMode') }}</h4>
        <div class="grid grid-cols-3 gap-2">
          <button
            v-for="opt in modeOptions"
            :key="opt.key"
            type="button"
            class="flex flex-col items-center justify-center gap-1.5 rounded-lg border py-2.5 px-2 transition-colors cursor-pointer"
            :class="
              appearance.colorMode === opt.key
                ? 'border-[var(--el-color-primary)] text-[var(--el-color-primary)] bg-[var(--el-color-primary-light-9)]'
                : 'border-slate-200 text-slate-600 hover:border-slate-300'
            "
            @click="appearance.setUserColorMode(opt.key)"
          >
            <el-icon :size="18"><component :is="opt.icon" /></el-icon>
            <span class="text-xs font-medium">{{ opt.label }}</span>
          </button>
        </div>
      </section>

      <!-- 侧边栏风格 -->
      <section>
        <h4 class="text-sm font-medium text-slate-700 mb-3">{{ t('layout.theme.sidebarStyle') }}</h4>
        <div class="grid grid-cols-3 gap-2.5">
          <button
            v-for="opt in sidebarOptions"
            :key="opt.key"
            type="button"
            :disabled="appearance.isDark && opt.key === 'light'"
            class="group relative flex flex-col items-center gap-1.5 rounded-lg border p-2 transition-colors bg-slate-50/50"
            :class="[
              appearance.isDark && opt.key === 'light'
                ? 'opacity-45 cursor-not-allowed border-slate-200'
                : 'cursor-pointer',
              appearance.sidebarTheme === opt.key && !(appearance.isDark && opt.key === 'light')
                ? 'border-[var(--el-color-primary)] ring-2 ring-[var(--el-color-primary-light-7)]'
                : 'border-slate-200 hover:border-slate-300',
            ]"
            @click="appearance.setUserSidebarTheme(opt.key)"
          >
            <div class="w-full h-11 rounded overflow-hidden border border-slate-200 flex bg-slate-100">
              <div class="w-1/3 h-full" :style="{ backgroundColor: opt.bg, borderRight: `1px solid ${opt.bar}` }" />
              <div class="flex-1 flex flex-col">
                <div class="h-2.5 bg-white border-b border-slate-200" />
                <div class="flex-1 p-1">
                  <div class="w-full h-full rounded-sm bg-white/90" />
                </div>
              </div>
            </div>
            <span class="text-xs text-slate-600">{{ opt.label }}</span>
          </button>
        </div>
      </section>

      <!-- 主题主色 -->
      <section>
        <h4 class="text-sm font-medium text-slate-700 mb-3">{{ t('layout.theme.primaryColor') }}</h4>
        <div class="grid grid-cols-6 gap-2.5">
          <button
            v-for="preset in THEME_PRESETS"
            :key="preset.key"
            type="button"
            :title="t(`layout.theme.presets.${preset.key}`)"
            class="w-8 h-8 rounded-full flex items-center justify-center transition-transform hover:scale-110 cursor-pointer border border-black/10"
            :style="{ backgroundColor: preset.color }"
            @click="appearance.setUserPrimaryColor(preset.color)"
          >
            <el-icon v-if="appearance.primaryColor === preset.color" color="#ffffff" :size="15">
              <Check />
            </el-icon>
          </button>
        </div>

        <div class="mt-4 flex items-center justify-between">
          <span class="text-xs text-slate-500">{{ t('layout.theme.customColor') }}</span>
          <el-color-picker
            :model-value="appearance.primaryColor"
            @change="onPickCustomColor"
          />
        </div>
      </section>

      <!-- 恢复默认 -->
      <div class="pt-4 border-t border-slate-100">
        <el-button
          class="w-full"
          :icon="RefreshLeft"
          :disabled="!appearance.hasUserOverride"
          @click="appearance.resetUserTheme()"
        >
          {{ t('layout.theme.reset') }}
        </el-button>
      </div>
    </div>
  </el-drawer>
</template>
