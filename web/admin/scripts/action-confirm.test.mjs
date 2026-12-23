import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createPinia } from 'pinia'
import { createRenderer, ref, ssrContextKey } from 'vue'
import { createMemoryHistory, createRouter, routerKey } from 'vue-router'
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
  const { useActionConfirm } = await server.ssrLoadModule(
    '/src/composables/use-action-confirm.ts',
  )
  const { useAuthStore } = await server.ssrLoadModule(
    '/src/features/auth/store.ts',
  )
  const renderer = createRenderer({
    createComment: () => ({}),
    insert() {},
    remove() {},
  })
  const action = {
    title: '删除角色',
    message: '确定删除此角色？',
    confirmButtonText: '删除',
    permission: 'system.role.delete',
    type: 'warning',
  }

  async function setup(
    t,
    subject = () => useActionConfirm('system.role.read'),
  ) {
    const pinia = createPinia()
    const auth = useAuthStore(pinia)
    auth.admin = { id: '1' }
    auth.permissions = ['system.role.read', 'system.role.delete']
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ name: 'workspace', path: '/:pathMatch(.*)*', component: {} }],
    })
    await router.push('/system/roles')
    const prompts = []
    t.mock.method(ElMessageBox, 'confirm', (message, title, options) => {
      const decision = Promise.withResolvers()
      const cancel = t.mock.fn(() => decision.reject('cancel'))
      const prompt = { ...decision, cancel, title, options }
      prompts.push(prompt)
      queueMicrotask(() => {
        prompt.content = message({ cancel })
      })
      return decision.promise
    })
    const globalClose = t.mock.method(ElMessageBox, 'close', () => {})
    let state
    const app = renderer
      .createApp({
        setup(props, context) {
          state = subject(props, context)
          return () => null
        },
      })
      .use(pinia)
      .provide(routerKey, router)
      .provide(ssrContextKey, {})
    app.mount({})
    let mounted = true
    const unmount = () => {
      if (mounted) app.unmount()
      mounted = false
    }
    t.after(() => {
      unmount()
      assert.equal(globalClose.mock.callCount(), 0)
    })
    return { auth, router, state, prompts, unmount }
  }

  await test('only explicit confirmation proceeds and cancellation never falls through', async (t) => {
    const { state: confirm, prompts, auth } = await setup(t)
    const first = confirm(action)
    assert.equal(await confirm(action), false)
    assert.equal(prompts.length, 1)
    assert.equal(prompts[0].content.children, action.message)
    assert.equal(prompts[0].options.confirmButtonText, action.confirmButtonText)
    prompts[0].cancel()
    assert.equal(await first, false)
    const second = confirm(action)
    prompts[1].resolve('close')
    assert.equal(await second, false)
    const third = confirm(action)
    auth.admin = { id: '1', displayName: '同一操作人' }
    auth.permissions = [...auth.permissions, 'system.audit.read']
    prompts[2].resolve('confirm')
    assert.equal(await third, true)
    auth.permissions = []
    assert.equal(await confirm(action), false)
    assert.equal(prompts.length, 3)
  })

  for (const [name, invalidate] of [
    ['unmount', ({ unmount }) => unmount()],
    [
      'owner change',
      ({ auth }) => {
        auth.admin = { id: '2' }
      },
    ],
    ['logout', ({ auth }) => auth.clear()],
    [
      'read revocation',
      ({ auth }) => {
        auth.permissions = ['system.role.delete']
      },
    ],
    [
      'action revocation',
      ({ auth }) => {
        auth.permissions = ['system.role.read']
      },
    ],
    [
      'changed target',
      ({ valid }) => {
        valid.value = false
      },
    ],
    [
      'same-route query navigation',
      ({ router }) => router.push('/system/roles?page=2'),
    ],
  ]) {
    await test('cancels only its own action on ' + name, async (t) => {
      const ctx = await setup(t)
      const valid = ref(true)
      const pending = ctx.state({ ...action, valid: () => valid.value })
      await Promise.resolve()
      await invalidate({ ...ctx, valid })
      assert.equal(ctx.prompts[0].cancel.mock.callCount(), 1)
      assert.equal(await pending, false)
    })
  }

  await test('an unmount before the prompt renders still dismisses that instance once', async (t) => {
    const { state: confirm, prompts, unmount } = await setup(t)
    const pending = confirm(action)
    unmount()
    assert.equal(await pending, false)
    assert.equal(prompts[0].cancel.mock.callCount(), 1)
  })

  await test('a cancelled route change keeps the prompt, but a late confirm cannot survive lost rights', async (t) => {
    const { router, state: confirm, auth, prompts } = await setup(t)
    router.beforeResolve(() => false)
    const pending = confirm(action)
    await router.push('/')
    assert.equal(prompts[0].cancel.mock.callCount(), 0)
    prompts[0].resolve('confirm')
    auth.permissions = ['system.role.read']
    auth.permissions = ['system.role.read', 'system.role.delete']
    assert.equal(await pending, false)
  })

  await test('leaving RolesPage during deletion cancels the actual mutation', async (t) => {
    const { default: Page } = await server.ssrLoadModule(
      '/src/features/system/pages/RolesPage.vue',
    )
    const { management } = await server.ssrLoadModule(
      '/src/features/system/api.ts',
    )
    const row = {
      id: '9',
      name: '待删除角色',
      revision: '1',
      memberCount: 0,
      manageable: true,
    }
    t.mock.method(management, 'roles', async () => ({ items: [row], total: 1 }))
    const remove = t.mock.method(management, 'deleteRole', async () => {})
    const { router, state, prompts } = await setup(t, Page.setup)
    await state.load()
    const pending = state.remove(row)
    assert.equal(prompts.length, 1)
    await router.push('/system/settings')
    prompts[0].resolve('confirm')
    await pending
    assert.equal(remove.mock.callCount(), 0)
  })
} finally {
  await server.close()
}
