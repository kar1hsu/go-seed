import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createSSRApp, ref } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createServer } from 'vite'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false },
  appType: 'custom',
})
try {
  const base = '/src/features/system/settings/'
  const { useDictionaryOptions } = await server.ssrLoadModule(
    base + 'use-dictionary-options.ts',
  )
  const { settings } = await server.ssrLoadModule(base + 'api.ts')
  const language = { id: '1', code: 'language', enabled: true }
  const status = { id: '2', code: 'status', enabled: true }
  const detail = (record, value) => ({
    record,
    items: [
      { value, enabled: true },
      { value: 'hidden', enabled: false },
    ],
  })
  async function mount(code = '', value = '') {
    const model = { code: ref(code), value: ref(value) }
    let state
    await renderToString(
      createSSRApp({
        setup() {
          state = useDictionaryOptions(model.code, model.value, () => {})
          return () => null
        },
      }),
    )
    await state.load()
    return { ...model, ...state }
  }

  await test('changing a dictionary uses the event value before the parent model updates', async (t) => {
    t.mock.method(settings, 'dictionaries', async () => ({
      items: [language, status],
      total: 2,
    }))
    let finish
    t.mock.method(settings, 'dictionary', (id) =>
      id === language.id
        ? new Promise((resolve) => {
            finish = () => resolve(detail(language, 'en'))
          })
        : Promise.resolve(detail(status, '0')),
    )
    const state = await mount()
    const delayed = state.changeDictionary('language')
    state.code.value = 'language'
    state.value.value = 'en'
    const current = state.changeDictionary('status')
    assert.equal(state.value.value, '')
    state.code.value = 'status'
    await current
    assert.equal(state.ready.value, false)
    state.value.value = '0'
    assert.equal(state.ready.value, true)
    finish()
    await delayed
    assert.deepEqual(
      state.options.value.map((item) => item.value),
      ['0'],
    )
    assert.equal(state.ready.value, true)
  })

  await test('editing loads later pages and rejects a disabled or stale option', async (t) => {
    const pages = []
    t.mock.method(settings, 'dictionaries', async ({ page, enabled }) => {
      assert.equal(enabled, 'enabled')
      pages.push(page)
      return { items: [page === 1 ? language : status], total: 101 }
    })
    t.mock.method(settings, 'dictionary', async () => detail(status, '0'))
    const state = await mount('status', 'hidden')
    assert.deepEqual(pages, [1, 2])
    assert.equal(state.ready.value, false)
    state.value.value = '0'
    assert.equal(state.ready.value, true)
    await state.changeDictionary('gone')
    assert.ok(state.error.value)
    assert.equal(state.ready.value, false)
  })
} finally {
  await server.close()
}
