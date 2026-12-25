import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createPinia, setActivePinia } from 'pinia'

// Load the real TypeScript store without introducing a second test runtime.
const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false, ws: false },
  appType: 'custom',
})
try {
  const { useAuthStore } = await server.ssrLoadModule(
    '/src/features/auth/store.ts',
  )
  const { authMiddleware } = await server.ssrLoadModule(
    '/src/features/auth/middleware.ts',
  )
  const { api } = await server.ssrLoadModule('/src/lib/http.ts')
  const clientGet = api.GET
  const profile = (id) => ({
    id,
    username: `admin_${id}`,
    displayName: `Admin ${id}`,
  })
  const ok = (data) => ({
    data: { data },
    response: new Response('', { status: 200 }),
  })
  const current = (id, version, permissions) =>
    ok({
      admin: profile(id),
      policyVersion: version,
      permissions,
      roles: [],
      superAdmin: false,
    })
  let token = 0
  api.POST = async (_, request) =>
    ok({
      admin: profile(request.body.username),
      accessToken: `token-${++token}`,
      expiresAt: new Date(Date.now() + 900_000).toISOString(),
    })
  const login = async (auth) => auth.login('1', 'test-only')
  function deferred() {
    let resolve
    const promise = new Promise((done) => {
      resolve = done
    })
    return { promise, resolve }
  }
  async function pending(auth, responses) {
    let received
    const started = new Promise((done) => {
      received = done
    })
    api.GET = () => {
      received()
      return responses.promise
    }
    const operation = auth.current()
    await started
    return { operation }
  }
  await test('a delayed current-user response cannot resurrect a signed-out session', async () => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    const response = deferred()
    const { operation } = await pending(auth, response)
    auth.clear()
    response.resolve(current('1', '10', ['system.user.read']))
    await operation
    assert.equal(auth.admin, null)
    assert.deepEqual(auth.permissions, [])
  })
  await test('an old account response and its 401 cannot replace a new login', async () => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    const oldToken = auth.accessToken
    const response = deferred()
    const { operation } = await pending(auth, response)
    await auth.login('2', 'test-only')
    response.resolve(current('1', '10', ['system.user.read']))
    await operation
    let expired = 0
    const middleware = authMiddleware(auth, () => {
      expired++
    })
    await middleware.onResponse({
      request: new Request('http://test/admin-api/v1/auth/me', {
        headers: { Authorization: `Bearer ${oldToken}` },
      }),
      response: new Response('', { status: 401 }),
    })
    assert.equal(auth.admin.id, '2')
    assert.equal(expired, 0)
    const originalPost = api.POST
    api.POST = async () => ({ response: new Response('', { status: 401 }) })
    await middleware.onResponse({
      request: new Request('http://test/admin-api/v1/auth/me', {
        headers: { Authorization: `Bearer ${auth.accessToken}` },
      }),
      response: new Response('', { status: 401 }),
    })
    assert.equal(auth.admin, null)
    assert.equal(expired, 1)
    api.POST = originalPost
  })
  await test('an older poll cannot restore revoked permissions after a newer snapshot', async () => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    const stale = deferred()
    const first = await pending(auth, stale)
    api.GET = async () => current('1', '21', [])
    await auth.current()
    stale.resolve(current('1', '20', ['system.user.read']))
    await first.operation
    assert.equal(auth.policyVersion, '21')
    assert.equal(auth.has('system.user.read'), false)
  })
  await test('a delayed error and previous account grants cannot leak into a new session', async () => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    api.GET = async () => current('1', '14', ['system.role.read'])
    await auth.current()
    const result = Promise.withResolvers()
    const { operation } = await pending(auth, result)
    await auth.login('2', 'test-only')
    result.reject(new Error('old failure'))
    await operation
    assert.equal(auth.admin.id, '2')
    assert.equal(auth.policyVersion, '')
    assert.deepEqual(auth.permissions, [])
  })
  await test('a rotated cookie belonging to another administrator never replays a read as them', async (t) => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    t.mock.method(api, 'POST', async () =>
      ok({
        admin: profile('2'),
        accessToken: 'other',
        expiresAt: new Date(Date.now() + 900000).toISOString(),
      }),
    )
    const expired = t.mock.fn()
    const read = t.mock.method(globalThis, 'fetch', async () => new Response())
    const middleware = authMiddleware(auth, expired)
    await middleware.onResponse({
      request: new Request('http://test/admin-api/v1/system/users', {
        headers: { Authorization: 'Bearer ' + auth.accessToken },
      }),
      response: new Response('', { status: 401 }),
    })
    assert.equal(read.mock.callCount(), 0)
    assert.equal(expired.mock.callCount(), 1)
    assert.equal(auth.admin, null)
  })
  await test('a 403 access check reports an expired session when the cookie changed accounts', async (t) => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    t.mock.method(api, 'POST', async (path) => {
      const id = path.endsWith('/login') ? '1' : '2'
      return ok({
        admin: profile(id),
        accessToken: 'token-' + id,
        expiresAt: new Date(Date.now() + 10_000).toISOString(),
      })
    })
    await login(auth)
    const check = t.mock.method(auth, 'current')
    const expired = t.mock.fn()
    const middleware = authMiddleware(auth, expired)
    const request = new Request('http://test/admin-api/v1/system/users', {
      headers: { Authorization: 'Bearer ' + auth.accessToken },
    })
    await middleware.onResponse({
      request,
      response: new Response(null, { status: 403 }),
    })
    assert.equal(check.mock.callCount(), 1)
    await assert.rejects(check.mock.calls[0].result, { code: 100401 })
    assert.equal(auth.admin, null)
    assert.equal(expired.mock.callCount(), 1)
  })
  for (const scenario of ['rotation', 'second rotation', 'new login']) {
    await test(`a late /me 401 after ${scenario} respects the current login and the single retry limit`, async (t) => {
      const { guard } = await server.ssrLoadModule('/src/router/guard.ts')
      setActivePinia(createPinia())
      const auth = useAuthStore()
      await login(auth)
      const first = auth.accessToken
      const expired = t.mock.fn()
      const middleware = authMiddleware(auth, expired)
      api.use(middleware)
      t.after(() => api.eject(middleware))
      // Exercise the real client, including the middleware's direct fetch retry.
      t.mock.method(api, 'GET', (path, params) =>
        clientGet(path, { ...params, baseUrl: 'http://test' }),
      )
      let rotations = 0
      const post = api.POST
      t.mock.method(api, 'POST', async (path, params) => {
        if (!path.endsWith('/refresh')) return post(path, params)
        return ok({
          admin: profile('1'),
          accessToken: 'rotated-' + ++rotations,
          expiresAt: new Date(Date.now() + 900_000).toISOString(),
        })
      })
      const reads = []
      const rejected = () => Response.json({ code: 100401 }, { status: 401 })
      t.mock.method(globalThis, 'fetch', async (request) => {
        reads.push(request.headers.get('Authorization'))
        if (reads.length === 1) {
          if (scenario === 'new login') await login(auth)
          else await auth.recover(first)
          return rejected()
        }
        if (scenario === 'second rotation') {
          await auth.recover(auth.accessToken)
          return rejected()
        }
        return Response.json(current('1', '24', []).data)
      })
      const result = await guard(
        {
          name: 'workspace',
          path: '/users',
          fullPath: '/users',
          meta: { requiresAuth: true },
        },
        auth,
        () => {},
      )
      assert.equal(auth.admin.id, '1')
      assert.notEqual(auth.accessToken, first)
      assert.equal(expired.mock.callCount(), 0)
      if (scenario === 'new login') {
        assert.deepEqual(reads, ['Bearer ' + first])
        assert.equal(auth.policyVersion, '')
      } else {
        assert.deepEqual(reads, ['Bearer ' + first, 'Bearer rotated-1'])
        if (scenario === 'second rotation') {
          assert.equal(result, false)
          assert.equal(auth.accessToken, 'rotated-2')
        } else {
          assert.equal(auth.policyVersion, '24')
          assert.equal(result, '/forbidden')
          assert.equal(rotations, 1)
        }
      }
    })
  }
  await test('a superseded refresh cannot expire a later login or retry the previous read', async (t) => {
    // Browsers with Web Locks serialize these two cookie operations. Exercise
    // the fallback where another login can complete before the old refresh.
    t.mock.getter(navigator, 'locks', () => undefined)
    setActivePinia(createPinia())
    const auth = useAuthStore()
    const original = api.POST
    const refresh = Promise.withResolvers()
    t.mock.method(api, 'POST', (path, params) =>
      path.endsWith('/refresh') ? refresh.promise : original(path, params),
    )
    await login(auth)
    const expired = t.mock.fn()
    const middleware = authMiddleware(auth, expired)
    const retry = t.mock.method(globalThis, 'fetch', async () => new Response())
    const failed = middleware.onResponse({
      request: new Request('http://test/admin-api/v1/system/users', {
        headers: { Authorization: 'Bearer ' + auth.accessToken },
      }),
      response: new Response('', { status: 401 }),
    })
    auth.accessToken = ''
    const checking = auth.current()
    await auth.login('2', 'test-only')
    refresh.resolve({ response: new Response(null, { status: 401 }) })
    await Promise.all([checking, failed])
    assert.equal(auth.admin.id, '2')
    assert.equal(expired.mock.callCount(), 0)
    assert.equal(retry.mock.callCount(), 0)
  })
  await test('signout resets probe results and ignores both late success and late failure', async (t) => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    const { useDashboardStore } = await server.ssrLoadModule(
      '/src/features/dashboard/store.ts',
    )
    const dashboard = useDashboardStore()
    const ping = (traceId) => ({
      data: { code: 0, traceId, data: { service: 'system', version: '1' } },
      response: new Response(),
    })
    const next = []
    t.mock.method(api, 'GET', () => next.shift())
    for (const failure of [false, true]) {
      await login(auth)
      next.push(ping('first'))
      await dashboard.refresh()
      assert.equal(dashboard.records.length, 1)
      const stale = Promise.withResolvers()
      const fresh = Promise.withResolvers()
      next.push(stale.promise, fresh.promise)
      const previous = dashboard.refresh()
      auth.clear()
      assert.equal(dashboard.result, null)
      assert.equal(dashboard.checkedAt, '')
      assert.equal(dashboard.latency, 0)
      assert.equal(dashboard.loading, false)
      await auth.login('2', 'test-only')
      const active = dashboard.refresh()
      if (failure) stale.reject(new Error('late'))
      else stale.resolve(ping('late'))
      await previous
      assert.equal(dashboard.loading, true)
      assert.equal(dashboard.error, '')
      assert.deepEqual(dashboard.records, [])
      fresh.resolve(ping('second'))
      await active
      assert.deepEqual(
        dashboard.records.map((r) => r.traceId),
        ['second'],
      )
    }
  })
  await test('temporary route errors preserve the session and cancel navigation', async () => {
    const { guard } = await server.ssrLoadModule('/src/router/guard.ts')
    const { APIError } = await server.ssrLoadModule('/src/lib/http.ts')
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    api.GET = async () => {
      throw new APIError('unavailable', 100503)
    }
    let notice = ''
    const to = {
      name: 'members',
      fullPath: '/member/users?page=2',
      meta: { requiresAuth: true },
    }
    assert.equal(
      await guard(to, auth, (value) => {
        notice = value
      }),
      false,
    )
    assert.ok(auth.admin)
    assert.ok(notice)
    api.GET = async () => {
      throw new APIError('expired', 100401)
    }
    assert.equal((await guard(to, auth, () => {})).query.redirect, to.fullPath)
    assert.equal(auth.admin, null)
  })
  await test('server Date controls expiry even when the client clock is slow', async () => {
    const originalPost = api.POST
    let refreshes = 0
    const now = Date.now()
    api.POST = async (path) => {
      if (path.endsWith('/refresh')) refreshes++
      return {
        data: {
          data: {
            admin: profile('1'),
            accessToken: 'clock-token',
            expiresAt: new Date(now + 10_000).toISOString(),
          },
        },
        response: new Response('', {
          headers: { Date: new Date(now).toUTCString() },
        }),
      }
    }
    const originalNow = Date.now
    Date.now = () => now - 3600_000
    try {
      setActivePinia(createPinia())
      const auth = useAuthStore()
      await login(auth)
      await auth.ensureAccess()
      assert.equal(refreshes, 1)
    } finally {
      Date.now = originalNow
      api.POST = originalPost
    }
  })
  await test('lost refresh response retries with the same random key and late refresh cannot restore logout', async () => {
    const originalPost = api.POST
    setActivePinia(createPinia())
    const auth = useAuthStore()
    const keys = []
    api.POST = async (path, req) => {
      assert.equal(req.params.header['X-CSRF'], '1')
      keys.push(req.params.header['X-Refresh-Key'])
      throw new TypeError('network lost')
    }
    await assert.rejects(auth.ensureAccess())
    await assert.rejects(auth.ensureAccess())
    assert.equal(keys[0], keys[1])
    assert.equal(keys[0].length, 43)
    const wait = deferred()
    api.POST = () => wait.promise
    const operation = auth.ensureAccess()
    await new Promise((resolve) => setImmediate(resolve))
    auth.clear()
    wait.resolve(
      ok({
        admin: profile('1'),
        accessToken: 'late',
        expiresAt: new Date(Date.now() + 900_000).toISOString(),
      }),
    )
    await assert.rejects(operation)
    assert.equal(auth.admin, null)
    api.POST = originalPost
  })
  await test('401 recovery retries reads once but never repeats writes', async () => {
    const originalPost = api.POST
    const originalFetch = globalThis.fetch
    setActivePinia(createPinia())
    const auth = useAuthStore()
    await login(auth)
    api.POST = async () =>
      ok({
        admin: profile('1'),
        accessToken: 'renewed',
        expiresAt: new Date(Date.now() + 900_000).toISOString(),
      })
    let reads = 0
    globalThis.fetch = async (req) => {
      reads++
      assert.equal(req.headers.get('Authorization'), 'Bearer renewed')
      return new Response('{}', { status: 200 })
    }
    const middleware = authMiddleware(auth, () =>
      assert.fail('valid refresh must not sign out'),
    )
    const req = (method) =>
      new Request('http://test/admin-api/v1/system/users', {
        method,
        headers: { Authorization: `Bearer ${auth.accessToken}` },
      })
    try {
      assert.equal(
        (
          await middleware.onResponse({
            request: req('GET'),
            response: new Response('', { status: 401 }),
          })
        ).status,
        200,
      )
      await middleware.onResponse({
        request: req('POST'),
        response: new Response('', { status: 401 }),
      })
      assert.equal(reads, 1)
    } finally {
      api.POST = originalPost
      globalThis.fetch = originalFetch
    }
  })
} finally {
  await server.close()
}
