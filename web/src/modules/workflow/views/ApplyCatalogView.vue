<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { Document, Search } from '@element-plus/icons-vue'
import { listApplyCatalog, type WfDefinition } from '@/modules/workflow/api'

const { t } = useI18n()
const router = useRouter()
const loading = ref(false)
const keyword = ref('')
const defs = ref<WfDefinition[]>([])

const categoryLabels = computed<Record<string, string>>(() => ({
  general: t('workflow.category.general'),
  hr: t('workflow.category.hr'),
  finance: t('workflow.category.finance'),
  purchase: t('workflow.category.purchase'),
  other: t('workflow.category.other'),
}))

const grouped = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  const filtered = defs.value.filter(
    (d) => !kw || d.name.toLowerCase().includes(kw) || d.description.toLowerCase().includes(kw),
  )
  const map = new Map<string, WfDefinition[]>()
  for (const d of filtered) {
    const k = d.category || 'general'
    const arr = map.get(k) || []
    arr.push(d)
    map.set(k, arr)
  }
  return Array.from(map.entries()).map(([cat, list]) => ({
    cat,
    title: categoryLabels.value[cat] || cat,
    list,
  }))
})

async function loadCatalog() {
  loading.value = true
  try {
    defs.value = (await listApplyCatalog()) || []
  } finally {
    loading.value = false
  }
}

onMounted(loadCatalog)
onActivated(loadCatalog)

function openApply(def: WfDefinition) {
  router.push({ path: '/workflow/apply/create', query: { defId: def.id } })
}
</script>

<template>
  <div class="p-5">
    <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-lg font-bold text-slate-900">{{ t('workflow.apply.title') }}</h2>
        <p class="mt-0.5 text-xs text-slate-500">{{ t('workflow.apply.subtitle') }}</p>
      </div>
      <el-input v-model="keyword" :placeholder="t('workflow.apply.searchPlaceholder')" :prefix-icon="Search" clearable class="!w-64" />
    </div>

    <div v-loading="loading" class="space-y-6">
      <el-empty v-if="!loading && grouped.length === 0" :description="t('workflow.apply.emptyCatalog')" />

      <section v-for="g in grouped" :key="g.cat">
        <div class="mb-3 flex items-center gap-2 text-sm font-semibold text-slate-700">
          <span class="h-3.5 w-1 rounded-full bg-blue-600" />
          <span>{{ g.title }}</span>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div
            v-for="d in g.list"
            :key="d.id"
            class="group cursor-pointer rounded-xl border border-slate-200 bg-white p-4 transition hover:-translate-y-0.5 hover:border-blue-400 hover:shadow-md"
            @click="openApply(d)"
          >
            <div class="flex items-start gap-3">
              <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-blue-50 text-blue-600 transition group-hover:bg-blue-600 group-hover:text-white">
                <el-icon :size="18"><Document /></el-icon>
              </div>
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5">
                  <span class="truncate text-sm font-semibold text-slate-900">{{ d.name }}</span>
                  <el-tag v-if="d.bizType === 'wf_test_biz'" size="small" type="success" effect="plain" class="shrink-0">
                    {{ t('workflow.apply.builtinTest') }}
                  </el-tag>
                </div>
                <div class="mt-1 line-clamp-2 text-xs text-slate-500">
                  {{ d.description || t('workflow.apply.defaultDesc') }}
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>
