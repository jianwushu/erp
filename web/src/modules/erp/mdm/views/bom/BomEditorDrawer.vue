<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { FieldLabel, ImageGallery, RemoteSelect, toRfc3339Date, type GalleryItem, type RemoteSelectFallback } from '@/erp-kit'
import {
  BOM_TYPE_OPTIONS,
  createBom,
  deleteBomMedia,
  getBom,
  pageMdmItems,
  updateBom,
  uploadBomMedia,
  type MdmBom,
  type MdmBomItem,
  type MdmItem,
  type MdmUnit,
  type MdmWarehouse,
} from '@/modules/erp/mdm/api'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    bomId?: string | null
    presetParentItemId?: string | null
    lockParent?: boolean
    items?: MdmItem[]
    units?: MdmUnit[]
    warehouses?: MdmWarehouse[]
  }>(),
  {
    bomId: null,
    presetParentItemId: null,
    lockParent: false,
    items: undefined,
    units: undefined,
    warehouses: undefined,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved', bom: MdmBom): void
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const isEdit = computed(() => !!props.bomId)
const loadingDetail = ref(false)
const saving = ref(false)

const parentItemFallback = ref<RemoteSelectFallback | null>(null)
const formatItemOptionLabel = (it: MdmItem) => `${it.itemCode} - ${it.itemName}`
const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of props.items || []) m.set(it.id, it)
  return m
})

interface CustomAttrEntry {
  key: string
  value: string
}

const form = reactive({
  id: '',
  docStatus: '',
  bomCode: '',
  parentItemId: '',
  bomName: '',
  bomType: 'standard',
  version: 'V1.0',
  isDefault: false,
  baseQty: '1',
  effectiveFrom: '' as string | null,
  effectiveTo: '' as string | null,
  coverFileId: null as string | null,
  sourceBomId: null as string | null,
  remark: '',
})

// 透传保存：仅修改基本属性时完整保留已有子件；图纸通过「图片与图纸」页签维护
const preservedItems = ref<MdmBomItem[]>([])
const galleryItems = ref<GalleryItem[]>([])
const activeTab = ref<'basic' | 'images'>('basic')

const isReadonly = computed(
  () => isEdit.value && !!form.docStatus && form.docStatus !== 'draft' && form.docStatus !== 'rejected',
)
const customAttrEntries = ref<CustomAttrEntry[]>([])

function handleParentItemChange(_val: string, item?: MdmItem) {
  if (!item || isEdit.value) return
  parentItemFallback.value = { value: item.id, label: formatItemOptionLabel(item) }
  if (!form.bomCode.trim()) {
    const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '')
    form.bomCode = `BOM-${item.itemCode}-${suffix.slice(-4)}`
  }
  if (!form.bomName.trim()) {
    form.bomName = `${item.itemName} ${t('mdm.bom.editor.defaultNameSuffix')}`
  }
}

function resetForm() {
  const pid = props.presetParentItemId || ''
  const parentItem = pid ? itemMap.value.get(pid) : undefined
  parentItemFallback.value = parentItem
    ? { value: parentItem.id, label: formatItemOptionLabel(parentItem) }
    : null
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '')
  Object.assign(form, {
    id: '',
    docStatus: '',
    bomCode: parentItem ? `BOM-${parentItem.itemCode}-${suffix.slice(-4)}` : '',
    parentItemId: pid,
    bomName: parentItem ? `${parentItem.itemName} ${t('mdm.bom.editor.defaultNameSuffix')}` : '',
    bomType: 'standard',
    version: 'V1.0',
    isDefault: false,
    baseQty: '1',
    effectiveFrom: null,
    effectiveTo: null,
    coverFileId: null,
    sourceBomId: null,
    remark: '',
  })
  preservedItems.value = []
  galleryItems.value = []
  activeTab.value = 'basic'
  customAttrEntries.value = []
}

async function initDrawer() {
  resetForm()
  if (props.bomId) {
    loadingDetail.value = true
    try {
      const detail = await getBom(props.bomId)
      parentItemFallback.value = detail.parentItemId
        ? {
            value: detail.parentItemId,
            label: [detail.parentItemCode, detail.parentItemName].filter(Boolean).join(' - ') || detail.parentItemId,
          }
        : null
      Object.assign(form, {
        id: detail.id,
        docStatus: detail.docStatus || '',
        bomCode: detail.bomCode,
        parentItemId: detail.parentItemId,
        bomName: detail.bomName,
        bomType: detail.bomType,
        version: detail.version,
        isDefault: detail.isDefault,
        baseQty: String(detail.baseQty ?? '1'),
        effectiveFrom: detail.effectiveFrom || null,
        effectiveTo: detail.effectiveTo || null,
        coverFileId: detail.coverFileId || null,
        sourceBomId: detail.sourceBomId || null,
        remark: detail.remark || '',
      })
      preservedItems.value = detail.items || []
      galleryItems.value = (detail.images || []).map((img) => ({
        fileId: img.fileId,
        origName: img.caption || img.fileId,
        mimeType: 'image/png',
        tag: img.tag || 'assembly',
        isCover: !!img.isCover,
      }))
      customAttrEntries.value = Object.entries(detail.customAttrs || {}).map(([key, value]) => ({
        key,
        value: String(value ?? ''),
      }))
    } finally {
      loadingDetail.value = false
    }
  }
}

watch(
  () => [props.modelValue, props.bomId, props.presetParentItemId],
  ([open]) => {
    if (open) initDrawer()
  },
)

function addCustomAttr() {
  customAttrEntries.value.push({ key: '', value: '' })
}

function removeCustomAttr(idx: number) {
  customAttrEntries.value.splice(idx, 1)
}

async function handleSave() {
  if (isReadonly.value) return
  if (!form.bomCode.trim() || !form.bomName.trim() || !form.parentItemId) {
    ElMessage.warning(t('mdm.bom.editor.requiredMsg'))
    return
  }
  const customAttrs: Record<string, string> = {}
  for (const entry of customAttrEntries.value) {
    const k = entry.key.trim()
    if (k) customAttrs[k] = entry.value.trim()
  }

  saving.value = true
  try {
    const payload: Partial<MdmBom> = {
      bomCode: form.bomCode.trim(),
      parentItemId: form.parentItemId,
      bomName: form.bomName.trim(),
      bomType: form.bomType,
      version: form.version.trim() || 'V1.0',
      isDefault: form.isDefault,
      baseQty: form.baseQty || '1',
      effectiveFrom: toRfc3339Date(form.effectiveFrom),
      effectiveTo: toRfc3339Date(form.effectiveTo),
      coverFileId: galleryItems.value.find((g) => g.isCover)?.fileId ?? galleryItems.value[0]?.fileId ?? form.coverFileId,
      sourceBomId: form.sourceBomId,
      customAttrs,
      remark: form.remark.trim(),
      items: preservedItems.value.map((it, idx) => ({
        lineNo: idx + 1,
        childItemId: it.childItemId,
        unitId: it.unitId,
        qty: String(it.qty),
        scrapRate: String(it.scrapRate ?? '0'),
        positionNo: it.positionNo || '',
        isKey: !!it.isKey,
        itemRole: it.itemRole || 'required',
        optionGroup: it.optionGroup || '',
        sort: idx,
        issueWhId: it.issueWhId || null,
        childBomId: it.childBomId || null,
        remark: it.remark || '',
        substitutes: (it.substitutes || []).map((s, sIdx) => ({
          subItemId: s.subItemId,
          conversionRate: String(s.conversionRate ?? '1'),
          priority: s.priority || sIdx + 1,
          subType: s.subType || 'replace',
          groupNo: s.groupNo || '',
          status: s.status || 'active',
          remark: s.remark || '',
        })),
      })),
      images: galleryItems.value.map((img, idx) => ({
        fileId: img.fileId,
        tag: img.tag || 'assembly',
        caption: img.origName || '',
        version: form.version.trim() || 'V1.0',
        isCover: !!img.isCover,
        sort: idx,
      })),
    }

    let saved: MdmBom
    if (form.id) {
      saved = await updateBom(form.id, payload)
      ElMessage.success(t('mdm.bom.editor.updated'))
    } else {
      saved = await createBom(payload)
      ElMessage.success(t('mdm.bom.editor.created'))
    }
    visible.value = false
    emit('saved', saved)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-drawer
    v-model="visible"
    :title="isReadonly ? t('mdm.bom.editor.viewTitle') : isEdit ? t('mdm.bom.editor.editTitle') : t('mdm.bom.editor.createTitle')"
    size="780px"
    append-to-body
    destroy-on-close
  >
    <div v-loading="loadingDetail">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="基本属性" name="basic">
          <el-form :disabled="isReadonly" label-width="108px">
            <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
              <el-form-item :label="t('mdm.bom.bomCode')" required class="min-w-0">
                <el-input v-model="form.bomCode" :placeholder="t('mdm.bom.editor.bomCodePlaceholder')" />
              </el-form-item>
              <el-form-item :label="t('mdm.bom.editor.bomName')" required class="min-w-0">
                <el-input v-model="form.bomName" :placeholder="t('mdm.bom.editor.bomNamePlaceholder')" />
              </el-form-item>
              <el-form-item :label="t('mdm.bom.editor.parentItem')" required class="min-w-0 sm:col-span-2">
                <RemoteSelect
                  v-model="form.parentItemId"
                  :fetcher="pageMdmItems"
                  :label-formatter="formatItemOptionLabel"
                  :fallback-option="parentItemFallback"
                  :disabled="lockParent || isEdit"
                  :placeholder="t('mdm.bom.editor.parentItemPlaceholder')"
                  @change="handleParentItemChange"
                />
              </el-form-item>
              <el-form-item class="min-w-0">
                <template #label>
                  <FieldLabel :label="t('mdm.bom.bomType')" :hint="t('mdm.bom.bomTypeHint')" />
                </template>
                <el-select v-model="form.bomType" class="w-full">
                  <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('mdm.bom.editor.version')" class="min-w-0">
                <el-input v-model="form.version" placeholder="V1.0" />
              </el-form-item>
              <el-form-item class="min-w-0">
                <template #label>
                  <FieldLabel :label="t('mdm.bom.editor.baseQty')" :hint="t('mdm.bom.baseQtyHint')" />
                </template>
                <el-input v-model="form.baseQty" placeholder="1" />
              </el-form-item>
              <el-form-item class="min-w-0">
                <template #label>
                  <FieldLabel :label="t('mdm.bom.editor.setDefault')" :hint="t('mdm.bom.setDefaultHint')" />
                </template>
                <el-switch v-model="form.isDefault" />
              </el-form-item>
              <el-form-item :label="t('mdm.bom.editor.effectiveFrom')" class="min-w-0">
                <el-date-picker
                  v-model="form.effectiveFrom"
                  type="datetime"
                  value-format="YYYY-MM-DDTHH:mm:ssZ"
                  class="!w-full"
                />
              </el-form-item>
              <el-form-item :label="t('mdm.bom.editor.effectiveTo')" class="min-w-0">
                <el-date-picker
                  v-model="form.effectiveTo"
                  type="datetime"
                  value-format="YYYY-MM-DDTHH:mm:ssZ"
                  class="!w-full"
                />
              </el-form-item>
            </div>

            <el-form-item :label="t('mdm.bom.editor.customAttrs')">
              <div class="w-full space-y-2">
                <div
                  v-for="(entry, idx) in customAttrEntries"
                  :key="idx"
                  class="grid grid-cols-[150px_auto_1fr_auto] items-center gap-2"
                >
                  <el-input v-model="entry.key" :placeholder="t('mdm.bom.editor.attrKeyPlaceholder')" />
                  <span class="text-gray-400">:</span>
                  <el-input v-model="entry.value" :placeholder="t('mdm.bom.editor.attrValPlaceholder')" />
                  <el-button v-if="!isReadonly" link type="danger" @click="removeCustomAttr(idx)">{{ t('mdm.common.shortDelete') }}</el-button>
                </div>
                <el-button v-if="!isReadonly" type="primary" link :icon="Plus" @click="addCustomAttr">
                  {{ t('mdm.bom.editor.addCustomAttr') }}
                </el-button>
              </div>
            </el-form-item>

            <el-form-item :label="t('mdm.common.remark')">
              <el-input v-model="form.remark" type="textarea" :rows="3" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="t('mdm.item.tabImages', { count: galleryItems.length })" name="images">
          <el-alert
            v-if="isReadonly && hasPerm('mdm:bom:media_upload')"
            type="info"
            :closable="false"
            show-icon
            class="mb-3"
            title="当前 BOM 已审核生效，如需上传或调整图纸请先反审核至草稿状态。"
          />
          <ImageGallery
            v-model="galleryItems"
            biz-type="mdm_bom"
            :biz-id="form.id || undefined"
            :can-upload="!isReadonly && hasPerm('mdm:bom:media_upload')"
            :can-delete="!isReadonly && hasPerm('mdm:bom:media_delete')"
            :upload-fn="(file, opts) => uploadBomMedia(file, { bizId: opts.bizId, tag: opts.tag })"
            :delete-fn="deleteBomMedia"
            :tags="['assembly', 'blueprint', 'process', 'attachment']"
            allow-cover
          />
        </el-tab-pane>
      </el-tabs>
    </div>

    <template #footer>
      <div class="flex justify-end gap-2">
        <el-button @click="visible = false">{{ isReadonly ? t('mdm.common.close') : t('mdm.common.cancel') }}</el-button>
        <el-button v-if="!isReadonly" type="primary" :loading="saving" @click="handleSave">{{ t('mdm.bom.editor.saveAttrs') }}</el-button>
      </div>
    </template>
  </el-drawer>
</template>
