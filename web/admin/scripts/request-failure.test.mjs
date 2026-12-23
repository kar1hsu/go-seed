import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { ElMessage, ID_INJECTION_KEY, ZINDEX_INJECTION_KEY } from 'element-plus'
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
try {
  const { APIError } = await server.ssrLoadModule('/src/lib/http.ts')
  const { unwrap } = await server.ssrLoadModule('/src/lib/api-response.ts')
  const { requestFailure } = await server.ssrLoadModule(
    '/src/components/request-failure.ts',
  )
  const { default: ErrorNotice, showRequestError } = await server.ssrLoadModule(
    '/src/components/ErrorNotice.vue',
  )
  const id = 'abcdef1234567890abcdef1234567890'
  const raw = 'unsafe-server-details'
  const message = '服务暂时不可用，请稍后重试'
  async function render(node) {
    const app = createSSRApp({ render: () => node })
    app.provide(ID_INJECTION_KEY, { prefix: 1, current: 0 })
    app.provide(ZINDEX_INJECTION_KEY, { current: 0 })
    return renderToString(app)
  }
  const notice = (error) => render(h(ErrorNotice, { error }))
  await test('only the known error code and a real API trace reach the UI', async () => {
    const apiFailure = await unwrap(
      Promise.resolve({
        error: { message: raw, code: 100503, traceId: id },
        response: new Response('', { status: 503 }),
      }),
    ).catch((failure) => failure)
    const result = requestFailure(apiFailure)
    assert.deepEqual(Object.keys(result).sort(), ['message', 'traceId'])
    assert.equal(result.message, message)
    assert.equal(result.traceId, id)
    const html = await notice(result)
    assert.match(html, /role="alert"/)
    assert.match(html, /aria-label="复制 Trace ID"/)
    assert.ok(html.includes(message))
    assert.ok(html.includes(id))
    assert.ok(!html.includes(raw))
    const custom = requestFailure(
      new APIError(raw, 100409, id.toUpperCase()),
      '本地冲突说明',
    )
    assert.equal(custom.message, '本地冲突说明')
    assert.equal(custom.traceId, id.toUpperCase())
  })
  await test('invalid, spoofed and stale identifiers cannot render a copy control', async () => {
    for (const trace of [
      null,
      undefined,
      '0'.repeat(32),
      'z'.repeat(32),
      id.slice(1),
      id + '0',
      id + ' ',
      id + '\n',
      [id],
      {},
      123,
    ]) {
      const failure = requestFailure(new APIError(raw, 100503, trace))
      assert.equal(failure, message)
      assert.doesNotMatch(
        await notice(failure),
        /复制 Trace ID|unsafe-server-details/,
      )
    }
    for (const spoof of [
      { traceId: id, message: raw, code: 100503 },
      Object.assign(new Error(raw), { traceId: id }),
    ]) {
      assert.equal(requestFailure(spoof), '无法连接服务，请检查网络后重试')
      assert.doesNotMatch(
        await notice(spoof),
        /复制 Trace ID|unsafe-server-details/,
      )
    }
    assert.equal(
      requestFailure(new APIError(raw, 'constructor')),
      '操作失败，请稍后重试',
    )
    assert.match(await notice('请输入名称'), /请输入名称/)
  })
  await test('action errors retain a copyable ID without exposing raw messages', async (t) => {
    let toast
    t.mock.method(ElMessage, 'error', (value) => {
      toast = value
    })
    showRequestError(new APIError(raw, 100503, id))
    const html = await render(toast.message)
    assert.ok(
      html.includes(message) && html.includes(id) && !html.includes(raw),
    )
    assert.match(html, /aria-label="复制 Trace ID"/)
    showRequestError(new Error(raw))
    assert.equal(toast, '无法连接服务，请检查网络后重试')
  })
  for (const [path, name] of [
    ['/src/composables/use-list.ts', 'useList'],
    ['/src/features/system/files/use-resource-list.ts', 'useResourceList'],
    ['/src/features/system/audit/state.ts', 'createAuditState'],
  ]) {
    const exports = await server.ssrLoadModule(path)
    await test(
      name +
        ' drops the prior trace as soon as a new request starts and ignores stale failures',
      async () => {
        let state
        let pending
        let rejectStale
        const request = async ({ page }) => {
          if (page === 1) throw new APIError(raw, 100503, id)
          if (page === 2)
            return new Promise((_, reject) => {
              rejectStale = reject
            })
          return { items: [{ id: 'ok' }], actions: [], total: 63 }
        }
        await renderToString(
          createSSRApp({
            setup() {
              state = exports[name](
                name === 'createAuditState'
                  ? { list: request, detail: () => request({ page: 1 }) }
                  : request,
              )
              return () => null
            },
          }),
        )
        await state.load()
        assert.equal(state.error.value.traceId, id)
        state.query.page = 2
        pending = state.load()
        assert.equal(state.error.value, '')
        state.query.page = 3
        await state.load()
        rejectStale(new APIError(raw, 100503, id))
        await pending
        assert.equal(state.error.value, '')
        if (name === 'createAuditState') {
          await state.open('1')
          assert.equal(state.detailError.value.traceId, id)
          state.close()
          assert.equal(state.detailError.value, '')
        }
      },
    )
  }
} finally {
  await server.close()
}
