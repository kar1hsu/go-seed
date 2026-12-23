import { onBeforeUnmount, onMounted, reactive } from 'vue'
import { usePagedList } from '../../../composables/use-paged-list'
import type { Query } from './api'
export function useResourceList<T>(
  request: (query: Query) => Promise<{ items: T[]; total: number }>,
  poll = false,
) {
  const query = reactive<Query>({
    page: 1,
    pageSize: 20,
    keyword: '',
    status: '',
  })
  const filters = reactive({ keyword: '', status: '' })
  const list = usePagedList(query, request)
  let timer: ReturnType<typeof setInterval> | undefined
  function search() {
    Object.assign(query, filters, { page: 1, keyword: filters.keyword.trim() })
    void list.load()
  }
  function reset() {
    Object.assign(filters, { keyword: '', status: '' })
    search()
  }
  onMounted(() => {
    if (poll)
      timer = setInterval(() => {
        if (!list.loading.value && document.visibilityState === 'visible')
          void list.load()
      }, 5000)
  })
  onBeforeUnmount(() => {
    clearInterval(timer)
  })
  return { ...list, filters, search, reset }
}
