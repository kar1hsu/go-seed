import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createRenderer, h, nextTick, reactive, ssrContextKey } from 'vue'
import {
  createMemoryHistory,
  createRouter,
  isNavigationFailure,
  routerKey,
} from 'vue-router'
import { ElMessageBox } from 'element-plus'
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
  const { default: Dialog } = await server.ssrLoadModule(
    '/src/components/AdminDialog.vue',
  )
  const tick = () => new Promise((resolve) => setImmediate(resolve))
  // Exercise real Vue model changes and router guards without browser chrome.
  async function mount(t, extra = {}) {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { name: 'login', path: '/login', component: {} },
        { name: 'forbidden', path: '/forbidden', component: {} },
        { name: 'workspace', path: '/:pathMatch(.*)*', component: {} },
      ],
    })
    await router.push('/start')
    await router.push('/list')
    await router.push('/edit')
    const events = new EventTarget()
    globalThis.window = events
    const prompts = []
    t.mock.method(ElMessageBox, 'confirm', (message, title, options) => {
      assert.equal(title, '放弃未保存的修改？')
      assert.equal(options.closeOnHashChange, false)
      const { resolve, reject, promise } = Promise.withResolvers()
      const cancel = () => reject('cancel')
      message({ cancel })
      prompts.push({ confirm: () => resolve('confirm'), cancel })
      return promise
    })
    const props = reactive({
      modelValue: true,
      title: '编辑',
      draft: { name: '原名' },
      ...extra,
    })
    let state
    const subject = {
      props: Dialog.props,
      emits: Dialog.emits,
      setup(input, context) {
        state = Dialog.setup(input, context)
        return () => null
      },
    }
    const app = createRenderer({
      createComment: () => ({}),
      parentNode: () => ({}),
      nextSibling: () => null,
      insert() {},
      remove() {},
    })
      .createApp({
        render: () =>
          h(subject, {
            ...props,
            'onUpdate:modelValue': (value) => {
              props.modelValue = value
            },
          }),
      })
      .provide(ssrContextKey, {})
      .provide(routerKey, router)
    app.mount({})
    t.after(() => {
      app.unmount()
      delete globalThis.window
    })
    function unload() {
      const event = new Event('beforeunload', { cancelable: true })
      Object.defineProperty(event, 'returnValue', { writable: true })
      events.dispatchEvent(event)
      return event.defaultPrevented
    }
    return { router, props, prompts, state, unload }
  }

  await test('workspace back preserves the draft on cancel and resumes on discard', async (t) => {
    const { router, props, prompts, unload } = await mount(t)
    props.draft.name = '待保存'
    await nextTick()
    for (const action of ['cancel', 'confirm']) {
      const done = Promise.withResolvers()
      const remove = router.afterEach((to, from, failure) =>
        done.resolve(failure),
      )
      router.back()
      await tick()
      assert.equal(prompts.length, 1)
      prompts.shift()[action]()
      const failure = await done.promise
      remove()
      if (action === 'cancel') {
        assert.ok(isNavigationFailure(failure))
        assert.equal(router.currentRoute.value.path, '/edit')
        assert.equal(props.draft.name, '待保存')
        assert.equal(props.modelValue, true)
        assert.ok(unload())
      } else {
        assert.equal(failure, undefined)
        assert.equal(router.currentRoute.value.path, '/list')
      }
    }
  })

  await test('two back gestures share one prompt and cancel restores both history entries', async (t) => {
    const { router, props, prompts } = await mount(t)
    props.draft.name = '更改'
    await nextTick()
    router.back()
    await tick()
    router.back()
    await tick()
    assert.equal(prompts.length, 1)
    prompts[0].cancel()
    await tick()
    assert.equal(router.currentRoute.value.path, '/edit')
    assert.equal(router.options.history.location, '/edit')
  })

  await test('refresh is guarded only while an open draft differs from its loaded baseline', async (t) => {
    const { router, props, prompts, unload } = await mount(t, {
      draftLoading: true,
    })
    props.draft.name = '异步详情'
    await nextTick()
    assert.equal(unload(), false)
    props.draftLoading = false
    await nextTick()
    assert.equal(unload(), false)
    props.draft.name = '改动'
    await nextTick()
    assert.ok(unload())
    await router.push('/edit#anchor')
    assert.equal(prompts.length, 0)
    props.draft.name = '异步详情'
    await nextTick()
    assert.equal(unload(), false)
    assert.equal(await router.push('/other'), undefined)
    props.draft.name = '再次编辑'
    await nextTick()
    props.modelValue = false
    await nextTick()
    assert.equal(unload(), false)
    props.draft = undefined
    props.modelValue = true
    await nextTick()
    assert.equal(await router.push('/readonly'), undefined)
    assert.equal(prompts.length, 0)
  })

  await test('concurrent query changes share one prompt and later guard rejection preserves edits', async (t) => {
    const { router, props, prompts, state } = await mount(t)
    props.draft.name = '未保存'
    await nextTick()
    const first = router.push('/edit?page=1')
    await tick()
    const second = router.push('/edit?page=2')
    await tick()
    await state.requestClose()
    assert.equal(prompts.length, 1)
    prompts[0].cancel()
    assert.ok(isNavigationFailure(await first))
    assert.ok(isNavigationFailure(await second))
    assert.equal(props.modelValue, true)
    router.beforeResolve(() => false)
    const third = router.push('/edit?page=3')
    await tick()
    prompts[1].confirm()
    assert.ok(isNavigationFailure(await third))
    assert.equal(props.modelValue, true)
    assert.equal(props.draft.name, '未保存')
  })

  await test('saving blocks normal navigation but never blocks login, forbidden or forced close', async (t) => {
    const { router, props, prompts, state, unload } = await mount(t)
    props.draft.name = '待保存'
    props.busy = true
    await nextTick()
    assert.ok(isNavigationFailure(await router.push('/other')))
    assert.equal(await router.replace('/forbidden'), undefined)
    assert.equal(prompts.length, 0)
    props.busy = false
    await nextTick()
    const close = state.requestClose()
    assert.equal(prompts.length, 1)
    assert.equal(await router.replace('/login'), undefined)
    props.modelValue = false
    await nextTick()
    await close
    assert.equal(unload(), false)
    assert.equal(state.confirming.value, false)
  })
} finally {
  await server.close()
}
