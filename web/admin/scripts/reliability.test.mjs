import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false, ws: false },
  appType: 'custom',
})
try {
  const { randomUUID } = await server.ssrLoadModule('/src/lib/random.ts')
  const { validPassword } = await server.ssrLoadModule(
    '/src/features/auth/password.ts',
  )
  const { closeTabs } = await server.ssrLoadModule('/src/layouts/tabs.ts')
  await test('UUID fallback works without secure-context randomUUID', () => {
    const original = crypto.randomUUID
    Object.defineProperty(crypto, 'randomUUID', {
      value: undefined,
      configurable: true,
    })
    try {
      assert.match(
        randomUUID(),
        /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/,
      )
    } finally {
      Object.defineProperty(crypto, 'randomUUID', {
        value: original,
        configurable: true,
      })
    }
  })
  await test('admin password counts characters for the minimum and UTF-8 bytes for bcrypt', () => {
    for (const value of [
      '12345678',
      '中'.repeat(8),
      'a'.repeat(72),
      '中'.repeat(24),
    ])
      assert.ok(validPassword(value))
    for (const value of [
      '1234567',
      '中'.repeat(7),
      '🔷'.repeat(7),
      '中'.repeat(25),
      'a'.repeat(73),
      '1234567\0',
    ])
      assert.equal(validPassword(value), false)
  })
  await test('closing a background tab preserves an active page outside the tab list', () => {
    assert.equal(
      closeTabs(['/', '/a', '/b'], '/forbidden', '/a', 'close').active,
      '/forbidden',
    )
  })
  for (const [module, name] of [
    ['/src/composables/use-list.ts', 'useList'],
    ['/src/features/system/files/use-resource-list.ts', 'useResourceList'],
  ]) {
    const exports = await server.ssrLoadModule(module)
    await test(`${name} ignores pagination echoes and retains page/count after failure`, async () => {
      let calls = 0,
        resolve
      const pending = new Promise((done) => {
        resolve = done
      })
      let state
      const app = createSSRApp({
        setup() {
          state = exports[name](async () => {
            calls++
            return pending
          })
          return () => null
        },
      })
      await renderToString(app)
      state.query.page = 3
      const first = state.load()
      const duplicate = state.onPageChange()
      assert.equal(calls, 1)
      resolve({ items: [1], total: 100 })
      await Promise.all([first, duplicate])
      assert.equal(state.query.page, 3)
      state.query.pageSize = 50
      await state.onPageChange()
      assert.equal(calls, 2)
      state.filters.keyword = 'test'
      state.search()
      state.onPageChange()
      assert.equal(calls, 3)
      assert.equal(state.query.page, 1)
      assert.equal(state.query.keyword, 'test')
      let broken
      await renderToString(
        createSSRApp({
          setup() {
            broken = exports[name](async () => {
              throw new Error('unavailable')
            })
            return () => null
          },
        }),
      )
      broken.query.page = 3
      broken.total.value = 100
      await broken.load()
      assert.equal(broken.query.page, 3)
      assert.equal(broken.total.value, 100)
      assert.ok(broken.error.value)
    })
    await test(`${name} jumps to the last page after bulk removal without walking every empty page`, async () => {
      const pages = []
      let state
      let remaining = 21
      await renderToString(
        createSSRApp({
          setup() {
            state = exports[name](async ({ page }) => {
              pages.push(page)
              return {
                items: remaining && page === 2 ? ['last'] : [],
                total: remaining,
              }
            })
            return () => null
          },
        }),
      )
      state.query.page = 100
      await state.load()
      await state.onPageChange()
      assert.deepEqual(pages, [100, 2])
      assert.equal(state.query.page, 2)
      assert.deepEqual(state.items.value, ['last'])
      remaining = 0
      await state.load()
      await state.onPageChange()
      assert.deepEqual(pages, [100, 2, 2])
      assert.equal(state.query.page, 1)
      assert.equal(state.total.value, 0)
      assert.deepEqual(state.items.value, [])
      assert.equal(state.loading.value, false)
    })
    await test(`${name} always fetches fresh rows after changes, even for identical in-flight queries`, async () => {
      let state
      const requests = []
      await renderToString(
        createSSRApp({
          setup() {
            state = exports[name](async (query) => {
              const pending = Promise.withResolvers()
              requests.push({ query, ...pending })
              return pending.promise
            })
            return () => null
          },
        }),
      )
      const beforeSave = state.load()
      const afterSave = state.load()
      assert.equal(requests.length, 2)
      assert.deepEqual(requests[0].query, requests[1].query)
      requests[1].resolve({ items: ['updated'], total: 1 })
      await afterSave
      requests[0].resolve({ items: ['stale'], total: 2 })
      await beforeSave
      assert.deepEqual(state.items.value, ['updated'])
      assert.equal(state.total.value, 1)
      assert.equal(state.loading.value, false)
      assert.equal(state.error.value, '')
    })
  }
} finally {
  await server.close()
}
