import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createRenderer, nextTick, ssrContextKey } from 'vue'
import { createPinia } from 'pinia'
import { ElMessage } from 'element-plus'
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
  const { useAuthStore } = await server.ssrLoadModule(
    '/src/features/auth/store.ts',
  )
  const { management } = await server.ssrLoadModule(
    '/src/features/system/api.ts',
  )
  const { APIError, api } = await server.ssrLoadModule('/src/lib/http.ts')
  const traceId = 'fedcba9876543210fedcba9876543210'
  const failure = () => new APIError('internal-details', 100503, traceId)
  const renderer = createRenderer({
    createComment: () => ({}),
    insert() {},
    remove() {},
  })
  const tick = () => new Promise((resolve) => setImmediate(resolve))
  const profile = { id: '1', displayName: '操作人' }

  // Run the actual SFC setup, lifecycle and async handlers with a comment-only
  // renderer. No DOM, network or real account is needed for these transitions.
  async function mount(t, path) {
    const { default: Page } = await server.ssrLoadModule(
      '/src/features/system/' + path + '.vue',
    )
    const pinia = createPinia()
    const auth = useAuthStore(pinia)
    auth.admin = profile
    auth.policyVersion = '1'
    auth.permissions = [
      'system.user.read',
      'system.user.create',
      'system.user.update',
      'system.user.assign_role',
      'system.role.read',
      'system.role.create',
      'system.role.update',
      'system.role.grant',
    ]
    let state
    const app = renderer
      .createApp({
        setup(props, context) {
          state = Page.setup(props, context)
          return () => null
        },
      })
      .use(pinia)
      .provide(ssrContextKey, {})
    t.mock.method(ElMessage, 'success', () => {})
    app.mount({})
    t.after(() => app.unmount())
    await tick()
    return state
  }

  for (const admin of [true, false]) {
    const page = admin ? 'AdministratorsPage' : 'RolesPage'
    const list = admin ? 'administrators' : 'roles'
    const update = admin ? 'updateAdministrator' : 'updateRole'
    const name = admin ? 'displayName' : 'name'
    const row = {
      id: '2',
      [name]: '初始',
      revision: '1',
      manageable: true,
      permissions: [],
      roleIds: [],
    }
    const read = admin ? 'system.user.read' : 'system.role.read'
    const write = admin ? 'system.user.update' : 'system.role.update'
    const scope = admin ? 'roles' : 'grant'
    const scopePermission = admin
      ? 'system.user.assign_role'
      : 'system.role.grant'
    async function setup(t, get = async () => ({ items: [row], total: 1 })) {
      t.mock.method(management, list, get)
      const state = await mount(t, 'pages/' + page)
      state.formRef.value = { validate: async () => true }
      return state
    }
    await test(
      page +
        ' refreshes once after success and ignores an older identical list request',
      async (t) => {
        const pending = Promise.withResolvers()
        let gets = 0
        const state = await setup(t, async () => {
          gets++
          if (gets === 2) return pending.promise
          return { items: [{ ...row, revision: String(gets) }], total: 1 }
        })
        t.mock.method(management, update, async () => {})
        t.mock.method(state.auth, 'permissionsChanged', async () => {
          state.auth.policyVersion = '2'
          await nextTick()
        })
        await state.open('edit', row)
        const old = state.load()
        await state.save()
        assert.equal(gets, 3)
        pending.resolve({ items: [row], total: 1 })
        await old
        assert.equal(state.items.value[0].revision, '3')
        assert.equal(state.refreshError.value, '')
      },
    )
    await test(
      page +
        ' rejects stale checks and waits for the latest authorization before saving',
      async (t) => {
        const old = Promise.withResolvers()
        const fresh = Promise.withResolvers()
        let gets = 0
        const state = await setup(t, async () => {
          gets++
          if (gets === 1) return { items: [row], total: 1 }
          return gets === 2 ? old.promise : fresh.promise
        })
        await state.open('edit', row)
        state.auth.policyVersion = '2'
        await nextTick()
        assert.equal(state.canSubmit.value, false)
        state.auth.policyVersion = '3'
        await nextTick()
        old.resolve({ items: [row], total: 1 })
        await tick()
        assert.equal(state.canSubmit.value, false)
        fresh.resolve({ items: [{ ...row, revision: '2' }], total: 1 })
        await tick()
        assert.equal(state.canSubmit.value, false)
        assert.match(state.scopeWarning.value, /重新加载/)
      },
    )
    await test(
      page +
        ' reloads saved rows and reports a failed permission refresh outside the closed dialog',
      async (t) => {
        let fresh = row
        const state = await setup(t, async () => ({ items: [fresh], total: 1 }))
        const save = t.mock.method(management, update, async (id, body) => {
          assert.equal(id, row.id)
          fresh = { ...row, [name]: body[name], revision: '2' }
        })
        t.mock.method(state.auth, 'permissionsChanged', async () => {
          throw failure()
        })
        await state.open('edit', row)
        state.form[name] = '已保存'
        await state.save()
        assert.equal(save.mock.callCount(), 1)
        assert.equal(state.dialog.value, '')
        assert.equal(state.formError.value, '')
        assert.equal(state.items.value[0][name], '已保存')
        assert.match(state.refreshError.value.message, /已生效.*权限刷新失败/)
        assert.equal(state.refreshError.value.traceId, traceId)
        assert.doesNotMatch(
          JSON.stringify(state.refreshError.value),
          /internal-details/,
        )
        state.auth.policyVersion = '2'
        await tick()
        assert.equal(state.refreshError.value, '')
      },
    )

    await test(
      page +
        ' preserves unrelated edits and rechecks the original target without replacing its revision',
      async (t) => {
        let fresh = row
        const state = await setup(t, async () => ({ items: [fresh], total: 1 }))
        await state.open('edit', row)
        state.form[name] = '本地草稿'
        state.auth.permissions = [
          ...state.auth.permissions,
          'system.audit.read',
        ]
        await tick()
        assert.equal(state.dialog.value, 'edit')
        assert.equal(state.form[name], '本地草稿')
        assert.equal(state.canSubmit.value, true)
        fresh = { ...row, manageable: false, revision: '2' }
        state.auth.policyVersion = '2'
        await tick()
        assert.equal(state.dialog.value, 'edit')
        assert.equal(state.form[name], '本地草稿')
        assert.equal(state.selected.value.revision, '1')
        assert.equal(state.canSubmit.value, false)
        assert.match(state.scopeWarning.value, /重新加载/)
        const save = t.mock.method(management, update, async () => {})
        await state.save()
        assert.equal(save.mock.callCount(), 0)
        state.auth.permissions = state.auth.permissions.filter(
          (code) => code !== write,
        )
        await nextTick()
        assert.equal(state.dialog.value, '')
      },
    )

    await test(
      page +
        ' closes on identity or read access changes and guards an in-flight validation',
      async (t) => {
        const state = await setup(t)
        const change = t.mock.method(management, update, async () => {})
        const grant = t.mock.method(
          management,
          admin ? 'assignRoles' : 'grantRole',
          async () => {},
        )
        await state.open('edit', row)
        const gate = Promise.withResolvers()
        state.formRef.value.validate = () => gate.promise
        const inFlight = state.save()
        state.auth.admin = { id: '3' }
        await nextTick()
        assert.equal(state.dialog.value, '')
        gate.resolve(true)
        await inFlight
        assert.equal(change.mock.callCount(), 0)
        assert.equal(grant.mock.callCount(), 0)
        await state.open('create')
        state.form[name] = '新草稿'
        state.auth.permissions = [
          ...state.auth.permissions,
          'system.audit.read',
        ]
        await nextTick()
        assert.equal(state.dialog.value, 'create')
        assert.equal(state.form[name], '新草稿')
        state.auth.permissions = state.auth.permissions.filter(
          (code) => code !== read,
        )
        await nextTick()
        assert.equal(state.dialog.value, '')
      },
    )

    await test(
      page +
        ' freezes obsolete assignments and closes after the assignment permission is revoked',
      async (t) => {
        const state = await setup(t)
        if (admin)
          t.mock.method(management, 'roles', async () => ({
            items: [],
            total: 0,
          }))
        else
          t.mock.method(management, 'permissions', async () => ({
            revision: '1',
            groups: [
              { id: '3', pages: [{ id: '4', permission: read, buttons: [] }] },
            ],
          }))
        const grant = t.mock.method(
          management,
          admin ? 'assignRoles' : 'grantRole',
          async () => {},
        )
        await state.open(scope, row)
        const checks = admin ? state.form.roleIds : state.checked.value
        checks.push(admin ? '8' : read)
        assert.equal(state.canSubmit.value, true)
        state.auth.permissions = [
          ...state.auth.permissions,
          'system.audit.read',
        ]
        await tick()
        assert.equal(state.dialog.value, scope)
        assert.match(state.scopeWarning.value, /授权范围/)
        assert.equal(state.canSubmit.value, false)
        assert.deepEqual(admin ? state.form.roleIds : state.checked.value, [
          admin ? '8' : read,
        ])
        await state.save()
        assert.equal(grant.mock.callCount(), 0)
        state.auth.permissions = state.auth.permissions.filter(
          (code) => code !== scopePermission,
        )
        await nextTick()
        assert.equal(state.dialog.value, '')
      },
    )
  }

  await test('MenusPage keeps updated navigation and displays the real refresh trace', async (t) => {
    const tree = { revision: '1', groups: [] }
    t.mock.method(api, 'GET', async () => ({
      data: { data: tree },
      response: new Response(),
    }))
    const state = await mount(t, 'menus/MenusPage')
    t.mock.method(state.auth, 'permissionsChanged', async () => {
      throw failure()
    })
    await state.saved({ ...tree, revision: '2' })
    assert.equal(state.tree.value.revision, '2')
    assert.match(state.error.value.message, /已保存.*侧栏刷新失败/)
    assert.equal(state.error.value.traceId, traceId)
  })
} finally {
  await server.close()
}
