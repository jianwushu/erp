<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import {
  ArrowDown,
  Back,
  CircleClose,
  Close,
  FolderDelete,
  HomeFilled,
  Refresh,
  Right,
} from '@element-plus/icons-vue'
import { currentLocale } from '@/kernel/i18n'
import type { TabItem } from './useTabs'

const props = defineProps<{
  tabs: TabItem[]
  activePath: string
}>()

const emit = defineEmits<{
  (e: 'select', tab: TabItem): void
  (e: 'refresh', path: string): void
  (e: 'close', path: string): void
  (e: 'close-left', path: string): void
  (e: 'close-right', path: string): void
  (e: 'close-others', path: string): void
  (e: 'close-all'): void
}>()

const { t, te } = useI18n()
const scrollContainer = ref<HTMLElement | null>(null)
const tabEls = new Map<string, HTMLElement>()

const iconRegistry = ElementPlusIconsVue as Record<string, any>

const labels = computed(() => {
  const isEn = currentLocale.value === 'en-US'
  return {
    refresh: isEn ? 'Refresh' : '刷新当前页',
    closeCurrent: isEn ? 'Close Tab' : '关闭当前',
    closeLeft: isEn ? 'Close Left' : '关闭左侧',
    closeRight: isEn ? 'Close Right' : '关闭右侧',
    closeOthers: isEn ? 'Close Others' : '关闭其他',
    closeAll: isEn ? 'Close All' : '关闭全部',
    tabActions: isEn ? 'Tab Actions' : '标签页操作',
  }
})

const ctxMenu = reactive({
  visible: false,
  x: 0,
  y: 0,
  targetPath: '',
})

const targetIdx = computed(() => props.tabs.findIndex((item) => item.path === ctxMenu.targetPath))
const targetTab = computed(() => (targetIdx.value >= 0 ? props.tabs[targetIdx.value] : null))

const activeIdx = computed(() => props.tabs.findIndex((item) => item.path === props.activePath))
const activeTab = computed(() => (activeIdx.value >= 0 ? props.tabs[activeIdx.value] : null))

function canCloseLeft(idx: number): boolean {
  return idx > 0 && props.tabs.slice(0, idx).some((item) => !item.affix)
}

function canCloseRight(idx: number): boolean {
  return idx >= 0 && props.tabs.slice(idx + 1).some((item) => !item.affix)
}

function canCloseOthers(path: string): boolean {
  return props.tabs.some((item) => !item.affix && item.path !== path)
}

function hasAnyClosable(): boolean {
  return props.tabs.some((item) => !item.affix)
}

function resolveTabTitle(tab: TabItem): string {
  if (tab.customTitle) {
    return tab.customTitle
  }
  if (tab.i18nKey && te(tab.i18nKey)) {
    return t(tab.i18nKey)
  }
  return tab.title
}

function setTabRef(path: string, el: unknown) {
  if (el instanceof HTMLElement) {
    tabEls.set(path, el)
  } else {
    tabEls.delete(path)
  }
}

function scrollToActive() {
  const container = scrollContainer.value
  const el = tabEls.get(props.activePath)
  if (!container || !el) return
  // 只滚动标签条自身，避免 scrollIntoView 连带滚动祖先容器
  const target = el.offsetLeft - Math.max(0, (container.clientWidth - el.clientWidth) / 2)
  container.scrollTo({ left: Math.max(0, target), behavior: 'smooth' })
}

// post 时机：DOM 已更新，ref 可读，无需再嵌一层 nextTick
watch(() => props.activePath, scrollToActive, { immediate: true, flush: 'post' })
watch(() => props.tabs.length, scrollToActive, { flush: 'post' })

function onWheelScroll(e: WheelEvent) {
  if (!scrollContainer.value) return
  scrollContainer.value.scrollLeft += e.deltaY !== 0 ? e.deltaY : e.deltaX
}

function openContextMenu(e: MouseEvent, tab: TabItem) {
  const menuWidth = 148
  const menuHeight = 220
  ctxMenu.targetPath = tab.path
  ctxMenu.x = Math.min(e.clientX, window.innerWidth - menuWidth - 8)
  ctxMenu.y = Math.min(e.clientY, window.innerHeight - menuHeight - 8)
  ctxMenu.visible = true
}

function closeContextMenu() {
  ctxMenu.visible = false
}

function handleCtxCommand(action: string) {
  const path = ctxMenu.targetPath
  closeContextMenu()
  if (!path) return
  if (action === 'refresh') emit('refresh', path)
  else if (action === 'close') emit('close', path)
  else if (action === 'close-left') emit('close-left', path)
  else if (action === 'close-right') emit('close-right', path)
  else if (action === 'close-others') emit('close-others', path)
  else if (action === 'close-all') emit('close-all')
}

function handleDropdownCommand(action: string) {
  if (action === 'refresh') emit('refresh', props.activePath)
  else if (action === 'close') emit('close', props.activePath)
  else if (action === 'close-left') emit('close-left', props.activePath)
  else if (action === 'close-right') emit('close-right', props.activePath)
  else if (action === 'close-others') emit('close-others', props.activePath)
  else if (action === 'close-all') emit('close-all')
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') closeContextMenu()
}

onMounted(() => {
  window.addEventListener('click', closeContextMenu)
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('click', closeContextMenu)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="flex items-center justify-between bg-white border-b border-slate-200 px-3 h-9 shrink-0 select-none">
    <div
      ref="scrollContainer"
      class="tabs-scroll flex-1 min-w-0 flex items-center gap-1.5 overflow-x-auto py-1"
      @wheel.passive="onWheelScroll"
    >
      <div
        v-for="tab in tabs"
        :key="tab.path"
        :ref="(el) => setTabRef(tab.path, el)"
        class="group inline-flex items-center gap-1.5 px-2.5 h-7 rounded text-xs cursor-pointer shrink-0 border transition-colors"
        :class="
          tab.path === activePath
            ? 'bg-blue-50 text-blue-600 border-blue-200 font-medium'
            : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50 hover:text-slate-900'
        "
        @click="emit('select', tab)"
        @auxclick.middle.prevent="!tab.affix && emit('close', tab.path)"
        @contextmenu.prevent="openContextMenu($event, tab)"
      >
        <el-icon v-if="tab.affix" :size="13"><HomeFilled /></el-icon>
        <el-icon v-else-if="tab.icon && iconRegistry[tab.icon]" :size="13">
          <component :is="iconRegistry[tab.icon]" />
        </el-icon>
        <span class="max-w-52 truncate" :title="resolveTabTitle(tab)">{{ resolveTabTitle(tab) }}</span>
        <span
          v-if="!tab.affix"
          class="inline-flex items-center justify-center w-4 h-4 -mr-1 rounded-full transition-colors"
          :class="
            tab.path === activePath
              ? 'text-blue-500 hover:bg-blue-200/70 hover:text-blue-700'
              : 'text-slate-400 hover:bg-slate-200/80 hover:text-slate-700'
          "
          @click.stop="emit('close', tab.path)"
        >
          <el-icon :size="11"><Close /></el-icon>
        </span>
      </div>
    </div>

    <div class="flex items-center gap-0.5 pl-2 ml-2 border-l border-slate-200 shrink-0">
      <el-button
        text
        size="small"
        class="px-1.5!"
        :title="labels.refresh"
        @click="emit('refresh', activePath)"
      >
        <el-icon :size="14"><Refresh /></el-icon>
      </el-button>

      <el-dropdown trigger="click" @command="handleDropdownCommand">
        <el-button text size="small" class="px-1.5!" :title="labels.tabActions">
          <el-icon :size="14"><ArrowDown /></el-icon>
        </el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="refresh">
              <el-icon><Refresh /></el-icon>{{ labels.refresh }}
            </el-dropdown-item>
            <el-dropdown-item divided command="close" :disabled="!activeTab || activeTab.affix">
              <el-icon><Close /></el-icon>{{ labels.closeCurrent }}
            </el-dropdown-item>
            <el-dropdown-item command="close-left" :disabled="!canCloseLeft(activeIdx)">
              <el-icon><Back /></el-icon>{{ labels.closeLeft }}
            </el-dropdown-item>
            <el-dropdown-item command="close-right" :disabled="!canCloseRight(activeIdx)">
              <el-icon><Right /></el-icon>{{ labels.closeRight }}
            </el-dropdown-item>
            <el-dropdown-item command="close-others" :disabled="!canCloseOthers(activePath)">
              <el-icon><CircleClose /></el-icon>{{ labels.closeOthers }}
            </el-dropdown-item>
            <el-dropdown-item command="close-all" :disabled="!hasAnyClosable()">
              <el-icon><FolderDelete /></el-icon>{{ labels.closeAll }}
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>

    <Teleport to="body">
      <div
        v-if="ctxMenu.visible"
        class="fixed z-[2500] min-w-[140px] py-1 bg-white rounded-md shadow-lg border border-slate-200 text-xs text-slate-700"
        :style="{ left: `${ctxMenu.x}px`, top: `${ctxMenu.y}px` }"
        @click.stop
      >
        <button
          type="button"
          class="w-full px-3 py-1.5 flex items-center gap-2 hover:bg-slate-100 text-left cursor-pointer"
          @click="handleCtxCommand('refresh')"
        >
          <el-icon :size="13"><Refresh /></el-icon>
          <span>{{ labels.refresh }}</span>
        </button>
        <div class="my-1 border-t border-slate-100" />
        <button
          type="button"
          class="w-full px-3 py-1.5 flex items-center gap-2 text-left"
          :class="
            !targetTab || targetTab.affix
              ? 'text-slate-300 cursor-not-allowed'
              : 'hover:bg-slate-100 cursor-pointer'
          "
          :disabled="!targetTab || targetTab.affix"
          @click="handleCtxCommand('close')"
        >
          <el-icon :size="13"><Close /></el-icon>
          <span>{{ labels.closeCurrent }}</span>
        </button>
        <button
          type="button"
          class="w-full px-3 py-1.5 flex items-center gap-2 text-left"
          :class="
            !canCloseLeft(targetIdx)
              ? 'text-slate-300 cursor-not-allowed'
              : 'hover:bg-slate-100 cursor-pointer'
          "
          :disabled="!canCloseLeft(targetIdx)"
          @click="handleCtxCommand('close-left')"
        >
          <el-icon :size="13"><Back /></el-icon>
          <span>{{ labels.closeLeft }}</span>
        </button>
        <button
          type="button"
          class="w-full px-3 py-1.5 flex items-center gap-2 text-left"
          :class="
            !canCloseRight(targetIdx)
              ? 'text-slate-300 cursor-not-allowed'
              : 'hover:bg-slate-100 cursor-pointer'
          "
          :disabled="!canCloseRight(targetIdx)"
          @click="handleCtxCommand('close-right')"
        >
          <el-icon :size="13"><Right /></el-icon>
          <span>{{ labels.closeRight }}</span>
        </button>
        <button
          type="button"
          class="w-full px-3 py-1.5 flex items-center gap-2 text-left"
          :class="
            !canCloseOthers(ctxMenu.targetPath)
              ? 'text-slate-300 cursor-not-allowed'
              : 'hover:bg-slate-100 cursor-pointer'
          "
          :disabled="!canCloseOthers(ctxMenu.targetPath)"
          @click="handleCtxCommand('close-others')"
        >
          <el-icon :size="13"><CircleClose /></el-icon>
          <span>{{ labels.closeOthers }}</span>
        </button>
        <button
          type="button"
          class="w-full px-3 py-1.5 flex items-center gap-2 text-left"
          :class="
            !hasAnyClosable()
              ? 'text-slate-300 cursor-not-allowed'
              : 'hover:bg-slate-100 cursor-pointer'
          "
          :disabled="!hasAnyClosable()"
          @click="handleCtxCommand('close-all')"
        >
          <el-icon :size="13"><FolderDelete /></el-icon>
          <span>{{ labels.closeAll }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.tabs-scroll {
  scrollbar-width: none;
  -ms-overflow-style: none;
  overscroll-behavior: contain;
  touch-action: pan-x;
}
.tabs-scroll::-webkit-scrollbar {
  display: none;
}
</style>
