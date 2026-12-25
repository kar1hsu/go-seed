import { ref, shallowRef } from 'vue'
import { requestFailure, type Notice } from '../components/request-failure'
import { usePageLoad } from './use-page-load'

export function usePagedList<T, Q extends { page: number; pageSize: number }>(
  query: Q,
  request: (
    query: Q,
    current: () => boolean,
  ) => Promise<{ items: T[]; total: number }>,
) {
  const items = shallowRef<T[]>([])
  const total = ref(0)
  const loading = ref(false)
  const error = ref<Notice>('')
  let sequence = 0
  let previousQuery = ''
  const load = usePageLoad(loading, read, () => {
    sequence++
    loading.value = false
  })

  // Updating the page from search/reset or a deletion also fires the pager's
  // change event. Only ignore that echo. Saves, retries and permission changes
  // must fetch fresh rows even if a request for the same filters is in flight.
  function onPageChange() {
    if (previousQuery !== JSON.stringify(query)) return load()
  }
  async function read(): Promise<void> {
    const attempt = ++sequence
    const current = () => sequence === attempt
    previousQuery = JSON.stringify(query)
    loading.value = true
    error.value = ''
    try {
      const result = await request({ ...query }, current)
      if (!current()) return
      items.value = result.items
      total.value = result.total
      const lastPage = Math.max(1, Math.ceil(result.total / query.pageSize))
      if (!result.items.length && query.page > lastPage) {
        query.page = lastPage
        // An empty collection needs no second request. Suppress the pager echo.
        if (result.total === 0) previousQuery = JSON.stringify(query)
        else await load()
      }
    } catch (cause) {
      if (current()) {
        items.value = []
        error.value = requestFailure(cause)
      }
    } finally {
      if (current()) loading.value = false
    }
  }
  return { query, items, total, loading, error, load, onPageChange }
}
