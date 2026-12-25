// Exercise the compiled Vue app. Every request, including authentication and
// writes, is handled in this disposable browser context, never by a live API.
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium, expect, role, button } from './browser-tools.mjs'
import { checkWorkspace } from './workspace-smoke.mjs'

const dist = process.argv[2]
  ? resolve(process.argv[2])
  : fileURLToPath(new URL('../dist', import.meta.url))
const html = await readFile(join(dist, 'index.html'), 'utf8')
const base = html.match(/src="((?:\/[\w-]+)*)\/assets\/[\w.-]+\.js"/)?.[1]
assert.notEqual(base, undefined, 'Missing Vue entry point in dist/index.html')
const origin = 'https://admin.invalid'
const traceId = '1234567890abcdef1234567890abcdef'
const admin = { id: '1', username: 'tester', displayName: '验收用户' }
const pages = [
  ['菜单管理', '/system/menus', 'system/menus/MenusPage', 'menu', 'Menu'],
  [
    '字典管理',
    '/system/dictionaries',
    'system/settings/DictionariesPage',
    'dictionary',
    'Collection',
  ],
  [
    '系统配置',
    '/system/settings',
    'system/settings/SettingsPage',
    'setting',
    'Setting',
  ],
  [
    '操作日志',
    '/system/audit-logs',
    'system/audit/AuditLogsPage',
    'audit',
    'Document',
  ],
  ['项目信息', '/about', 'about/pages/AboutPage', '', 'InfoFilled'],
].map(([title, path, component, resource, icon], index) => ({
  id: String(index + 2),
  title,
  component,
  path,
  icon,
  active: true,
  enabled: true,
  hidden: false,
  builtIn: true,
  assigned: false,
  permission: resource ? 'system.' + resource + '.read' : '',
  buttons: [],
  requires: [],
  sort: path === '/about' ? 999999 : (index + 1) * 10,
}))
const group = {
  id: '1',
  title: '概览',
  sort: 10,
  icon: 'DataBoard',
  builtIn: false,
  enabled: true,
  hidden: false,
  pages,
}
const navigation = { revision: '1', groups: [group] }
const moves = []
let loggedIn = false
let restricted = false
const session = {
  admin,
  accessToken: 'fixture',
  expiresAt: '2099-01-01T00:00:00Z',
}
const permissions = [
  ...pages.map((p) => p.permission).filter(Boolean),
  'system.menu.create',
  'system.menu.delete',
  'system.menu.update',
  'system.menu.manage',
  'system.dictionary.create',
  'system.dictionary.update',
  'system.setting.create',
  'system.setting.update',
  'system.setting.delete',
]
const dictionary = {
  id: '11',
  code: 'order_status',
  name: '订单状态',
  enabled: true,
  revision: '1',
  description: '审批流程使用的可选状态',
  itemCount: 1,
}
const item = { value: 'pending', label: '待处理', sort: 10, enabled: true }
const example = {
  id: '21',
  code: 'demo_json',
  name: '导航偏好',
  enabled: true,
  revision: '1',
  description: '默认展开区域与首页栏位',
  type: 'json',
  value: '{"id":9007199254740993}',
}
const retention = {
  id: '24',
  code: 'audit_retention_days',
  name: '操作日志保留天数',
  enabled: true,
  revision: '1',
  description: '0 表示永久保留',
  type: 'integer',
  value: '0',
}
const settings = [
  example,
  retention,
  {
    id: '23',
    code: 'site_title',
    name: '站点名称',
    enabled: false,
    revision: '1',
    description: '显示在页面标题栏',
    type: 'text',
    value: '运营中心',
  },
]
const errors = []
const requestedPages = []
let remainingSettings = 181
const list = (items) => ({ items, total: items.length, page: 1, pageSize: 20 })
async function intercept(route) {
  const request = route.request()
  const url = new URL(request.url())
  const path = url.pathname
  const ok = (data) =>
    route.fulfill({ json: { code: 0, message: '', data, traceId } })
  if (url.origin === origin) {
    if (
      request.isNavigationRequest() &&
      pages.some((p) => path === base + p.path)
    )
      return route.fulfill({ contentType: 'text/html', body: html })
    const file = path.slice(base.length + 1)
    if (
      path.startsWith(base + '/') &&
      /^(?:assets\/[\w.-]+|seed\.svg)$/.test(file)
    )
      return route.fulfill({ path: join(dist, file) })
    if (request.method() !== 'GET' && request.headers()['x-csrf'] !== '1')
      errors.push('Missing X-CSRF on ' + path)
    if (
      (path.includes('/system/') || path.endsWith('/auth/me')) &&
      request.headers()['authorization'] !== 'Bearer ' + session.accessToken
    )
      errors.push('Missing bearer token on ' + path)
    switch (request.method() + ' ' + path) {
      case 'POST /admin-api/v1/auth/refresh':
        if (!request.headers()['x-refresh-key'])
          errors.push('Missing X-Refresh-Key')
        if (!loggedIn)
          return route.fulfill({
            status: 401,
            json: { code: 100401, message: 'expired', traceId },
          })
        return ok(session)
      case 'POST /admin-api/v1/auth/login':
        loggedIn = request.postDataJSON().username === admin.username
        return ok(session)
      case 'GET /admin-api/v1/auth/me':
        return ok({
          admin,
          permissions: restricted ? ['system.setting.read'] : permissions,
          roles: [],
          policyVersion: '1',
          navigation,
          superAdmin: !restricted,
        })
      case 'GET /admin-api/v1/system/menus':
        return ok(navigation)
      case 'PUT /admin-api/v1/system/menus/3': {
        const body = request.postDataJSON()
        const target = pages.find((p) => p.id === '3')
        if (
          body.revision !== navigation.revision ||
          body.parentId !== group.id ||
          body.title !== target.title ||
          !Number.isInteger(body.sort)
        )
          errors.push('Invalid menu reorder mutation')
        moves.push(body.revision)
        target.sort = body.sort
        pages.sort((a, b) => a.sort - b.sort || Number(a.id) - Number(b.id))
        navigation.revision = String(Number(navigation.revision) + 1)
        return ok(navigation)
      }
      case 'GET /admin-api/v1/system/dictionaries':
        return ok(list([dictionary]))
      case 'GET /admin-api/v1/system/dictionaries/11':
        return ok({ record: dictionary, items: [item] })
      case 'GET /admin-api/v1/system/settings': {
        const keyword = url.searchParams.get('keyword')
        if (keyword === '分页') {
          const page = Number(url.searchParams.get('page'))
          requestedPages.push(page)
          const items =
            (page - 1) * 20 < remainingSettings
              ? [{ ...example, name: `分页记录 ${page}` }]
              : []
          return ok({ ...list(items), total: remainingSettings, page })
        }
        if (keyword === '故障')
          return route.fulfill({
            status: 503,
            json: { code: 100503, message: 'offline', traceId },
          })
        return ok(
          list(settings.filter((row) => row.name.includes(keyword || ''))),
        )
      }
      case 'POST /admin-api/v1/system/settings': {
        const created = { id: '22', revision: '1', ...request.postDataJSON() }
        settings.push(created)
        return ok(created)
      }
      case 'PUT /admin-api/v1/system/settings/24': {
        const change = request.postDataJSON()
        if (change.revision !== retention.revision)
          errors.push('Missing setting revision')
        Object.assign(retention, change, { revision: '2' })
        return ok({ success: true })
      }
      case 'DELETE /admin-api/v1/system/settings/24':
        if (retention.enabled || url.searchParams.get('revision') !== '2')
          errors.push('Deleting an enabled or stale setting')
        settings.splice(settings.indexOf(retention), 1)
        return ok({ success: true })
      case 'GET /admin-api/v1/system/audit-logs':
        return ok({ ...list([]), actions: [] })
    }
  }
  errors.push(request.method() + ' ' + path)
  return route.abort()
}

const dialog = (name) => role(page, 'dialog', name)
const desktop = { width: 1360, height: 900 }
const mobile = { width: 390, height: 844 }
const browser = await chromium.launch()
const page = await browser.newPage({
  viewport: desktop,
  locale: 'zh-CN',
  timezoneId: 'Asia/Shanghai',
  reducedMotion: 'reduce',
  serviceWorkers: 'block',
})
page.setDefaultTimeout(6000)
page.on('pageerror', (error) => errors.push(error.message))
const menu = role(page, 'navigation', '主导航')
const tabs = role(page, 'navigation', '已打开页面')
const visit = (title) => menu.getByText(title, { exact: true }).click()
const row = (title) =>
  page
    .locator('.menu-table tr')
    .filter({ has: page.getByText(title, { exact: true }) })

async function checkLogin() {
  await page.goto(origin + base + '/system/menus')
  await button(page, '登录').click()
  await expect(page.getByRole('alert')).toContainText('请输入账号和密码')
  await page.getByLabel('账号', { exact: true }).fill(admin.username)
  const password = page.getByLabel('密码', { exact: true })
  await password.fill('fixture-login')
  await password.press('Enter')
  await expect(page).toHaveURL(origin + base + '/system/menus')
  assert.equal(loggedIn, true)
  await button(page, '收起导航').click()
  await button(page, '展开导航').click()
  await expect(role(tabs, 'link', '菜单管理')).toHaveAttribute(
    'aria-current',
    'page',
  )
}

async function checkStepper(form) {
  const sort = role(form, 'spinbutton', '排序')
  const minus = form.locator('.el-input-number__decrease')
  const plus = form.locator('.el-input-number__increase')
  await expect(sort).toHaveValue('10')
  const [left, center, right] = await Promise.all(
    [minus, sort, plus].map((el) => el.boundingBox()),
  )
  assert.ok(
    left.x < center.x && center.x < right.x && Math.abs(left.y - right.y) < 1,
    'Sort controls must flank the value horizontally',
  )
  await minus.click()
  await expect(sort).toHaveValue('9')
  await plus.click()
  await expect(sort).toHaveValue('10')
}

async function checkMenus() {
  const actions = row('概览').locator('td').last().getByRole('button')
  await expect(actions).toHaveCount(3)
  const positions = await actions.evaluateAll((buttons) =>
    buttons.map((button) => button.getBoundingClientRect().top),
  )
  assert.ok(
    Math.max(...positions) - Math.min(...positions) < 1,
    'menu row actions wrap to a second line',
  )
  const digits = row('项目信息').getByText('999999', { exact: true })
  await expect(digits).toBeVisible()
  assert.ok(
    await digits.evaluate(
      (cell) =>
        cell.clientHeight <=
        Math.ceil(parseFloat(getComputedStyle(cell).lineHeight)),
    ),
    'maximum menu sort value wraps',
  )
  await button(row('概览'), '编辑').click()
  const form = dialog('编辑目录')
  await checkStepper(form)
  const trigger = form.locator('.icon-trigger')
  const picker = dialog('选择图标')
  const search = role(picker, 'textbox', '搜索图标')
  const icons = role(picker, 'group', '图标列表')
  await trigger.click()
  await expect(button(icons, 'DataBoard')).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await expect(search).toBeFocused()
  await search.press('Enter')
  await expect(picker).toBeHidden()
  await expect(trigger).toHaveText('DataBoard')
  await trigger.click()
  await button(picker, '常用').click()
  await expect(button(icons, 'House')).toBeVisible()
  await search.fill('无匹配项')
  await search.press('Enter')
  await expect(picker.getByRole('status')).toContainText('未找到匹配图标')
  await search.fill('打印')
  await expect(button(icons, 'Printer')).toBeVisible()
  await search.press('Enter')
  await expect(trigger).toHaveText('Printer')
  await trigger.click()
  await button(picker, '最近使用').click()
  await expect(icons.getByRole('button').first()).toHaveAttribute(
    'aria-label',
    'Printer',
  )
  await page.keyboard.press('Escape')
  await expect(picker).toBeHidden()
  await button(form, '取消').click()
  await button(page, '放弃修改').click()
  await expect(form).toBeHidden()
  await button(row('概览'), '新增菜单').click()
  await expect(dialog('新增菜单')).toContainText('概览')
  await button(dialog('新增菜单'), '取消').click()
  await button(row('菜单管理'), '新增按钮').click()
  await expect(dialog('新增按钮')).toContainText('菜单管理')
  const leaving = await dialog('新增按钮').elementHandle()
  await button(dialog('新增按钮'), '取消').click()
  await page.evaluate(() => new Promise(requestAnimationFrame))
  assert.ok(
    await leaving.evaluate(
      (el) => !el.getClientRects().length || !!el.querySelector('form'),
    ),
    'dialog flashes an empty form during close',
  )
  await expect(dialog('新增按钮')).toBeHidden()
  await leaving.dispose()
}

async function checkReordering() {
  const handle = button(page, '调整排序，字典管理')
  const search = role(page, 'textbox', '搜索菜单')
  const order = async (titles) => {
    await expect(menu.locator('.el-menu-item')).toHaveText(titles)
    await expect(
      page.locator('.menu-table .node-name.menu .node-label'),
    ).toHaveText(titles)
    await expect(handle).toBeEnabled()
  }
  const initial = pages.map((item) => item.title)
  await order(initial)
  const headers = page.locator('.menu-table thead th')
  const status = await headers.filter({ hasText: '状态' }).boundingBox()
  const actions = await headers.filter({ hasText: '操作' }).boundingBox()
  assert.ok(
    status && actions && status.x + status.width <= actions.x + 1,
    'the pinned actions must not obscure menu status on desktop',
  )
  await search.fill('字典')
  await expect(handle).toBeDisabled()
  await search.fill('')
  await expect(handle).toBeEnabled()
  await handle.dragTo(row('概览'))
  assert.deepEqual(moves, [])
  await handle.dragTo(row('菜单管理'))
  const reordered = [initial[1], initial[0], ...initial.slice(2)]
  await order(reordered)
  await handle.press('Alt+ArrowDown')
  await order(initial)
  await handle.press('Alt+ArrowUp')
  await order(reordered)
  assert.deepEqual(moves, ['1', '2', '3'])
}

async function checkDraft(title) {
  const add = button(page, title)
  await add.click()
  const form = dialog(title)
  const key = form.getByRole('textbox').first()
  await key.fill('dev.0001')
  await key.press('Tab')
  await expect(form.getByText(/仅限小写字母、数字和下划线/)).toBeVisible()
  await key.fill('dev_0001')
  await form.click({ position: { x: 12, y: 94 } })
  await expect(form).toBeVisible()
  await expect(form.getByText(/仅限小写字母、数字和下划线/)).toBeHidden()
  await page.keyboard.press('Escape')
  await button(page, '继续编辑').click()
  await expect(key).toHaveValue('dev_0001')
  await button(form, '取消').click()
  await button(page, '放弃修改').click()
  await expect(form).toBeHidden()
  await add.click()
  await expect(key).toHaveValue('')
  await button(form, '取消').click()
  await expect(form).toBeHidden()
}

async function checkDictionaries() {
  await visit('字典管理')
  await expect(page.getByText('待处理', { exact: true })).toBeVisible()
  await button(page, '编辑字典').click()
  const edit = dialog('编辑字典')
  await expect(edit.getByLabel('第 1 项字典值')).toHaveValue('pending')
  await button(edit, '取消').click()
  await expect(edit).toBeHidden()
  await checkDraft('新增字典')
}

async function checkDraftNavigation() {
  await visit('系统配置')
  await button(page, '新增配置').click()
  const form = dialog('新增配置')
  const key = form.getByLabel('配置键')
  await key.fill('draft_only')
  // Trigger a real history traversal and let the router restore the URL
  // after cancellation. A Vue guard must leave the editing page mounted.
  await page.goBack()
  await button(page, '继续编辑').click()
  await expect(page).toHaveURL(origin + base + '/system/settings')
  await expect(key).toHaveValue('draft_only')
  const blocksUnload = () =>
    page.evaluate(() => {
      const event = new Event('beforeunload', { cancelable: true })
      return !window.dispatchEvent(event)
    })
  assert.equal(await blocksUnload(), true)
  await page.goBack()
  await button(page, '放弃修改').click()
  await expect(page).toHaveURL(origin + base + '/system/dictionaries')
  await expect(page.getByText('待处理', { exact: true })).toBeVisible()
  await expect(form).toBeHidden()
  assert.equal(await blocksUnload(), false)
}

async function checkConfirmationNavigation() {
  await visit('系统配置')
  const setting = page.getByRole('row').filter({ hasText: '站点名称' })
  await button(setting, '删除').click()
  const message = page.getByText('确定删除配置“站点名称”？此操作无法撤销。')
  await expect(message).toBeVisible()
  // The interceptor rejects any deletion of this row, including on route disposal.
  await page.goBack()
  await expect(page).toHaveURL(origin + base + '/system/dictionaries')
  await expect(message).toBeHidden()
  await expect(page.getByText('待处理', { exact: true })).toBeVisible()
}

async function checkOrdinarySetting() {
  await visit('系统配置')
  const setting = page.getByRole('row').filter({ hasText: retention.code })
  await expect(setting.getByText('0', { exact: true })).toBeVisible()
  await expect(button(setting, '删除')).toBeDisabled()
  await button(setting, '编辑').click()
  const edit = dialog('编辑配置')
  await expect(edit.getByLabel('配置键')).toBeDisabled()
  await edit.getByLabel('配置名称').fill('保留天数')
  await edit.getByLabel('说明').fill('自定义说明')
  await edit.getByLabel('配置值').fill('1')
  await edit.getByRole('switch').press('Space')
  await button(edit, '保存配置').click()
  await expect(edit).toBeHidden()
  await expect(setting.getByText('保留天数', { exact: true })).toBeVisible()
  assert.equal(retention.description, '自定义说明')
  assert.equal(retention.value, '1')
  assert.equal(retention.enabled, false)
  await button(setting, '删除').click()
  await button(page.locator('.el-message-box'), '删除').click()
  await expect(setting).toHaveCount(0)
}

async function checkSettings() {
  await visit('系统配置')
  await checkDraft('新增配置')
  await expect(page.getByText(/9007199254740993/)).toHaveCount(0)
  await button(page, '查看 JSON').click()
  const preview = dialog('导航偏好 · JSON 配置值')
  await expect(preview.locator('pre')).toHaveText(
    /\{\n  "id": 9007199254740993\n\}/,
  )
  assert.ok(
    (await preview.locator('.admin-dialog').boundingBox()).width <= 610,
    'JSON preview must not fill desktop width',
  )
  await preview.click({ position: { x: 12, y: 94 } })
  await expect(preview).toBeHidden()
  await button(page, '新增配置').click()
  const add = dialog('新增配置')
  await add.getByLabel('配置键').fill('flag_name')
  await add.getByLabel('配置名称').fill('布尔开关标识')
  await add.getByLabel('配置值').fill('text.with.dots')
  await button(add, '保存配置').click()
  await expect(add).toBeHidden()
  await expect(page.getByText('text.with.dots')).toBeVisible()
  assert.equal(settings.length, 3)
  assert.equal(settings[2].code, 'flag_name')
  const keyword = role(page, 'textbox', '关键词')
  await keyword.fill(' 布尔 ')
  await keyword.press('Enter')
  await expect(button(page, '查看 JSON')).toBeHidden()
  await expect(page.getByText('text.with.dots')).toBeVisible()
  await button(page, '重置').click()
  await expect(keyword).toHaveValue('')
  await expect(button(page, '查看 JSON')).toBeVisible()
  await keyword.fill('故障')
  await keyword.press('Enter')
  const notice = page.getByRole('alert').filter({ hasText: '服务暂时不可用' })
  await expect(notice).toContainText(traceId)
  await expect(notice).not.toContainText('offline')
  // Capture writes inside the test browser; do not change the host clipboard.
  await page.evaluate(() => {
    Object.defineProperty(navigator, 'clipboard', {
      value: {
        async writeText(text) {
          window.copied = text
        },
      },
    })
  })
  await button(notice, '复制 Trace ID').click()
  assert.equal(await page.evaluate(() => window.copied), traceId)
  await page.evaluate(() => {
    navigator.clipboard.writeText = async () => {
      throw new Error('unavailable')
    }
  })
  await button(notice, '复制 Trace ID').click()
  await expect(page.getByText(/请手动复制 Trace ID/)).toBeVisible()
  assert.equal(
    await page.evaluate(() => window.getSelection().toString()),
    traceId,
  )
  await button(page, '重置').click()
  await expect(button(page, '查看 JSON')).toBeVisible()
}

async function checkPaging() {
  const keyword = role(page, 'textbox', '关键词')
  const pager = page.locator('.el-pager')
  await keyword.fill('分页')
  await keyword.press('Enter')
  await pager.getByText('10', { exact: true }).click()
  await expect(page.getByText('分页记录 10', { exact: true })).toBeVisible()
  remainingSettings = 21
  await button(page, '刷新配置列表').click()
  await expect(page.getByText('分页记录 2', { exact: true })).toBeVisible()
  await expect(pager.locator('.is-active')).toHaveText('2')
  remainingSettings = 0
  await button(page, '刷新配置列表').click()
  await expect(page.getByText('暂无配置，可新增业务参数')).toBeVisible()
  await expect(pager.locator('.is-active')).toHaveText('1')
  await button(page, '重置').click()
  await expect(button(page, '查看 JSON')).toBeVisible()
  assert.deepEqual(requestedPages, [1, 10, 10, 2, 2])
}

async function checkAudit() {
  await visit('操作日志')
  const trigger = page.getByRole('button', { name: /^操作日期，/ })
  await trigger.click()
  const panel = role(page, 'group', '操作日期')
  await expect(panel.locator('input[type=date]')).toHaveCount(0)
  await expect(
    role(panel, 'group', '选择日期').getByRole('button'),
  ).toHaveCount(42)
  await button(panel, '近 7 天').click()
  const response = page.waitForResponse(
    (res) =>
      res.url().includes('/system/audit-logs?') &&
      !!new URL(res.url()).searchParams.get('from'),
  )
  await button(panel, '确定').click()
  const params = new URL((await response).url()).searchParams
  assert.equal(
    Date.parse(params.get('to')) - Date.parse(params.get('from')),
    7 * 86400000,
  )
  await button(page, '高级筛选').click()
  const trace = role(page, 'textbox', 'Trace ID')
  await trace.fill(traceId)
  await Promise.all([
    page.waitForResponse(
      (res) => new URL(res.url()).searchParams.get('traceId') === traceId,
    ),
    trace.press('Enter'),
  ])
  await button(page, '收起筛选').click()
  const label = page.getByText('Trace ID：' + traceId, { exact: true })
  await expect(label).toBeVisible()
  await button(page, '重置').click()
  await expect(label).toHaveCount(0)
  await expect(trigger).toContainText('默认最近 90 天')
}

async function checkTabs() {
  await page.setViewportSize(mobile)
  const left = button(page, '向左滚动页签')
  const right = button(page, '向右滚动页签')
  await left.click()
  await expect(right).toBeEnabled()
  await right.click()
  await expect(left).toBeEnabled()
  await role(tabs, 'link', '操作日志').click({ button: 'right' })
  await role(page, 'menuitem', '关闭其他标签').click()
  await expect(tabs.getByRole('link')).toHaveCount(1)
  await expect(left).toBeHidden()
  await button(page, '打开导航菜单').click()
  await visit('菜单管理')
  await expect(dialog('导航菜单')).toBeHidden()
  await button(page, '概览操作').click()
  await role(page, 'menuitem', '编辑').click()
  const edit = dialog('编辑目录')
  await checkStepper(edit)
  const box = await edit.locator('.admin-dialog').boundingBox()
  assert.ok(
    box.x >= 0 && box.x + box.width <= mobile.width,
    'Dialog exceeds viewport',
  )
  await button(edit, '取消').click()
  await expect(edit).toBeHidden()
}

async function checkReadOnly() {
  restricted = true
  await page.setViewportSize(desktop)
  await page.reload()
  await expect(role(page, 'heading', '暂无访问权限')).toBeVisible()
  await expect(menu.getByText('菜单管理')).toHaveCount(0)
  await visit('系统配置')
  await expect(button(page, '查看 JSON')).toBeVisible()
  await expect(button(page, '新增配置')).toHaveCount(0)
}

async function checkTableOptions() {
  const table = page.locator('.user-table')
  const column = (label) =>
    table.locator('th').filter({ has: page.getByText(label, { exact: true }) })
  const options = button(page, '表格设置')
  const type = column('类型')
  await expect(type).toBeVisible()
  const { x, y, width, height } = await type.boundingBox()
  await page.mouse.move(x + width - 4, y + height / 2)
  await page.mouse.down()
  await page.mouse.move(x + width + 40, y + height / 2, { steps: 5 })
  await page.mouse.up()
  const columnWidth = async () => Math.round((await type.boundingBox()).width)
  await expect.poll(columnWidth).toBeGreaterThan(width + 25)
  const resized = await columnWidth()
  await options.click()
  const fixed = role(page, 'checkbox', '配置')
  await expect(fixed).toBeChecked()
  await expect(fixed).toBeDisabled()
  const popup = page.locator('.table-options')
  await popup.getByText('说明', { exact: true }).click()
  await popup.getByText('紧凑', { exact: true }).click()
  await expect(role(page, 'radio', '紧凑')).toBeChecked()
  await expect(column('说明')).toHaveCount(0)
  await options.click()
  await page.reload()
  await expect(table).toHaveClass(/is-compact/)
  await expect(column('说明')).toHaveCount(0)
  await expect(column('操作')).toBeVisible()
  await expect.poll(columnWidth).toBe(resized)
  await options.click()
  await button(popup, '恢复默认').click()
  await expect(column('说明')).toBeVisible()
  await expect(table).not.toHaveClass(/is-compact/)
  await expect.poll(columnWidth).toBe(Math.round(width))
  await options.click()
}

async function checkBuildInfo() {
  await visit('项目信息')
  await expect(role(page, 'heading', '基本信息')).toBeVisible()
  const info = (label) =>
    page
      .locator('.el-descriptions tr')
      .filter({ has: page.getByText(label, { exact: true }) })
      .locator('td')
      .last()
  const pkg = JSON.parse(
    await readFile(new URL('../package.json', import.meta.url), 'utf8'),
  )
  await expect(info('管理端版本')).toHaveText(pkg.version)
  await expect(info('源码版本')).toHaveText(
    /^(local|[0-9a-f]{12,64}(-dirty)?)$/,
  )
  const time = info('构建时间').locator('time')
  await expect(time).toBeVisible()
  const builtAt = await time.getAttribute('datetime')
  assert.equal(new Date(builtAt).toISOString(), builtAt)
  await expect(time).toHaveText(
    await page.evaluate(
      (value) =>
        new Date(value).toLocaleString('zh-CN', {
          hour12: false,
          timeZoneName: 'short',
        }),
      builtAt,
    ),
  )
}

try {
  await page.context().route('**/*', intercept)
  for (const check of [
    checkLogin,
    checkMenus,
    checkReordering,
    checkDictionaries,
    checkDraftNavigation,
    checkConfirmationNavigation,
    checkOrdinarySetting,
    checkSettings,
    checkPaging,
    checkAudit,
    checkTabs,
    checkReadOnly,
    checkTableOptions,
    checkBuildInfo,
  ]) {
    await check()
    assert.deepEqual(errors, [])
    console.log('PASS', check.name)
  }
  await checkWorkspace(browser, origin, base, html, intercept)
  assert.deepEqual(errors, [])
} catch (error) {
  if (errors.length)
    console.error('Unexpected requests or script errors:', errors)
  throw error
} finally {
  await browser.close()
}
