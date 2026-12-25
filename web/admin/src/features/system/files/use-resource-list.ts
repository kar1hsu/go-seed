import { reactive } from 'vue'
import { usePagePoll } from '../../../composables/use-page-poll'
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
  function search() {
    Object.assign(query, filters, { page: 1, keyword: filters.keyword.trim() })
    void list.load()
  }
  function reset() {
    Object.assign(filters, { keyword: '', status: '' })
    search()
  }
  if (poll)
    usePagePoll(5000, () => {
      if (!list.loading.value) void list.load()
    })
  return { ...list, filters, search, reset }
}
