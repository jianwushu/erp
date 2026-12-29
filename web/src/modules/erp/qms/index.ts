import type { LocaleGlobLoaders } from '@/kernel/i18n'
import type { ViewLoader } from '@/kernel/module'

export default {
  name: 'qms',
  locales: import.meta.glob('./locales/*.ts') as LocaleGlobLoaders,
  views: {
    'qms/iqc/index': () => import('./views/iqc/index.vue'),
    'qms/iqc-items/index': () => import('./views/iqc-items/index.vue'),
  } satisfies Record<string, ViewLoader>,
}
