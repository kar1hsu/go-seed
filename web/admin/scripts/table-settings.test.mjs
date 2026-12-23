import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createSSRApp, effectScope, h } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { renderToString } from 'vue/server-renderer'
import { ID_INJECTION_KEY, ZINDEX_INJECTION_KEY } from 'element-plus'
import vue from '@vitejs/plugin-vue'
import { createServer } from 'vite'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  plugins: [vue()],
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false, ws: false },
  appType: 'custom',
})
const columns = [
  { key: 'name', label: '配置', minWidth: 220, required: true },
  { key: 'type', label: '类型', width: 95 },
  { key: 'description', label: '说明', minWidth: 180 },
]
function setup(t) {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const values = new Map()
  const scope = effectScope()
  setActivePinia(createPinia())
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key) => values.get(key) ?? null,
      setItem: (key, value) => values.set(key, value),
      removeItem: (key) => values.delete(key),
    },
  })
  t.after(() => {
    scope.stop()
    if (descriptor)
      Object.defineProperty(globalThis, 'localStorage', descriptor)
    else delete globalThis.localStorage
  })
  return { values, scope }
}

try {
  const { preferenceKey, readPreferences, useTableSettings } =
    await server.ssrLoadModule('/src/components/table-settings.ts')
  const { useAuthStore } = await server.ssrLoadModule(
    '/src/features/auth/store.ts',
  )

  await test('table choices follow the current administrator and page and never store row data', (t) => {
    const { values, scope } = setup(t)
    const auth = useAuthStore()
    const table = scope.run(() => useTableSettings('settings', columns))
    table.setCompact(true)
    assert.equal(values.size, 0)
    auth.admin = { id: '1', username: 'first' }
    assert.equal(table.choice.compact, false)
    table.toggle(columns[0])
    table.toggle(columns[2])
    table.setCompact(true)
    table.resize(176, 95, { columnKey: 'type' })
    table.resize(500, 120, { columnKey: 'actions' })
    assert.deepEqual(
      table.visible.map((c) => c.key),
      ['name', 'type'],
    )
    assert.deepEqual(JSON.parse(values.get(preferenceKey('1', 'settings'))), {
      hidden: ['description'],
      compact: true,
      widths: { type: 176 },
    })
    const roles = scope.run(() => useTableSettings('roles', columns))
    assert.equal(roles.visible.length, 3)
    assert.equal(roles.choice.compact, false)
    auth.admin = { id: '2' }
    assert.equal(table.visible.length, 3)
    assert.equal(table.visible[1].width, 95)
    table.resize(194, 95, { columnKey: 'type' })
    auth.admin = { id: '1' }
    assert.equal(table.visible[1].width, 176)
    assert.ok(table.choice.compact)
    const beforeReset = table.revision
    table.reset()
    assert.ok(table.revision > beforeReset)
    assert.deepEqual(
      table.visible.map((c) => c.key),
      ['name', 'type', 'description'],
    )
    assert.equal(table.visible[1].width, 95)
    assert.equal(table.choice.compact, false)
    assert.equal(values.has(preferenceKey('1', 'settings')), false)
    auth.admin = { id: '2' }
    assert.equal(table.visible[1].width, 194)
  })

  await test('stale or malformed preferences cannot hide primary columns or break layout', (t) => {
    const { values, scope } = setup(t)
    useAuthStore().admin = { id: '9' }
    const key = preferenceKey('9', 'settings')
    values.set(key, '{')
    assert.deepEqual(readPreferences(columns, key), {
      compact: false,
      hidden: [],
      widths: {},
    })
    values.set(
      key,
      JSON.stringify({
        hidden: ['name', 'type', 'description', 'gone', 'type'],
        widths: { name: 15, type: 999999, description: '240', gone: 210 },
        compact: 'false',
      }),
    )
    const table = scope.run(() => useTableSettings('settings', columns))
    assert.deepEqual(table.choice, {
      compact: false,
      hidden: ['type', 'description'],
      widths: { name: 130, type: 900 },
    })
    assert.equal(table.visible.length, 1)
    assert.equal(table.visible[0].minWidth, 130)
    assert.equal(table.visible[0].width, undefined)
    table.toggle(columns[2])
    assert.equal(table.visible[0].width, 130)
    table.resize(Number.NaN, 130, { columnKey: 'name' })
    assert.equal(table.visible[0].width, 130)
    table.resize(100, 130, { columnKey: 'name' })
    table.resize(1000, 180, { columnKey: 'description' })
    assert.equal(table.visible[1].width, 900)
    assert.equal(table.visible[0].minWidth, 130)
  })

  await test('blocked browser storage does not stop in-memory edits or reset', (t) => {
    const { scope } = setup(t)
    useAuthStore().admin = { id: '1' }
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      get() {
        throw new Error('storage disabled')
      },
    })
    const table = scope.run(() => useTableSettings('settings', columns))
    table.toggle(columns[1])
    table.setCompact(true)
    assert.equal(table.visible.length, 2)
    table.reset()
    assert.equal(table.visible.length, 3)
    assert.equal(table.choice.compact, false)
  })

  await test('filter forms use submit and reset and only offer advanced filters when present', async () => {
    const FilterForm = (
      await server.ssrLoadModule('/src/components/FilterForm.vue')
    ).default
    const render = (slots) => {
      const app = createSSRApp({
        render: () => h(FilterForm, { loading: false }, slots),
      })
      app.provide(ID_INJECTION_KEY, { prefix: 1, current: 0 })
      app.provide(ZINDEX_INJECTION_KEY, { current: 0 })
      return renderToString(app)
    }
    const simple = await render({})
    assert.match(simple, /<button[^>]*type="submit"/)
    assert.match(simple, /<button[^>]*type="reset"/)
    assert.doesNotMatch(simple, /高级筛选/)
    const advanced = await render({
      advanced: () => h('input', { 'aria-label': 'Trace ID' }),
    })
    assert.match(advanced, /高级筛选/)
    assert.match(advanced, /aria-expanded="false"/)
    assert.match(advanced, /aria-label="Trace ID"/)
  })
} finally {
  await server.close()
}
