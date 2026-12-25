import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { expect, role, button } from './browser-tools.mjs'

// The compiled application runs in a new browser context. Only local assets
// are delegated to the existing smoke fixture. No request reaches a live API.
export async function checkWorkspace(browser, origin, base, html, assets) {
  const catalog = JSON.parse(
    await readFile(
      new URL(
        '../../../services/system/resources/components.generated.json',
        import.meta.url,
      ),
    ),
  )
  const full = catalog.includes('system/schedules/SchedulesPage')
  const pages = [
    ['工作台', '/', 'dashboard/pages/DashboardPage'],
    [
      '系统配置',
      '/settings',
      'system/settings/SettingsPage',
      'system.setting.read',
    ],
    [
      '配置副本',
      '/copy',
      'system/settings/SettingsPage',
      'system.setting.read',
    ],
    ['服务状态', '/monitor', 'dashboard/pages/MonitorPage'],
    ['账户安全', '/account/security', 'auth/pages/SecurityPage'],
    [
      '管理员管理',
      '/admins',
      'system/pages/AdministratorsPage',
      'system.user.read',
    ],
    ['任务中心', '/tasks', 'system/files/TasksPage', 'system.task.read'],
    ['文件管理', '/files', 'system/files/FilesPage', 'system.file.read'],
    ['操作日志', '/audit', 'system/audit/AuditLogsPage', 'system.audit.read'],
    ...(full
      ? [
          [
            '定时任务',
            '/plans',
            'system/schedules/SchedulesPage',
            'system.schedule.read',
          ],
        ]
      : []),
    ...Array.from({ length: 10 }, (_, i) => [
      '页面' + i,
      '/info/' + i,
      'about/pages/AboutPage',
    ]),
  ].map(([title, path, component, permission = ''], i) => ({
    id: String(i + 2),
    title,
    path,
    component,
    permission,
    active: true,
    enabled: true,
    hidden: false,
    icon: 'Document',
    buttons: [],
    requires: [],
    sort: i,
  }))
  const navigation = {
    revision: '1',
    groups: [{ id: '1', title: '测试', icon: 'Menu', enabled: true, pages }],
  }
  const admin = { id: '1', username: 'tester', displayName: '用户一' }
  let permissions = pages.map((p) => p.permission).filter(Boolean)
  const user = {
    admin,
    accessToken: 'workspace-test',
    expiresAt: '2099-01-01T00:00:00Z',
  }
  const page = await browser.newPage({
    viewport: { width: 1360, height: 900 },
    locale: 'zh-CN',
    reducedMotion: 'reduce',
    serviceWorkers: 'block',
  })
  const errors = []
  page.setDefaultTimeout(6000)
  page.on('pageerror', (error) => errors.push(error.message))
  const requests = []
  const count = (suffix) =>
    requests.filter((u) => u.pathname.endsWith(suffix)).length
  const settings = () => count('/system/settings')
  const moduleGate = Promise.withResolvers()
  const pingGate = Promise.withResolvers()
  const listGate = Promise.withResolvers()
  const auditPages = []
  const auditGate = Promise.withResolvers()
  const taskQueries = []
  const blocked = []
  function pauseCheck() {
    const gate = Promise.withResolvers()
    blocked.push(gate)
    return gate
  }
  let slowReads = 0
  let holdPing = false
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64',
  )
  await page.context().route('**/*', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    requests.push(url)
    const ok = (data, traceId = 'fixture') =>
      route.fulfill({ json: { code: 0, message: '', data, traceId } })
    if (url.origin !== origin) return route.abort()
    if (request.isNavigationRequest())
      return route.fulfill({ contentType: 'text/html', body: html })
    if (/\/SettingsPage-.*\.js$/.test(path)) await moduleGate.promise
    if (!path.startsWith('/admin-api/')) return assets(route)
    const list = (items) => ({
      items,
      page: 1,
      pageSize: 20,
      total: items.length,
    })
    switch (request.method() + ' ' + path.slice('/admin-api/v1/'.length)) {
      case 'POST auth/refresh':
      case 'POST auth/login':
        return ok(user)
      case 'GET auth/me':
        if (blocked.length) await blocked.shift().promise
        return ok({
          admin,
          permissions,
          roles: [],
          policyVersion: '1',
          navigation,
          superAdmin: false,
        })
      case 'GET system/ping': {
        const actor = admin.id
        if (holdPing) await pingGate.promise
        return ok(
          { service: 'mock', version: actor, time: new Date().toISOString() },
          'actor-' + actor,
        )
      }
      case 'GET system/settings': {
        const n = Number(url.searchParams.get('page'))
        let keyword = url.searchParams.get('keyword') || '默认'
        if (keyword === '慢请求' && ++slowReads === 1) {
          await listGate.promise
          keyword = '旧结果'
        }
        const rows = Array.from({ length: 20 }, (_, i) => ({
          id: String(i + 1),
          code: 's_' + i,
          type: 'text',
          enabled: true,
          name: keyword + '记录 ' + n + '-' + i,
          value: 'sample',
        }))
        return ok({ ...list(rows), page: n, total: 200 })
      }
      case 'GET system/audit-logs': {
        const n = Number(url.searchParams.get('page'))
        auditPages.push(n)
        const attempt = auditPages.length
        if (attempt === 2) await auditGate.promise
        return ok({
          ...list([
            {
              id: String(attempt),
              actorName: '操作人',
              targetName: '日志 ' + n + '-' + attempt,
              targetType: 'menu',
              createdAt: '2026-01-01T00:00:00Z',
            },
          ]),
          actions: [],
          page: n,
          total: 100,
        })
      }
      case 'GET system/tasks':
        taskQueries.push(url.searchParams.get('keyword') || '')
        return ok(list([]))
      case 'GET system/administrators':
        return ok(list([]))
      case 'GET system/files':
        return ok(
          list([
            {
              id: '5',
              name: 'pixel.png',
              contentType: 'image/png',
              size: png.length,
              source: 'upload',
              status: 'ready',
              createdAt: '2026-01-01T00:00:00Z',
            },
          ]),
        )
      case 'GET system/files/5/content':
        return route.fulfill({
          body: png,
          contentType: 'application/octet-stream',
        })
      case 'GET system/schedules':
        return ok({
          ...list([
            {
              id: '7',
              name: '每日计划',
              lastTaskId: '123',
              lastStatus: 'succeeded',
              enabled: true,
              cron: '0 0 * * *',
              kind: 'test',
            },
          ]),
          timezone: 'UTC',
          kinds: [],
        })
      default:
        errors.push(request.method() + ' ' + path)
        return route.abort()
    }
  })

  const menu = role(page, 'navigation', '主导航')
  const tabs = role(page, 'navigation', '已打开页面')
  const tab = (name) => role(tabs, 'link', name)
  const names = () => tabs.getByRole('link').allTextContents()
  const main = page.locator('#main-content')
  const keyword = role(main, 'textbox', '关键词')
  const scroll = page.locator('.workspace-scroll-wrap')
  const visible = (text) =>
    expect(main.getByText(text, { exact: true }).first()).toBeVisible()
  const visit = (title) => menu.getByText(title, { exact: true }).click()
  const refresh = () => button(page, '刷新当前页面').click()
  const ready = () =>
    expect(main.locator('.management-table')).toHaveAttribute(
      'aria-busy',
      'false',
    )
  const go = (path) => page.goto(origin + base + path)
  const send = (event) =>
    page.evaluate((value) => {
      const channel = new BroadcastChannel('admin-api:auth:session')
      channel.postMessage(value)
      channel.close()
    }, event)
  const stored = () =>
    page.evaluate(() =>
      Object.entries(sessionStorage).filter(([k]) =>
        k.startsWith('admin:tabs:'),
      ),
    )

  async function cacheAndRefresh() {
    await go('/monitor')
    await visible('actor-1')
    const chunkCount = () =>
      requests.filter((u) => /\/SettingsPage-.*\.js$/.test(u.pathname)).length
    assert.equal(chunkCount(), 0)
    await menu.getByText('系统配置', { exact: true }).hover()
    await expect.poll(chunkCount).toBe(1)
    assert.equal(settings(), 0)
    await visit('系统配置')
    await expect(role(main, 'status', '正在加载页面')).toBeVisible()
    await tab('服务状态').click()
    await visible('actor-1')
    moduleGate.resolve()
    await page.waitForLoadState('networkidle')
    assert.equal(
      settings(),
      0,
      'finishing a hidden import must not mount its page',
    )
    await tab('系统配置').click()
    await visible('默认记录 1-0')
    assert.equal(chunkCount(), 1)
    await keyword.fill('筛选')
    await keyword.press('Enter')
    await visible('筛选记录 1-0')
    await page.locator('.el-pager').getByText('3', { exact: true }).click()
    await visible('筛选记录 3-0')
    await scroll.evaluate((el) => (el.scrollTop = 420))
    await expect(scroll).toHaveJSProperty('scrollTop', 420)
    await tab('服务状态').click()
    await visible('actor-1')
    const before = settings()
    const checks = count('/auth/me')
    await tab('系统配置').click()
    await visible('筛选记录 3-0')
    await expect(keyword).toHaveValue('筛选')
    await expect(scroll).toHaveJSProperty('scrollTop', 420)
    assert.equal(settings(), before)
    assert.equal(count('/auth/me'), checks + 1)
    await tab('服务状态').click()
    await refresh()
    await expect.poll(() => count('/system/ping')).toBe(2)
    await visit('配置副本')
    await visible('默认记录 1-0')
    await keyword.fill('副本')
    assert.deepEqual(await names(), [
      '工作台',
      '服务状态',
      '配置副本',
      '系统配置',
    ])
    await tab('系统配置').click()
    await visible('筛选记录 3-0')
    await refresh()
    await visible('默认记录 1-0')
    await expect(scroll).toHaveJSProperty('scrollTop', 0)
    await tab('配置副本').click()
    await expect(keyword).toHaveValue('副本')
    await tab('配置副本').click({ button: 'middle' })
    await expect(tab('配置副本')).toHaveCount(0)
    assert.equal(page.context().pages().length, 1)
    await tab('工作台').click({ button: 'middle' })
    await expect(tab('工作台')).toBeVisible()
    await visit('配置副本')
    await expect(keyword).toHaveValue('')
    await visit('账户安全')
    await page.locator('#current-password').fill('fixture-only')
    await tab('配置副本').click()
    await tab('账户安全').click()
    await expect(page.locator('#current-password')).toHaveValue('')
    const saved = await names()
    await page.reload()
    await expect(page.locator('#current-password')).toBeVisible()
    assert.deepEqual(await names(), saved)
    await tab('系统配置').click()
    await visible('默认记录 1-0')
    await keyword.fill('已缓存')
    await visit('文件管理')
    await visible('pixel.png')
    // Revoke this page while the guard is resolving a valid destination.
    permissions = ['system.setting.read']
    await tab('系统配置').click()
    await expect(page).toHaveURL(origin + base + '/settings')
    await expect(tab('文件管理')).toHaveCount(0)
    await expect(keyword).toHaveValue('')
    await visit('服务状态')
    await visible('服务状态')
    permissions = []
    await page.reload()
    await expect(tab('服务状态')).toBeVisible()
    await expect(tab('系统配置')).toHaveCount(0)
    await expect(tab('配置副本')).toHaveCount(0)
  }

  async function accountIsolation() {
    // The tab bar can render before the first automatic probe after reload.
    await expect(main.locator('.trace-cell')).toHaveText(['actor-1'])
    holdPing = true
    const before = count('/system/ping')
    await button(page, '立即检查').click()
    await expect.poll(() => count('/system/ping')).toBe(before + 1)
    await send('logout')
    await expect(button(page, '登录')).toBeVisible()
    assert.deepEqual(await stored(), [])
    Object.assign(admin, { id: '2', username: 'other', displayName: '用户二' })
    permissions = pages.map((p) => p.permission).filter(Boolean)
    holdPing = false
    await page.getByLabel('账号', { exact: true }).fill('other')
    await page.getByLabel('密码', { exact: true }).fill('fixture-login')
    await button(page, '登录').click()
    await visible('actor-2')
    pingGate.resolve()
    await visit('服务状态')
    await expect(main.locator('.trace-cell')).toHaveText(['actor-2', 'actor-2'])
    assert.deepEqual(await names(), ['工作台', '服务状态'])
  }

  async function cacheLimit() {
    await visit('系统配置')
    await visible('默认记录 1-0')
    await keyword.fill('最早')
    for (let i = 0; i < 9; i++) {
      await visit('页面' + i)
      await visible('基本信息')
    }
    await tab('系统配置').click()
    await expect(keyword).toHaveValue('最早')
    for (let i = 0; i < 10; i++) {
      await visit('页面' + i)
      await visible('基本信息')
    }
    await tab('系统配置').click()
    await expect(keyword).toHaveValue('')
    await tab('系统配置').click({ button: 'right' })
    await role(page, 'menuitem', '关闭其他标签').click()
    assert.deepEqual(await names(), ['工作台', '系统配置'])
  }

  async function interruptedRead() {
    await expect(main).toHaveCSS('animation-name', 'none')
    await page.emulateMedia({ reducedMotion: 'no-preference' })
    await expect(main).toHaveCSS('animation-name', 'workspace-enter')
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await keyword.fill('慢请求')
    await keyword.press('Enter')
    await expect.poll(() => slowReads).toBe(1)
    await visit('配置副本')
    await visible('默认记录 1-0')
    await keyword.fill('保留在副本')
    await tab('系统配置').click()
    await visible('慢请求记录 1-0')
    assert.equal(slowReads, 2)
    listGate.resolve()
    await page.waitForLoadState('networkidle')
    await visible('慢请求记录 1-0')
    await tab('配置副本').click()
    const before = settings()
    await tab('系统配置').click({ button: 'right' })
    await role(page, 'menuitem', '刷新页面').click()
    await expect(page).toHaveURL(origin + base + '/settings')
    await visible('默认记录 1-0')
    await expect(keyword).toHaveValue('')
    await tab('配置副本').click()
    await expect(keyword).toHaveValue('保留在副本')
    assert.equal(settings(), before + 1)
  }

  async function recheckDraft() {
    const read = () => count('/system/administrators')
    permissions.push('system.user.create')
    await visit('管理员管理')
    await expect.poll(read).toBe(1)
    await button(main, '新增管理员').click()
    const dialog = role(page, 'dialog', '新增管理员')
    const username = dialog.getByLabel('登录账号')
    await username.fill('unsaved_admin')
    permissions.push('system.role.read')
    await send('permissions')
    await expect.poll(read).toBe(2)
    await expect(username).toHaveValue('unsaved_admin')
    await expect(button(dialog, '保存')).toBeEnabled()
    permissions = permissions.filter((item) => item !== 'system.user.create')
    await send('permissions')
    await expect(dialog).toBeHidden()
    await expect(button(main, '新增管理员')).toHaveCount(0)
    await expect(tab('管理员管理')).toHaveAttribute('aria-current', 'page')
    assert.ok(!JSON.stringify(await stored()).includes('unsaved_admin'))

    permissions.push('system.setting.create')
    await visit('系统配置')
    await button(main, '新增配置').click()
    const editor = role(page, 'dialog', '新增配置')
    const code = editor.getByLabel('配置键')
    await code.fill('draft_only')
    permissions = permissions.filter((item) => item !== 'system.role.read')
    await page.goBack()
    await button(page, '继续编辑').click()
    await expect(code).toHaveValue('draft_only')
    await expect(page).toHaveURL(origin + base + '/settings')
    permissions = permissions.filter((item) => item !== 'system.setting.create')
    await send('permissions')
    await expect(editor).toBeHidden()
    await expect(button(main, '新增配置')).toHaveCount(0)
  }

  async function interruptedAudit() {
    await visit('操作日志')
    await visible('日志 1-1')
    await main.locator('.el-pager').getByText('3', { exact: true }).click()
    await expect.poll(() => auditPages).toEqual([1, 3])
    await tab('系统配置').click()
    await expect(keyword).toBeVisible()
    await tab('操作日志').click()
    await visible('日志 3-3')
    auditGate.resolve()
    await page.waitForLoadState('networkidle')
    await visible('日志 3-3')
    assert.deepEqual(auditPages, [1, 3, 3])
    await expect(main.locator('.el-pager .is-active')).toHaveText('3')
  }

  async function sidebarNavigation() {
    const group = menu.locator('.el-sub-menu').first()
    const settingsItem = menu
      .locator('.el-menu-item')
      .filter({ hasText: '系统配置' })
    await page.locator('.app-brand').focus()
    await page.keyboard.press('Tab')
    await expect(group).toBeFocused()
    await group.press('Space')
    await expect(settingsItem).toBeHidden()
    await group.press('Enter')
    await expect(settingsItem).toBeVisible()
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(settingsItem).toBeFocused()
    await page.route('**/auth/me', (route) => route.abort(), { times: 1 })
    await settingsItem.press('Enter')
    await expect(page.getByText('无法连接服务，请检查网络后重试')).toBeVisible()
    await expect(menu.locator('.el-menu-item.is-active')).toHaveText('操作日志')
    await expect(tab('操作日志')).toHaveAttribute('aria-current', 'page')
    await settingsItem.press('Space')
    await expect(tab('系统配置')).toHaveAttribute('aria-current', 'page')
    await expect(menu.locator('.el-menu-item.is-active')).toHaveText('系统配置')
  }

  async function overlappingTabActions() {
    async function contextAction(title, action) {
      await tab(title).click({ button: 'right' })
      const option = role(page, 'menuitem', action)
      await option.click()
      await expect(option).toBeHidden()
    }
    await contextAction('系统配置', '关闭其他标签')
    await keyword.fill('保留')
    await visit('配置副本')
    await visible('默认记录 1-0')
    await keyword.fill('应该刷新')
    await visit('页面0')
    await visible('基本信息')
    const first = pauseCheck()
    const second = pauseCheck()
    await contextAction('系统配置', '刷新页面')
    await expect.poll(() => blocked.length).toBe(1)
    await contextAction('配置副本', '刷新页面')
    await expect.poll(() => blocked.length).toBe(0)
    const done = page.waitForResponse('**/auth/me')
    first.resolve()
    await (await done).finished()
    await page.evaluate(() => new Promise(requestAnimationFrame))
    second.resolve()
    await expect(tab('配置副本')).toHaveAttribute('aria-current', 'page')
    await expect(keyword).toHaveValue('')
    await visible('默认记录 1-0')

    await tab('页面0').click()
    await visible('基本信息')
    const closing = pauseCheck()
    await tab('页面0').click({ button: 'middle' })
    await expect.poll(() => blocked.length).toBe(0)
    await tab('配置副本').click({ button: 'middle' })
    closing.resolve()
    await expect(tab('页面0')).toHaveCount(0)
    await expect(tab('配置副本')).toHaveCount(0)
    await expect(tab('系统配置')).toHaveAttribute('aria-current', 'page')
    await expect(keyword).toHaveValue('保留')
  }

  async function pollingAndPreviews() {
    // Drive just the app's timers, without sleeping for real five/ten second intervals.
    await page.clock.install()
    await visit('任务中心')
    await expect.poll(() => count('/system/tasks')).toBe(1)
    await ready()
    await page.clock.fastForward(5100)
    await expect.poll(() => count('/system/tasks')).toBe(2)
    await ready()
    await visit('文件管理')
    await visible('pixel.png')
    const files = count('/system/files')
    await page.clock.fastForward(5100)
    await expect.poll(() => count('/system/files')).toBe(files + 1)
    await ready()
    assert.equal(count('/system/tasks'), 2)
    await button(main, '预览').click()
    const image = page.locator('.preview-image img')
    await expect(image).toBeVisible()
    const src = await image.getAttribute('src')
    assert.match(src, /^blob:/)
    await page.goBack()
    await expect(role(page, 'dialog', '文件预览')).toBeHidden()
    await expect(page).toHaveURL(origin + base + '/tasks')
    assert.equal(
      await page.evaluate(
        (url) =>
          fetch(url).then(
            () => true,
            () => false,
          ),
        src,
      ),
      false,
    )
    await page.clock.fastForward(5100)
    await expect.poll(() => count('/system/tasks')).toBe(3)
    await ready()
    assert.equal(count('/system/files'), files + 1)
    if (full) {
      await visit('定时任务')
      await visible('每日计划')
      await page.clock.fastForward(10100)
      await expect.poll(() => count('/system/schedules')).toBe(2)
      await ready()
      assert.equal(count('/system/tasks'), 3)
      await main.getByRole('link', { name: /#123/ }).click()
      await expect(keyword).toHaveValue('123')
      await ready()
      assert.deepEqual(taskQueries.slice(3), ['123'])
      await tab('定时任务').click()
      await visible('每日计划')
      await tab('任务中心').click()
      await expect(keyword).toHaveValue('123')
      await expect(page).toHaveURL(origin + base + '/tasks?taskId=123')
      assert.ok(!JSON.stringify(await stored()).includes('taskId'))
      await page.clock.fastForward(10100)
      await expect.poll(() => taskQueries.length).toBe(5)
      await ready()
      assert.equal(count('/system/schedules'), 2)
      await keyword.fill('456')
      await keyword.press('Enter')
      await expect.poll(() => taskQueries.at(-1)).toBe('456')
      await ready()
      await tab('定时任务').click()
      await visible('每日计划')
      await tab('任务中心').click()
      await expect(keyword).toHaveValue('456')
      await tab('定时任务').click()
      await main.getByRole('link', { name: /#123/ }).click()
      await expect(keyword).toHaveValue('123')
      await ready()
      assert.deepEqual(taskQueries.slice(3), ['123', '123', '456', '123'])
      await button(page, '重置').click()
      await expect(page).toHaveURL(origin + base + '/tasks')
      await expect(keyword).toHaveValue('')
    }
    permissions = []
    await send('permissions')
    await expect(page).toHaveURL(origin + base + '/forbidden')
    await expect(tab('任务中心')).toHaveCount(0)
    await expect(tab('文件管理')).toHaveCount(0)
  }

  try {
    for (const check of [
      cacheAndRefresh,
      accountIsolation,
      cacheLimit,
      interruptedRead,
      recheckDraft,
      interruptedAudit,
      sidebarNavigation,
      overlappingTabActions,
      pollingAndPreviews,
    ]) {
      await check()
      assert.deepEqual(errors, [])
      console.log('PASS', check.name)
    }
  } finally {
    moduleGate.resolve()
    pingGate.resolve()
    listGate.resolve()
    auditGate.resolve()
    for (const gate of blocked) gate.resolve()
    await page.context().close()
  }
}
