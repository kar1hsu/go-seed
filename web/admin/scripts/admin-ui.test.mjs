import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readdir, readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { createSSRApp, effectScope, h } from 'vue'
import { ID_INJECTION_KEY, ZINDEX_INJECTION_KEY } from 'element-plus'
import { renderToString } from 'vue/server-renderer'
import vue from '@vitejs/plugin-vue'
import { createServer } from 'vite'
import { useMediaQuery } from '../src/composables/use-media-query.ts'

const src = new URL('../src/', import.meta.url)
test('responsive state follows the viewport only while the component is mounted', () => {
  const media = new EventTarget()
  media.matches = true
  const scope = effectScope()
  const original = globalThis.window
  globalThis.window = { matchMedia: () => media }
  try {
    const compact = scope.run(() => useMediaQuery('(max-width: 620px)'))
    assert.equal(compact.value, true)
    media.matches = false
    media.dispatchEvent(new Event('change'))
    assert.equal(compact.value, false)
    scope.stop()
    media.matches = true
    media.dispatchEvent(new Event('change'))
    assert.equal(compact.value, false)
  } finally {
    scope.stop()
    if (original === undefined) delete globalThis.window
    else globalThis.window = original
  }
})

test('pages reuse common dialogs and calendars, with colors defined in the theme', async () => {
  const files = await readdir(src, { recursive: true })
  for (const file of files.filter((file) => /\.(vue|css)$/.test(file))) {
    const body = await readFile(new URL(file, src), 'utf8')
    if (file !== 'styles/tokens.css') {
      const css = file.endsWith('.css')
        ? body
        : body.split('<style').slice(1).join('')
      assert.doesNotMatch(
        css,
        /(?:^|[\s,:])#(?:[\da-f]{3,4}|[\da-f]{6}|[\da-f]{8})\b/i,
        file,
      )
    }
    if (file.endsWith('.vue')) {
      assert.doesNotMatch(
        body,
        /<el-?drawer\b|<input\b[^>]*\btype=['"]date['"]/i,
        file,
      )
      assert.doesNotMatch(body, /controls-position=['"]right['"]/, file)
      if (file !== 'components/AdminDialog.vue')
        assert.doesNotMatch(body, /<el-?dialog\b/i, file)
    }
  }
})
const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  plugins: [vue()],
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false, ws: false },
  appType: 'custom',
})
const component = async (name) =>
  (await server.ssrLoadModule('/src/components/' + name + '.vue')).default
try {
  await test('the icon field presents the current value before opening the library', async () => {
    const Picker = await component('IconPicker')
    const app = createSSRApp(Picker, { modelValue: 'Document', disabled: true })
    app.provide(ID_INJECTION_KEY, { prefix: 1, current: 0 })
    app.provide(ZINDEX_INJECTION_KEY, { current: 0 })
    const html = await renderToString(app)
    assert.match(html, /aria-label="选择图标，Document"/)
    assert.match(html, /aria-haspopup="dialog"/)
    assert.match(html, /disabled/)
    assert.doesNotMatch(html, /icon-grid/)
  })

  await test('the status indicator distinguishes inherited inactivity from a disabled resource', async () => {
    const Status = await component('StatusIndicator')
    for (const [props, label] of [
      [{ enabled: true }, '启用'],
      [{ enabled: true, active: false }, '未生效'],
      [{ enabled: false, active: false }, '停用'],
    ])
      assert.ok((await renderToString(h(Status, props))).includes(label))
  })
  await test('the calendar renders the selected interval with a single keyboard cursor and a bounded day grid', async () => {
    const Panel = await component('DateRangePanel')
    const props = {
      label: '操作日期',
      today: '2026-12-23',
      initial: ['2026-12-16', '2026-12-22'],
      maxDate: '2026-12-23',
    }
    const html = await renderToString(h(Panel, props))
    assert.match(html, /共 7 天/)
    assert.equal(html.match(/aria-label="\d{4}-\d{2}-\d{2}"/g)?.length, 42)
    assert.equal(html.match(/tabindex="0"/g)?.length, 1)
    assert.equal(html.match(/class="in-range"/g)?.length, 5)
    assert.match(html, /<button[^>]*aria-label="2026-12-24"[^>]*disabled/)
    assert.match(
      html,
      /<button[^>]*aria-label="2026-12-23"[^>]*aria-current="date"/,
    )
    const limited = await renderToString(h(Panel, { ...props, maxDays: 3 }))
    assert.match(limited, /最多可选择 3 天/)
    const empty = await renderToString(h(Panel, { ...props, initial: null }))
    assert.match(empty, /请选择开始和结束日期/)
  })
  await test('list filters expose the selected status and a labeled search field', async () => {
    const Filter = await component('ListFilters')
    const html = await renderToString(
      h(Filter, {
        filters: { keyword: 'abc', enabled: 'disabled' },
        placeholder: '查询用户',
        loading: false,
      }),
    )
    assert.match(html, /aria-label="关键词"/)
    assert.equal(html.match(/type="radio"/g)?.length, 3)
    const selected = html.match(/<input[^>]*checked[^>]*>/g)
    assert.equal(selected?.length, 1)
    assert.match(selected[0], /value="disabled"/)
  })
} finally {
  await server.close()
}
