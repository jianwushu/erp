<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { consumeAuthNotice } from '@/kernel/http'
import { useAuthStore } from '@/kernel/stores/auth'
import { formatDate } from '@/utils/time'
import { listPublicTenants, type PublicTenantOption } from '../api'

const props = defineProps<{
  payload?: { extra?: Record<string, any> }
}>()

const { t } = useI18n()
const auth = useAuthStore()

const tenantCfg = computed(() => auth.capabilities.config?.tenant || {})
const isSelectMode = computed(() => tenantCfg.value.loginMode !== 'domain')
const loading = ref(false)
const options = ref<PublicTenantOption[]>([])
const tenantCode = ref('')
const authNotice = ref('')

const selectedTenant = computed(() => options.value.find((o) => o.code === tenantCode.value) || null)
const selectedExpiredTip = computed(() => {
  const item = selectedTenant.value
  if (!item?.expired) return ''
  if (item.expireAt) {
    return t('tenant.login.expiredAlertWithDate', {
      name: item.name,
      date: formatDate(item.expireAt),
    })
  }
  return t('tenant.login.expiredAlert', { name: item.name })
})

watch(tenantCode, (val) => {
  if (props.payload?.extra) {
    props.payload.extra.tenantCode = (val || '').trim()
  }
})

onMounted(async () => {
  authNotice.value = consumeAuthNotice()
  if (!isSelectMode.value) return
  loading.value = true
  try {
    options.value = (await listPublicTenants()) || []
    const rawDef = tenantCfg.value.defaultCode || ''
    const def = rawDef === 'platform' ? '' : rawDef
    const firstActive = options.value.find((o) => !o.expired)
    if (def && options.value.some((o) => o.code === def)) {
      tenantCode.value = def
    } else if (firstActive) {
      tenantCode.value = firstActive.code
    } else if (options.value.length > 0) {
      tenantCode.value = options.value[0].code
    } else if (def) {
      tenantCode.value = def
    }
  } catch {
    if (tenantCfg.value.defaultCode && tenantCfg.value.defaultCode !== 'platform') {
      tenantCode.value = tenantCfg.value.defaultCode
    }
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div>
    <el-alert
      v-if="authNotice"
      :title="authNotice"
      type="warning"
      show-icon
      class="!mb-4"
      @close="authNotice = ''"
    />

    <el-form-item v-if="isSelectMode" :label="t('tenant.login.selectLabel')">
      <el-select
        v-model="tenantCode"
        :loading="loading"
        :placeholder="t('tenant.login.selectPlaceholder')"
        size="large"
        filterable
        class="w-full"
      >
        <el-option
          v-for="item in options"
          :key="item.code"
          :label="`${item.name} (${item.code})`"
          :value="item.code"
        >
          <div class="flex items-center justify-between gap-2 w-full">
            <span :class="item.expired ? 'text-slate-400' : ''">{{ item.name }} ({{ item.code }})</span>
            <el-tag v-if="item.expired" type="danger" size="small" effect="plain">
              {{ t('tenant.login.expiredTag') }}
            </el-tag>
          </div>
        </el-option>
      </el-select>
    </el-form-item>

    <el-alert
      v-if="isSelectMode && selectedExpiredTip"
      :title="selectedExpiredTip"
      type="error"
      :closable="false"
      show-icon
      class="!mb-4"
    />
  </div>
</template>
