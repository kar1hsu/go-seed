import type { Middleware } from 'openapi-fetch'
import type { useAuthStore } from './store'
import { APIError } from '../../lib/http'

const publicAuth = new Set([
  '/admin-api/v1/auth/login',
  '/admin-api/v1/auth/refresh',
  '/admin-api/v1/auth/logout',
])
const currentUser = '/admin-api/v1/auth/me'

export function authMiddleware(
  auth: ReturnType<typeof useAuthStore>,
  onExpired: () => void,
): Middleware {
  const checks = new WeakMap<Request, () => boolean>()
  function expireIfSignedOut(error: unknown) {
    if (error instanceof APIError && error.code === 100401 && !auth.admin)
      onExpired()
  }
  return {
    async onRequest({ request }) {
      const path = new URL(request.url).pathname
      if (path === currentUser) checks.set(request, auth.captureSession())
      if (!['GET', 'HEAD'].includes(request.method))
        request.headers.set('X-CSRF', '1')
      if (
        !publicAuth.has(path) &&
        path !== '/admin-api/v1/system/ping' &&
        !request.headers.has('Authorization')
      ) {
        try {
          request.headers.set(
            'Authorization',
            `Bearer ${await auth.ensureAccess()}`,
          )
        } catch (error) {
          expireIfSignedOut(error)
          throw error
        }
      }
      return request
    },
    async onResponse({ request, response }) {
      const path = new URL(request.url).pathname
      const currentToken =
        request.headers.get('Authorization') === `Bearer ${auth.accessToken}`
      const check = checks.get(request)
      if (
        response.status === 401 &&
        !publicAuth.has(path) &&
        auth.accessToken &&
        (check ? check() : currentToken)
      ) {
        // A concurrent request may already have rotated the token. Only a
        // /me check from this login may use that replacement directly.
        const sameSession = check ?? auth.captureSession()
        if (currentToken && !(await auth.recover(auth.accessToken))) {
          if (!auth.admin) onExpired()
          return response
        }
        if (!sameSession()) return response
        if (['GET', 'HEAD'].includes(request.method)) {
          const retry = new Request(request, { headers: request.headers })
          retry.headers.set('Authorization', `Bearer ${auth.accessToken}`)
          const retryToken = auth.accessToken
          const result = await fetch(retry, {
            credentials: 'same-origin',
            signal: AbortSignal.any([
              request.signal,
              AbortSignal.timeout(5000),
            ]),
          })
          if (
            result.status === 401 &&
            sameSession() &&
            retryToken === auth.accessToken
          ) {
            auth.clear()
            onExpired()
          }
          return result
        }
        // Mutations are never repeated automatically: the user can retry explicitly.
      }
      if (
        response.status === 403 &&
        auth.admin &&
        currentToken &&
        path !== currentUser
      )
        void auth.current().catch(expireIfSignedOut)
      return response
    },
  }
}
