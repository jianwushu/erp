<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { ImageGallery, toRfc3339Date } from '@/erp-kit'
import type { GalleryItem } from '@/erp-kit/ImageGallery.vue'
import {
  BOM_ITEM_ROLE_OPTIONS,
  BOM_SUB_STATUS_OPTIONS,
  BOM_SUB_TYPE_OPTIONS,
  BOM_TYPE_OPTIONS,
  createBom,
  deleteBomMedia,
  getBom,
  getMdmOptions,
  listBomsByParent,
  listItems,
  listUnits,
  listWarehouses,
  unwrapList,
  updateBom,
  uploadBomMedia,
  type MdmBom,
  type MdmBomItem,
  type MdmBomSubstitute,
  type MdmItem,
  type MdmUnit,
  type MdmWarehouse,
} from '../../api'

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

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const isEdit = computed(() => !!props.bomId)
const drawerTab = ref('basic')
const loadingDetail = ref(false)
const saving = ref(false)

// 若调用方未传入字典数据，组件自行按需拉取
const localItems = ref<MdmItem[]>([])
const localUnits = ref<MdmUnit[]>([])
const localWarehouses = ref<MdmWarehouse[]>([])

const allItems = computed(() => (props.items && props.items.length ? props.items : localItems.value))
const allUnits = computed(() => (props.units && props.units.length ? props.units : localUnits.value))
const allWarehouses = computed(() =>
  props.warehouses && props.warehouses.length ? props.warehouses : localWarehouses.value,
)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of allItems.value) m.set(it.id, it)
  return m
})

// 按 childItemId 缓存可选的子 BOM 列表
const childBomOptionsCache = reactive<Record<string, MdmBom[]>>({})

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
  remark: '',
  items: [] as MdmBomItem[],
})
const isReadonly = computed(
  () => isEdit.value && !!form.docStatus && form.docStatus !== 'draft' && form.docStatus !== 'rejected',
)
const customAttrEntries = ref<CustomAttrEntry[]>([])
const galleryItems = ref<GalleryItem[]>([])

// 替代料弹窗
const subDialogVisible = ref(false)
const subEditingRowIdx = ref(-1)
const subDraft = ref<MdmBomSubstitute[]>([])

async function ensureOptionsLoaded() {
  if (
    (!props.items?.length && localItems.value.length === 0) ||
    (!props.units?.length && localUnits.value.length === 0) ||
    (!props.warehouses?.length && localWarehouses.value.length === 0)
  ) {
    const opts = await getMdmOptions()
    if (!props.items?.length && localItems.value.length === 0) localItems.value = opts.items || []
    if (!props.units?.length && localUnits.value.length === 0) localUnits.value = opts.units || []
    if (!props.warehouses?.length && localWarehouses.value.length === 0) localWarehouses.value = opts.warehouses || []
  }
}

async function ensureChildBomOptions(childItemId: string) {
  if (!childItemId || childBomOptionsCache[childItemId]) return
  try {
    const list = await listBomsByParent(childItemId)
    childBomOptionsCache[childItemId] = list.filter((b) => b.docStatus !== 'voided')
  } catch {
    childBomOptionsCache[childItemId] = []
  }
}

function resetForm() {
  const pid = props.presetParentItemId || ''
  const parentItem = pid ? itemMap.value.get(pid) : undefined
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '')
  Object.assign(form, {
    id: '',
    docStatus: '',
    bomCode: parentItem ? `BOM-${parentItem.itemCode}-${suffix.slice(-4)}` : '',
    parentItemId: pid,
    bomName: parentItem ? `${parentItem.itemName} 标准BOM` : '',
    bomType: 'standard',
    version: 'V1.0',
    isDefault: false,
    baseQty: '1',
    effectiveFrom: null,
    effectiveTo: null,
    remark: '',
    items: [],
  })
  customAttrEntries.value = []
  galleryItems.value = []
  drawerTab.value = 'basic'
}

async function initDrawer() {
  await ensureOptionsLoaded()
  resetForm()
  if (props.bomId) {
    loadingDetail.value = true
    try {
      const detail = await getBom(props.bomId)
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
        remark: detail.remark || '',
        items: (detail.items || []).map((it) => ({
          ...it,
          qty: String(it.qty),
          scrapRate: String(it.scrapRate ?? '0'),
          itemRole: it.itemRole || 'required',
          optionGroup: it.optionGroup || '',
          substitutes: (it.substitutes || []).map((s) => ({
            ...s,
            conversionRate: String(s.conversionRate ?? '1'),
            subType: s.subType || 'replace',
            groupNo: s.groupNo || '',
            status: s.status || 'active',
          })),
        })),
      })
      customAttrEntries.value = Object.entries(detail.customAttrs || {}).map(([key, value]) => ({
        key,
        value: String(value ?? ''),
      }))
      galleryItems.value = (detail.images || []).map((img) => ({
        fileId: img.fileId,
        origName: img.caption || img.fileId.slice(0, 8),
        mimeType: 'image/png',
        tag: img.tag || 'assembly',
        isCover: img.isCover,
      }))
      // 预加载已有子件的候选子 BOM
      const uniqueChildIds = Array.from(new Set(form.items.map((i) => i.childItemId).filter(Boolean)))
      await Promise.all(uniqueChildIds.map((cid) => ensureChildBomOptions(cid)))
    } finally {
      loadingDetail.value = false
    }
  }
}

watch(
  () => [props.modelValue, props.bomId, props.presetParentItemId],
  ([open]) => {
    if (open) {
      initDrawer()
    }
  },
)

function addCustomAttr() {
  customAttrEntries.value.push({ key: '', value: '' })
}

function removeCustomAttr(idx: number) {
  customAttrEntries.value.splice(idx, 1)
}

function addBomLine() {
  form.items.push({
    lineNo: form.items.length + 1,
    childItemId: '',
    unitId: '',
    qty: '1',
    scrapRate: '0',
    positionNo: '',
    isKey: false,
    itemRole: 'required',
    optionGroup: '',
    sort: form.items.length,
    issueWhId: null,
    childBomId: null,
    remark: '',
    substitutes: [],
  })
}

function removeBomLine(idx: number) {
  form.items.splice(idx, 1)
  form.items.forEach((it, i) => {
    it.lineNo = i + 1
    it.sort = i
  })
}

async function onChildItemChange(row: MdmBomItem) {
  const it = itemMap.value.get(row.childItemId)
  if (it) {
    row.unitId = it.baseUnitId
    if (!row.issueWhId && it.defaultWhId) {
      row.issueWhId = it.defaultWhId
    }
    row.childBomId = null
    await ensureChildBomOptions(row.childItemId)
  }
}

function openSubstitutes(idx: number) {
  subEditingRowIdx.value = idx
  const subs = form.items[idx]?.substitutes || []
  subDraft.value = subs.map((s) => ({
    ...s,
    subType: s.subType || 'replace',
    groupNo: s.groupNo || '',
    status: s.status || 'active',
  }))
  subDialogVisible.value = true
}

function addSubstituteRow() {
  subDraft.value.push({
    subItemId: '',
    conversionRate: '1',
    priority: subDraft.value.length + 1,
    subType: 'replace',
    groupNo: '',
    status: 'active',
    remark: '',
  })
}

function saveSubstitutes() {
  if (subEditingRowIdx.value >= 0 && form.items[subEditingRowIdx.value]) {
    form.items[subEditingRowIdx.value].substitutes = subDraft.value
      .filter((s) => s.subItemId)
      .map((s, i) => ({
        ...s,
        priority: s.priority || i + 1,
        conversionRate: s.conversionRate || '1',
        subType: s.subType || 'replace',
        groupNo: (s.groupNo || '').trim(),
        status: s.status || 'active',
      }))
  }
  subDialogVisible.value = false
}

async function handleSave() {
  if (isReadonly.value) return
  if (!form.bomCode.trim() || !form.bomName.trim() || !form.parentItemId) {
    ElMessage.warning('请填写 BOM 编码、名称并选择成品/母件')
    return
  }
  const customAttrs: Record<string, string> = {}
  for (const entry of customAttrEntries.value) {
    const k = entry.key.trim()
    if (k) customAttrs[k] = entry.value.trim()
  }

  saving.value = true
  try {
    const coverImg = galleryItems.value.find((g) => g.isCover) || galleryItems.value[0]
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
      coverFileId: coverImg?.fileId || null,
      customAttrs,
      remark: form.remark.trim(),
      items: form.items.map((it, idx) => ({
        lineNo: idx + 1,
        childItemId: it.childItemId,
        unitId: it.unitId,
        qty: String(it.qty),
        scrapRate: String(it.scrapRate || '0'),
        positionNo: it.positionNo || '',
        isKey: !!it.isKey,
        itemRole: it.itemRole || 'required',
        optionGroup: (it.optionGroup || '').trim(),
        sort: idx,
        issueWhId: it.issueWhId || null,
        childBomId: it.childBomId || null,
        remark: it.remark || '',
        substitutes: (it.substitutes || []).map((s, sIdx) => ({
          subItemId: s.subItemId,
          conversionRate: String(s.conversionRate || '1'),
          priority: s.priority || sIdx + 1,
          subType: s.subType || 'replace',
          groupNo: (s.groupNo || '').trim(),
          status: s.status || 'active',
          remark: s.remark || '',
        })),
      })),
      images: galleryItems.value.map((g, idx) => ({
        fileId: g.fileId,
        tag: g.tag || 'assembly',
        caption: g.origName || '',
        version: form.version.trim() || 'V1.0',
        isCover: !!g.isCover,
        sort: idx,
      })),
    }

    let saved: MdmBom
    if (isEdit.value) {
      saved = await updateBom(form.id, payload)
      ElMessage.success('BOM 更新成功')
    } else {
      saved = await createBom(payload)
      ElMessage.success('BOM 创建成功')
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
    :title="isReadonly ? '查看 BOM 物料清单' : isEdit ? '编辑 BOM 物料清单' : '新增 BOM 物料清单'"
    size="82%"
    append-to-body
    destroy-on-close
  >
    <div v-loading="loadingDetail">
      <el-alert
        v-if="isReadonly"
        type="info"
        :closable="false"
        show-icon
        class="mb-3"
        title="当前 BOM 为非草稿/驳回状态，仅供只读查看；如需编辑请先反审核。"
      />
      <el-tabs v-model="drawerTab">
        <el-tab-pane label="基本属性与定制特征" name="basic">
          <el-form :disabled="isReadonly" label-width="110px" class="max-w-4xl">
            <div class="grid grid-cols-1 gap-x-6 sm:grid-cols-2">
              <el-form-item label="BOM 编码" required>
                <el-input v-model="form.bomCode" placeholder="如 BOM-FG001-V1" />
              </el-form-item>
              <el-form-item label="BOM 名称" required>
                <el-input v-model="form.bomName" placeholder="如 标准版 / 出口高配版" />
              </el-form-item>
              <el-form-item label="成品 / 母件" required>
                <el-select
                  v-model="form.parentItemId"
                  filterable
                  :disabled="lockParent"
                  placeholder="选择成品或半成品"
                  class="w-full"
                >
                  <el-option
                    v-for="it in allItems"
                    :key="it.id"
                    :label="`${it.itemCode} - ${it.itemName}`"
                    :value="it.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="BOM 类型">
                <el-select v-model="form.bomType" class="w-full">
                  <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
                </el-select>
              </el-form-item>
              <el-form-item label="版本号">
                <el-input v-model="form.version" placeholder="V1.0" />
              </el-form-item>
              <el-form-item label="基准产出量">
                <el-input v-model="form.baseQty" placeholder="1" />
              </el-form-item>
              <el-form-item label="生效日期">
                <el-date-picker
                  v-model="form.effectiveFrom"
                  type="datetime"
                  value-format="YYYY-MM-DDTHH:mm:ssZ"
                  class="w-full"
                />
              </el-form-item>
              <el-form-item label="失效日期">
                <el-date-picker
                  v-model="form.effectiveTo"
                  type="datetime"
                  value-format="YYYY-MM-DDTHH:mm:ssZ"
                  class="w-full"
                />
              </el-form-item>
              <el-form-item label="设为默认">
                <el-switch v-model="form.isDefault" />
                <span class="ml-2 text-xs text-gray-400">审核通过后生效（同成品唯一默认）</span>
              </el-form-item>
            </div>

            <el-form-item label="自定义配置特征">
              <div class="w-full space-y-2">
                <div
                  v-for="(entry, idx) in customAttrEntries"
                  :key="idx"
                  class="flex items-center gap-2"
                >
                  <el-input v-model="entry.key" placeholder="特征名（如 客户 / 电压 / 配色）" style="width: 200px" />
                  <span class="text-gray-400">:</span>
                  <el-input v-model="entry.value" placeholder="特征值（如 220V / 哑光黑）" style="width: 240px" />
                  <el-button v-if="!isReadonly" link type="danger" @click="removeCustomAttr(idx)">移除</el-button>
                </div>
                <el-button v-if="!isReadonly" type="primary" link :icon="Plus" @click="addCustomAttr">
                  添加配置特征（用于在脑图与列表中快速区分同物料多 BOM）
                </el-button>
              </div>
            </el-form-item>

            <el-form-item label="备注">
              <el-input v-model="form.remark" type="textarea" :rows="3" />
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane :label="`子件明细 (${form.items.length})`" name="items">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <span class="text-xs text-gray-500">
              保存时自动执行 DFS 防循环引用检测；若子件本身有多个 BOM，可直接指定其使用的子 BOM 版本
            </span>
            <el-button v-if="!isReadonly" type="primary" size="small" :icon="Plus" @click="addBomLine">添加子件行</el-button>
          </div>
          <el-table :data="form.items" border size="small">
            <el-table-column type="index" label="#" width="42" align="center" />
            <el-table-column label="子件物料" min-width="210">
              <template #default="{ row }">
                <el-select
                  v-model="row.childItemId"
                  filterable
                  :disabled="isReadonly"
                  placeholder="选择子件"
                  size="small"
                  class="w-full"
                  @change="onChildItemChange(row)"
                >
                  <el-option
                    v-for="it in allItems"
                    :key="it.id"
                    :label="`${it.itemCode} - ${it.itemName}`"
                    :value="it.id"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="指定子 BOM" width="165">
              <template #default="{ row }">
                <el-select
                  v-if="row.childItemId && (childBomOptionsCache[row.childItemId]?.length || 0) > 0"
                  v-model="row.childBomId"
                  clearable
                  :disabled="isReadonly"
                  placeholder="跟随默认 BOM"
                  size="small"
                  class="w-full"
                >
                  <el-option
                    v-for="cb in childBomOptionsCache[row.childItemId]"
                    :key="cb.id"
                    :label="`${cb.version}${cb.isDefault ? '(默认)' : ''} · ${cb.bomName}`"
                    :value="cb.id"
                  />
                </el-select>
                <span v-else class="text-xs text-gray-400">无下级 BOM</span>
              </template>
            </el-table-column>
            <el-table-column label="单位" width="90">
              <template #default="{ row }">
                <el-select v-model="row.unitId" :disabled="isReadonly" size="small" class="w-full">
                  <el-option v-for="u in allUnits" :key="u.id" :label="u.unitName" :value="u.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="用量" width="90">
              <template #default="{ row }">
                <el-input v-model="row.qty" :disabled="isReadonly" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="损耗(%)" width="78">
              <template #default="{ row }">
                <el-input v-model="row.scrapRate" :disabled="isReadonly" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="角色" width="95">
              <template #default="{ row }">
                <el-select v-model="row.itemRole" :disabled="isReadonly" size="small" class="w-full">
                  <el-option v-for="o in BOM_ITEM_ROLE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="选配分组" width="115">
              <template #default="{ row }">
                <el-input v-model="row.optionGroup" :disabled="isReadonly" size="small" placeholder="如 电池方案" />
              </template>
            </el-table-column>
            <el-table-column label="位号" width="85">
              <template #default="{ row }">
                <el-input v-model="row.positionNo" :disabled="isReadonly" size="small" placeholder="如 U1" />
              </template>
            </el-table-column>
            <el-table-column label="关键" width="54" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isKey" :disabled="isReadonly" />
              </template>
            </el-table-column>
            <el-table-column label="发料仓" width="115">
              <template #default="{ row }">
                <el-select v-model="row.issueWhId" clearable :disabled="isReadonly" size="small" class="w-full">
                  <el-option v-for="w in allWarehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="替代料" width="82" align="center">
              <template #default="{ row, $index }">
                <el-button link type="primary" size="small" @click="openSubstitutes($index)">
                  替代({{ row.substitutes?.length || 0 }})
                </el-button>
              </template>
            </el-table-column>
            <el-table-column v-if="!isReadonly" label="操作" width="54" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeBomLine($index)">删</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`图纸与图片 (${galleryItems.length})`" name="images">
          <ImageGallery
            v-model="galleryItems"
            biz-type="mdm_bom"
            :biz-id="form.id"
            :can-upload="!isReadonly && hasPerm('mdm:bom:media_upload')"
            :can-delete="!isReadonly && hasPerm('mdm:bom:media_delete')"
            :upload-fn="(file, opts) => uploadBomMedia(file, { bizId: opts.bizId, tag: opts.tag })"
            :delete-fn="deleteBomMedia"
            :tags="['assembly', 'exploded', 'blueprint', 'label']"
            :allow-cover="!isReadonly"
          />
        </el-tab-pane>
      </el-tabs>
    </div>

    <template #footer>
      <div class="flex justify-end gap-2">
        <el-button @click="visible = false">{{ isReadonly ? '关闭' : '取消' }}</el-button>
        <el-button v-if="!isReadonly" type="primary" :loading="saving" @click="handleSave">保存 BOM</el-button>
      </div>
    </template>

    <!-- 替代料编辑弹窗 -->
    <el-dialog v-model="subDialogVisible" :title="isReadonly ? '子件替代料查看' : '子件替代料配置'" width="860px" append-to-body>
      <div class="mb-3 flex items-center justify-between">
        <span class="text-xs text-gray-500">支持设置优先级、换算比例、替代类型（完全/部分）、替代组号及启停状态</span>
        <el-button v-if="!isReadonly" type="primary" size="small" :icon="Plus" @click="addSubstituteRow">添加替代料</el-button>
      </div>
      <el-table :data="subDraft" border size="small">
        <el-table-column label="替代物料" min-width="210">
          <template #default="{ row }">
            <el-select v-model="row.subItemId" filterable :disabled="isReadonly" size="small" class="w-full">
              <el-option
                v-for="it in allItems"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="换算比例" width="95">
          <template #default="{ row }">
            <el-input v-model="row.conversionRate" :disabled="isReadonly" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="优先级" width="82">
          <template #default="{ row }">
            <el-input-number v-model="row.priority" :min="1" :disabled="isReadonly" size="small" controls-position="right" class="w-full" />
          </template>
        </el-table-column>
        <el-table-column label="替代类型" width="105">
          <template #default="{ row }">
            <el-select v-model="row.subType" :disabled="isReadonly" size="small" class="w-full">
              <el-option v-for="o in BOM_SUB_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="替代组" width="85">
          <template #default="{ row }">
            <el-input v-model="row.groupNo" :disabled="isReadonly" size="small" placeholder="G1" />
          </template>
        </el-table-column>
        <el-table-column label="状态" width="85">
          <template #default="{ row }">
            <el-select v-model="row.status" :disabled="isReadonly" size="small" class="w-full">
              <el-option v-for="o in BOM_SUB_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="备注" min-width="110">
          <template #default="{ row }">
            <el-input v-model="row.remark" :disabled="isReadonly" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="!isReadonly" label="操作" width="54" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="subDraft.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="subDialogVisible = false">{{ isReadonly ? '关闭' : '取消' }}</el-button>
        <el-button v-if="!isReadonly" type="primary" @click="saveSubstitutes">确定</el-button>
      </template>
    </el-dialog>
  </el-drawer>
</template>
