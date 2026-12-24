<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/kernel/stores/auth'
import { listPublicTenants, type PublicTenantOption } from '@/modules/tenant/api'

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

watch(tenantCode, (val) => {
  if (props.payload?.extra) {
    props.payload.extra.tenantCode = (val || '').trim()
  }
})

onMounted(async () => {
  if (!isSelectMode.value) return
  loading.value = true
  try {
    options.value = (await listPublicTenants()) || []
    const rawDef = tenantCfg.value.defaultCode || ''
    const def = rawDef === 'platform' ? '' : rawDef
    if (def && options.value.some((o) => o.code === def)) {
      tenantCode.value = def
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
      />
    </el-select>
  </el-form-item>
</template>
