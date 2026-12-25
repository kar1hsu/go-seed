import { watch } from 'vue'
import {
  isNavigationFailure,
  NavigationFailureType,
  type RouteLocationNormalized,
  type RouteLocationRaw,
  type Router,
} from 'vue-router'
import type { useAuthStore } from '../features/auth/store'
import { APIError } from '../lib/http'
import { authMessage } from '../features/auth/store'
import { presentationGroups } from './menu-layout'

type Auth = ReturnType<typeof useAuthStore>

function allowed(auth: Auth, path: string) {
  return presentationGroups(auth.navigation, auth.has).some((group) =>
    group.items.some((page) => page.path === path),
  )
}

// During navigation /auth/me updates the menu before the URL changes. Let the
// guard check the destination instead of redirecting from the previous page.
export function installAccessGuard(
  router: Router,
  auth: Auth,
  notify: (message: string) => void,
) {
  let pending: RouteLocationNormalized | undefined
  let changed = false
  const redirects = new WeakMap<RouteLocationNormalized, RouteLocationRaw>()
  router.beforeEach(async (to) => {
    pending = to
    const result = await guard(to, auth, notify)
    if (typeof result === 'boolean') return result
    // Vue Router checks for superseded visits after beforeEach. Returning a
    // redirect here would bypass that check, even on a repeated click.
    redirects.set(to, result)
  })
  router.beforeResolve((to) => redirects.get(to))
  function settled(to: RouteLocationNormalized, duplicate = false) {
    if (
      !pending ||
      (!duplicate && pending !== to && pending !== to.redirectedFrom)
    )
      return
    pending = undefined
    // A prompt can cancel a navigation after the permissions have changed.
    if (changed && to.name !== 'forbidden') checkCurrent()
    changed = false
  }
  router.afterEach((to, _, failure) => {
    // A click on the current route cancels a pending visit without beforeEach.
    settled(to, isNavigationFailure(failure, NavigationFailureType.duplicated))
  })
  router.onError((_, to) => settled(to))
  function checkCurrent() {
    const current = router.currentRoute.value
    if (
      auth.admin &&
      current.name === 'workspace' &&
      !allowed(auth, current.path)
    )
      void router.replace('/forbidden')
  }
  watch([() => auth.navigation, () => auth.permissions], () => {
    if (pending) changed = true
    else checkCurrent()
  })
}

export async function guard(
  to: RouteLocationNormalized,
  auth: Auth,
  notify: (message: string) => void,
) {
  await auth.restore()
  if (to.name === 'login') return auth.admin ? '/' : true
  if (!to.meta.requiresAuth) return true
  if (!auth.admin) return { path: '/login', query: { redirect: to.fullPath } }
  try {
    await auth.current()
    if (!auth.admin)
      return {
        path: '/login',
        query: { redirect: to.fullPath, reason: 'expired' },
      }
    if (to.name !== 'forbidden' && !allowed(auth, to.path)) return '/forbidden'
  } catch (error) {
    auth.connectionError = authMessage(error)
    if (error instanceof APIError && error.code === 100401) {
      auth.clear()
      return {
        path: '/login',
        query: { redirect: to.fullPath, reason: 'expired' },
      }
    }
    notify(auth.connectionError)
    return false
  }
  return true
}
