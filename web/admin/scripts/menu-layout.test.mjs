import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import {
  createMemoryHistory,
  createRouter,
  isNavigationFailure,
  NavigationFailureType,
} from 'vue-router'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false, ws: false },
  appType: 'custom',
})
try {
  const { presentationGroups, pageComponents, shortcut } =
    await server.ssrLoadModule('/src/router/menu-layout.ts')
  const { guard, installAccessGuard } = await server.ssrLoadModule(
    '/src/router/guard.ts',
  )
  const { useAuthStore } = await server.ssrLoadModule(
    '/src/features/auth/store.ts',
  )
  const { api } = await server.ssrLoadModule('/src/lib/http.ts')
  const { rowsOf, flatten, filterRows, toggleGrant, validateNode } =
    await server.ssrLoadModule('/src/features/system/menus/tree.ts')
  const { tabScrollState } = await server.ssrLoadModule(
    '/src/layouts/use-tab-scroll.ts',
  )
  await test('menu moves use one revision-checked update and preserve sibling and ID ordering', async () => {
    const { movedSort, editValues } = await server.ssrLoadModule(
      '/src/features/system/menus/tree.ts',
    )
    const sibling = (id, sort, parentId = '0') => ({
      id,
      sort,
      parentId,
      title: '报表',
      children: [],
      requires: ['edit'],
    })
    const rows = [
      sibling('1', 10),
      sibling('2', 20),
      sibling('3', 30),
      sibling('4', 40),
    ]
    const [a, b, c, d] = rows
    assert.equal(movedSort(rows, a, b), 25)
    assert.equal(movedSort(rows, b, a), 5)
    assert.equal(movedSort(rows, b, d), 50)
    assert.equal(movedSort(rows, d, b), 15)
    assert.equal(movedSort(rows, c, c), undefined)
    assert.equal(movedSort(rows, b, sibling('8', 40, '3')), undefined)
    const large = sibling('9007199254740993', 0)
    const small = sibling('9007199254740992', 0)
    assert.equal(movedSort([small, large], large, small), undefined)
    const dense = [sibling('3', 10), sibling('4', 10), sibling('5', 11)]
    assert.equal(movedSort(dense, dense[2], dense[1]), undefined)
    const update = editValues(a, '7')
    assert.equal(update.revision, '7')
    assert.equal(update.title, '报表')
    for (const key of ['id', 'children', 'requires', 'builtIn', 'assigned'])
      assert.ok(!(key in update))
    assert.deepEqual(
      rows.map((r) => r.sort),
      [10, 20, 30, 40],
    )
  })
  await test('menu names, picker, lazy icons and the server allowlist agree', async () => {
    const { loadIcons, menuIcon } = await server.ssrLoadModule(
      '/src/router/navigation.ts',
    )
    const { filterIcons, iconKeywords, commonIcons, searchSelection } =
      await server.ssrLoadModule('/src/components/icon-search.ts')
    const icons = await loadIcons()
    assert.equal(await loadIcons(), icons)
    const manifest = JSON.parse(
      await readFile(
        new URL(
          '../../../services/system/resources/icons.generated.json',
          import.meta.url,
        ),
        'utf8',
      ),
    )
    assert.deepEqual(Object.keys(icons).sort(), manifest)
    assert.ok(manifest.length > 200)
    assert.equal(menuIcon('WalletFilled'), menuIcon('WalletFilled'))
    assert.equal(
      await menuIcon('WalletFilled').__asyncLoader(),
      icons.WalletFilled,
    )
    assert.equal(menuIcon('constructor'), menuIcon('FolderOpened'))
    assert.equal(
      await menuIcon('UnlistedIcon').__asyncLoader(),
      menuIcon('FolderOpened'),
    )
    assert.deepEqual(filterIcons(manifest, 'wallet-fILLed'), ['WalletFilled'])
    assert.ok(filterIcons(manifest, '钱包').includes('WalletFilled'))
    assert.ok(filterIcons(manifest, '用户').includes('User'))
    assert.deepEqual(filterIcons(manifest, 'not-an-icon'), [])
    assert.deepEqual(filterIcons(manifest, '  '), manifest)
    for (const name of manifest)
      assert.match(iconKeywords(name), /\p{Script=Han}/u, name)
    assert.ok(commonIcons.every((name) => manifest.includes(name)))
    assert.equal(new Set(commonIcons).size, commonIcons.length)
    for (const [word, name] of Object.entries({
      打印: 'Printer',
      购物车: 'ShoppingCart',
      复制: 'CopyDocument',
      返回: 'Back',
      密码: 'Key',
      客服: 'Service',
      报表: 'DataBoard',
      优惠券: 'Tickets',
    }))
      assert.ok(filterIcons(manifest, word).includes(name), word)
    for (const blank of ['', '   ', '-_']) {
      assert.equal(searchSelection(manifest, blank, 'DataBoard'), 'DataBoard')
      assert.equal(searchSelection(commonIcons, blank, 'unknown'), undefined)
    }
    assert.equal(searchSelection([], 'not-an-icon', 'User'), undefined)
    assert.equal(
      searchSelection(filterIcons(manifest, 'wallet'), 'wallet', 'User'),
      'Wallet',
    )
  })
  const page = {
    id: '2',
    title: '日报',
    component: 'dashboard/pages/MonitorPage',
    path: '/reports/daily',
    icon: 'Monitor',
    active: true,
    enabled: true,
    builtIn: true,
    permission: 'reports.daily.read',
    requires: [],
    buttons: [
      {
        id: '3',
        title: '下载',
        permission: 'reports.daily.export',
        requires: ['reports.daily.read', 'files.list.read'],
      },
    ],
  }
  const group = {
    id: '1',
    title: '运营',
    icon: 'Key',
    enabled: true,
    hidden: false,
    pages: [
      page,
      {
        ...page,
        id: '4',
        title: '文件列表',
        component: 'system/files/FilesPage',
        path: '/files',
        permission: 'files.list.read',
        buttons: [],
      },
    ],
  }
  const tree = { revision: '3', groups: [group] }
  await test('only published components can be resolved and manifest equals production glob', async () => {
    const manifest = JSON.parse(
      await readFile(
        new URL(
          '../../../services/system/resources/components.generated.json',
          import.meta.url,
        ),
        'utf8',
      ),
    )
    assert.deepEqual(pageComponents, manifest)
    assert.equal(
      pageComponents.some((n) => /LoginPage|ForbiddenPage/.test(n)),
      false,
    )
    const pages = [
      page,
      { ...page, component: 'https://bad.example/view.vue' },
      { ...page, component: 'auth/pages/LoginPage' },
      { ...page, enabled: false },
      { ...page, active: false },
      { ...page, permission: 'another.page.read' },
    ]
    const [visible] = presentationGroups(
      { groups: [{ ...group, pages }] },
      (code) => code === page.permission,
    )
    assert.deepEqual(
      visible.items.map((p) => [p.path, p.group, p.title]),
      [['/reports/daily', '运营', '日报']],
    )
    assert.deepEqual(
      presentationGroups(null, () => true),
      [],
    )
    assert.deepEqual(
      presentationGroups(
        { groups: [{ ...group, enabled: false }] },
        () => true,
      ),
      [],
    )
  })
  await test('hidden authorized pages support deep links but do not become shortcuts', async () => {
    const navigation = { ...tree, groups: [{ ...group, hidden: true }] }
    assert.equal(shortcut(navigation, page.component), undefined)
    assert.equal(shortcut(tree, page.component).path, page.path)
    const auth = {
      restore: async () => {},
      current: async () => {},
      admin: {},
      navigation,
      has: (code) => code === page.permission,
    }
    const to = {
      name: 'workspace',
      path: page.path,
      meta: { requiresAuth: true },
    }
    assert.equal(await guard(to, auth, assert.fail), true)
    for (const path of ['/files', '/old-path'])
      assert.equal(
        await guard({ ...to, path }, auth, assert.fail),
        '/forbidden',
      )
  })
  for (const action of ['navigate', 'repeat', 'race']) {
    await test(`a late denial cannot override the latest route (${action})`, async () => {
      const router = createRouter({
        history: createMemoryHistory(),
        routes: [
          { path: '/forbidden', name: 'forbidden', component: {} },
          {
            path: '/:pathMatch(.*)*',
            name: 'workspace',
            component: {},
            meta: { requiresAuth: true },
          },
        ],
      })
      const auth = reactive({
        admin: { id: '1' },
        navigation: tree,
        permissions: [page.permission, 'files.list.read'],
        has: (code) => auth.permissions.includes(code),
        restore: async () => {},
        current: async () => {},
      })
      installAccessGuard(router, auth, assert.fail)
      await router.push('/files')
      const started = Promise.withResolvers()
      const response = Promise.withResolvers()
      auth.current = async () => {
        started.resolve()
        await response.promise
      }
      const first = router.push(page.path)
      await started.promise
      auth.current = async () => {}
      const latest = action === 'repeat' ? '/files' : '/files?page=2'
      const second = router.push(latest)
      // In the race case the first check finishes before the second guard starts.
      if (action !== 'race') await second
      auth.permissions = ['files.list.read']
      response.resolve()
      const result = await second
      if (action === 'repeat')
        assert.ok(isNavigationFailure(result, NavigationFailureType.duplicated))
      else assert.equal(result, undefined)
      assert.ok(
        isNavigationFailure(await first, NavigationFailureType.cancelled),
      )
      assert.equal(router.currentRoute.value.fullPath, latest)
      await router.push(page.path)
      assert.equal(router.currentRoute.value.path, '/forbidden')
    })
  }
  await test('saved navigation comes from the session and never reverts to an older version', async () => {
    setActivePinia(createPinia())
    const auth = useAuthStore()
    const ok = (data) => ({
      data: { data },
      response: new Response('', { status: 200 }),
    })
    const admin = { id: '1', username: 'test', displayName: 'Test' }
    api.POST = async () =>
      ok({
        admin,
        accessToken: 'test',
        expiresAt: new Date(Date.now() + 900000).toISOString(),
      })
    await auth.login('test', 'test')
    const me = (navigation, policyVersion, permissions) =>
      ok({
        admin,
        navigation,
        policyVersion,
        permissions,
        roles: [],
        superAdmin: false,
      })
    api.GET = async () => me(tree, '4', [page.permission])
    await auth.permissionsChanged()
    api.GET = async () => me({ revision: '2', groups: [] }, '3', [])
    await auth.current()
    assert.equal(auth.navigation.groups[0].title, group.title)
    api.GET = async () => me({ revision: '3', groups: [] }, '5', [])
    await auth.current()
    assert.equal(auth.navigation.groups.length, 0)
    auth.clear()
    assert.equal(auth.navigation, null)
  })
  await test('search preserves ancestry and grants follow cross-page dependencies', () => {
    const nodes = rowsOf(tree)
    const all = flatten(nodes)
    assert.deepEqual(
      flatten(filterRows(nodes, 'EXPORT')).map((n) => n.id),
      ['1', '2', '3'],
    )
    assert.deepEqual(
      flatten(filterRows(nodes, '/files')).map((n) => n.id),
      ['1', '4'],
    )
    const grants = toggleGrant(all, [], 'reports.daily.export', true)
    assert.deepEqual(grants.sort(), [
      'files.list.read',
      'reports.daily.export',
      'reports.daily.read',
    ])
    assert.deepEqual(toggleGrant(all, grants, 'files.list.read', false), [
      'reports.daily.read',
    ])
    assert.deepEqual(toggleGrant(all, grants, 'reports.daily.read', false), [
      'files.list.read',
    ])
    const node = {
      ...all[1],
      sort: 0,
      path: '/new',
      permission: 'reports.new.read',
    }
    assert.equal(validateNode(node, all), '')
    for (const bad of [
      { sort: -1 },
      { path: '/FILES' },
      { path: '/login' },
      { path: '//example.org' },
      { component: '' },
      { permission: page.permission },
      { parentId: '3' },
    ])
      assert.ok(validateNode({ ...node, ...bad }, all))
  })
  await test('sidebar reveals the active row with minimal scrolling and leaves visible rows alone', async () => {
    const { revealMenuItem } = await server.ssrLoadModule(
      '/src/layouts/sidebar-scroll.ts',
    )
    const box = (top, height) => ({
      getBoundingClientRect: () => ({ top, bottom: top + height, height }),
    })
    const viewport = { ...box(56, 400), scrollTop: 200 }
    revealMenuItem(viewport, box(100, 38))
    assert.equal(viewport.scrollTop, 200)
    revealMenuItem(viewport, box(441, 38))
    assert.equal(viewport.scrollTop, 223)
    revealMenuItem(viewport, box(-100, 38))
    assert.equal(viewport.scrollTop, 67)
    revealMenuItem(viewport, box(0, 0))
    assert.equal(viewport.scrollTop, 67)
  })
  await test('hover and visit share the same module promise and failures allow retry', async () => {
    const { pageLoader } = await server.ssrLoadModule(
      '/src/router/menu-layout.ts',
    )
    const page = {}
    let calls = 0
    const load = pageLoader(async () => {
      if (++calls === 1) throw new Error('offline')
      return { default: page }
    })
    const first = load()
    assert.equal(load(), first)
    await assert.rejects(first, /offline/)
    assert.equal(await load(), page)
    assert.equal(await load(), page)
    assert.equal(calls, 2)
  })
  await test('session tabs are per admin and storage failure leaves navigation usable', async (t) => {
    const { readTabs, saveTabs } = await server.ssrLoadModule(
      '/src/layouts/tab-session.ts',
    )
    const data = new Map()
    t.after(() => {
      delete globalThis.sessionStorage
    })
    Object.defineProperty(globalThis, 'sessionStorage', {
      configurable: true,
      value: {
        getItem: (k) => data.get(k),
        setItem: (k, v) => data.set(k, v),
        removeItem: (k) => data.delete(k),
      },
    })
    saveTabs('1', ['/', '/a'])
    assert.deepEqual(readTabs('2'), [])
    assert.deepEqual(readTabs('1'), ['/', '/a'])
    const key = [...data.keys()][0]
    for (const value of ['{', 'false', '{}', '[null, true, 1]']) {
      data.set(key, value)
      assert.deepEqual(readTabs('1'), [])
    }
    saveTabs('1', [])
    assert.equal(data.size, 0)
    Object.defineProperty(globalThis, 'sessionStorage', {
      configurable: true,
      get() {
        throw new Error('blocked')
      },
    })
    saveTabs('1', ['/a'])
    assert.deepEqual(readTabs('1'), [])
  })
  await test('arrows disappear when tabs fit, even while controls still occupy space', () => {
    assert.deepEqual(tabScrollState(520, 600, 0, 0), {
      overflow: true,
      canLeft: false,
      canRight: true,
    })
    assert.deepEqual(tabScrollState(456, 600, 144, 64), {
      overflow: true,
      canLeft: true,
      canRight: false,
    })
    assert.deepEqual(tabScrollState(456, 520, 64, 64), {
      overflow: false,
      canLeft: false,
      canRight: false,
    })
    assert.deepEqual(tabScrollState(456, 600, 40, 64), {
      overflow: true,
      canLeft: true,
      canRight: true,
    })
  })
} finally {
  await server.close()
}
