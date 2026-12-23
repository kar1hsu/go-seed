import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createPinia, setActivePinia } from 'pinia'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false },
  appType: 'custom',
})
try {
  const { presentationGroups, pageComponents, shortcut } =
    await server.ssrLoadModule('/src/router/menu-layout.ts')
  const { guard } = await server.ssrLoadModule('/src/router/guard.ts')
  const { useAuthStore } = await server.ssrLoadModule(
    '/src/features/auth/store.ts',
  )
  const { api } = await server.ssrLoadModule('/src/lib/http.ts')
  const { rowsOf, flatten, filterRows, toggleGrant, validateNode } =
    await server.ssrLoadModule('/src/features/system/menus/tree.ts')
  const { tabScrollState } = await server.ssrLoadModule(
    '/src/layouts/use-tab-scroll.ts',
  )
  await test('menu names, picker, lazy icons and the server allowlist agree', async () => {
    const { loadIcons, menuIcon } = await server.ssrLoadModule(
      '/src/router/navigation.ts',
    )
    const { filterIcons } = await server.ssrLoadModule(
      '/src/components/icon-search.ts',
    )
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
