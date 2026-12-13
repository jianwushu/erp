import { reactive, ref } from 'vue'

export interface PageResult<T> {
  list: T[]
  total: number
}

export function useTable<T, Q extends Record<string, any> = Record<string, any>>(
  fetcher: (params: Q & { page: number; pageSize: number }) => Promise<PageResult<T>>,
  initQuery: Q = {} as Q,
) {
  const loading = ref(false)
  const list = ref<T[]>([]) as { value: T[] }
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(20)
  const query = reactive<Q>({ ...initQuery })

  async function load() {
    loading.value = true
    try {
      const res = await fetcher({ ...(query as Q), page: page.value, pageSize: pageSize.value })
      list.value = res?.list || []
      total.value = res?.total || 0
    } finally {
      loading.value = false
    }
  }

  function search() {
    page.value = 1
    return load()
  }

  function reset() {
    Object.assign(query, initQuery)
    page.value = 1
    return load()
  }

  return { loading, list, total, page, pageSize, query, load, search, reset }
}
