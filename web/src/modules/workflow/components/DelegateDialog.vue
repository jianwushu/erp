<script setup lang="ts">
import { ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Delete, Plus } from '@element-plus/icons-vue'
import {
  createDelegate,
  deleteDelegate,
  getOrgOptions,
  listMyDelegates,
  type UserOption,
  type WfDelegate,
} from '@/modules/workflow/api'

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const list = ref<WfDelegate[]>([])
const users = ref<UserOption[]>([])
const loading = ref(false)
const saving = ref(false)
const form = ref({
  delegateeId: '',
  defCode: '',
  range: [] as string[],
  remark: '',
})

async function load() {
  loading.value = true
  try {
    const [d, o] = await Promise.all([
      listMyDelegates(),
      users.value.length ? Promise.resolve({ users: users.value }) : getOrgOptions(),
    ])
    list.value = d || []
    users.value = o.users || []
  } finally {
    loading.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) load()
  },
)

async function addRule() {
  if (!form.value.delegateeId || form.value.range.length !== 2) {
    ElMessage.warning('请选择被委托人及生效时间段')
    return
  }
  saving.value = true
  try {
    await createDelegate({
      delegateeId: form.value.delegateeId,
      defCode: form.value.defCode.trim(),
      startAt: new Date(form.value.range[0]).toISOString(),
      endAt: new Date(form.value.range[1]).toISOString(),
      remark: form.value.remark.trim(),
    })
    ElMessage.success('代理规则已创建')
    form.value = { delegateeId: '', defCode: '', range: [], remark: '' }
    await load()
  } finally {
    saving.value = false
  }
}

async function removeRule(id: string) {
  await deleteDelegate(id)
  ElMessage.success('已删除')
  await load()
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    title="我的审批代理设置"
    width="680px"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div class="mb-4 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <el-select v-model="form.delegateeId" filterable placeholder="选择代理人" size="small">
          <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
        </el-select>
        <el-input v-model="form.defCode" placeholder="适用流程编码（留空表示全部）" size="small" />
        <el-date-picker
          v-model="form.range"
          type="datetimerange"
          value-format="YYYY-MM-DD HH:mm:ss"
          start-placeholder="开始时间"
          end-placeholder="结束时间"
          size="small"
          class="sm:col-span-2 !w-full"
        />
      </div>
      <div class="mt-2 flex items-center justify-between gap-2">
        <el-input v-model="form.remark" placeholder="备注（如休假代审）" size="small" class="flex-1" />
        <el-button size="small" type="primary" :icon="Plus" :loading="saving" @click="addRule">添加代理</el-button>
      </div>
    </div>

    <el-table v-loading="loading" :data="list" size="small" border>
      <el-table-column prop="delegateeName" label="代理人" width="110" />
      <el-table-column label="适用范围" width="120">
        <template #default="{ row }">{{ row.defCode || '全部流程' }}</template>
      </el-table-column>
      <el-table-column label="生效时间">
        <template #default="{ row }">
          {{ row.startAt?.slice(0, 16).replace('T', ' ') }} ~ {{ row.endAt?.slice(0, 16).replace('T', ' ') }}
        </template>
      </el-table-column>
      <el-table-column prop="remark" label="备注" width="120" show-overflow-tooltip />
      <el-table-column label="操作" width="70" align="center">
        <template #default="{ row }">
          <el-button size="small" text type="danger" :icon="Delete" @click="removeRule(row.id)" />
        </template>
      </el-table-column>
    </el-table>
  </el-dialog>
</template>
