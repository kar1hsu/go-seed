import { reactive } from 'vue'
import type { Query } from '../lib/list-query'
import { usePagedList } from './use-paged-list'

export function useList<T>(
  request: (
    query: Query,
    current: () => boolean,
  ) => Promise<{ items: T[]; total: number }>,
) {
  const query = reactive<Query>({
    page: 1,
    pageSize: 20,
    keyword: '',
    enabled: 'all',
  })
  const filters = reactive({ keyword: '', enabled: 'all' as Query['enabled'] })
  const list = usePagedList(query, request)
  function search() {
    Object.assign(query, filters, { keyword: filters.keyword.trim(), page: 1 })
    void list.load()
  }
  function reset() {
    filters.keyword = ''
    filters.enabled = 'all'
    search()
  }
  return { ...list, filters, search, reset }
}
