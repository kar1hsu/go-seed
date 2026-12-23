import { h, inject, onScopeDispose, watch } from 'vue'
import { routerKey } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { useAuthStore } from '../features/auth/store'

type Action = {
  permission: string
  title: string
  message: string
  confirmButtonText: string
  type?: 'info' | 'warning'
  valid?: () => boolean
}

// Element Plus mounts message boxes outside the page. Cancel only this
// instance if the action loses its page, actor or authorization.
export function useActionConfirm(readPermission: string) {
  const auth = useAuthStore()
  const router = inject(routerKey, null)
  let disposed = false
  let pending: (() => void) | undefined
  onScopeDispose(() => {
    disposed = true
    pending?.()
  })

  return async function confirmAction(action: Action) {
    const owner = auth.admin?.id
    const route = router?.currentRoute.value
    const allowed = () =>
      !disposed &&
      auth.admin?.id === owner &&
      router?.currentRoute.value === route &&
      auth.has(readPermission) &&
      auth.has(action.permission) &&
      (action.valid?.() ?? true)
    if (!owner || pending || !allowed()) return false

    let cancelled = false
    let dismiss: (() => void) | undefined
    pending = () => {
      if (cancelled) return
      cancelled = true
      dismiss?.()
    }
    const stop = watch(
      allowed,
      (ok) => {
        if (!ok) pending?.()
      },
      { flush: 'sync' },
    )
    try {
      const result = await ElMessageBox.confirm(
        ({ cancel }) => {
          // The slot may render one tick after the page was disposed.
          if (cancelled && !dismiss) queueMicrotask(cancel)
          dismiss = cancel
          return h('span', action.message)
        },
        action.title,
        {
          type: action.type,
          confirmButtonText: action.confirmButtonText,
          cancelButtonText: '取消',
          closeOnHashChange: false,
        },
      )
      return result === 'confirm' && !cancelled && allowed()
    } catch {
      return false
    } finally {
      stop()
      pending = undefined
    }
  }
}
