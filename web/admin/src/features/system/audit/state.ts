import {
  requestFailure,
  type Notice,
} from '../../../components/request-failure'
import { reactive, ref, shallowRef } from 'vue'
import {
  auditAPI,
  type AuditLog,
  type AuditDetail,
  type AuditAction,
  type AuditQuery,
} from './api'

// Responses from an older query, closed dialog or disposed page must never restore stale data.
export function createAuditState(request = auditAPI) {
  const query = reactive<AuditQuery>({
    page: 1,
    pageSize: 20,
    keyword: '',
    action: '',
    actorId: '',
    traceId: '',
    from: '',
    to: '',
  })
  const items = shallowRef<AuditLog[]>([])
  const actions = shallowRef<AuditAction[]>([])
  const total = ref(0)
  const loading = ref(false)
  const error = ref<Notice>('')
  const detail = shallowRef<AuditDetail | null>(null)
  const detailLoading = ref(false)
  const detailError = ref<Notice>('')
  const selectedId = ref('')
  let listSequence = 0
  let detailSequence = 0
  let pending: Promise<void> | undefined
  let pendingKey = ''
  function load(): Promise<void> {
    const key = JSON.stringify(query)
    if (pending && key === pendingKey) return pending
    pendingKey = key
    const operation = performLoad().finally(() => {
      if (pending === operation) pending = undefined
    })
    pending = operation
    return operation
  }
  async function performLoad() {
    const attempt = ++listSequence
    loading.value = true
    error.value = ''
    try {
      const data = await request.list({ ...query })
      if (attempt !== listSequence) return
      items.value = data.items
      actions.value = data.actions
      total.value = data.total
    } catch (cause) {
      if (attempt !== listSequence) return
      items.value = []
      total.value = 0
      error.value = requestFailure(cause)
    } finally {
      if (attempt === listSequence) loading.value = false
    }
  }
  async function open(id: string) {
    const attempt = ++detailSequence
    selectedId.value = id
    detail.value = null
    detailError.value = ''
    detailLoading.value = true
    try {
      const data = await request.detail(id)
      if (attempt === detailSequence) detail.value = data
    } catch (cause) {
      if (attempt === detailSequence) detailError.value = requestFailure(cause)
    } finally {
      if (attempt === detailSequence) detailLoading.value = false
    }
  }
  function close() {
    detailSequence++
    selectedId.value = ''
    detail.value = null
    detailLoading.value = false
    detailError.value = ''
  }
  // Keep the previous total on interruption so the pager retains its page.
  function invalidate() {
    listSequence++
    pending = undefined
    loading.value = false
    close()
  }
  function clear() {
    invalidate()
    actions.value = []
    items.value = []
    total.value = 0
    error.value = ''
  }
  return {
    query,
    items,
    actions,
    total,
    loading,
    error,
    detail,
    detailLoading,
    detailError,
    selectedId,
    load,
    open,
    close,
    invalidate,
    clear,
  }
}
