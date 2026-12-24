// Only scripts/test-deployment.py supplies a disposable gateway and password.
// Do not read a developer's dotenv or accept a URL on the command line.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { chromium, expect as uiExpect, role, button } from './browser-tools.mjs'

const { project, port, base, password } = JSON.parse(readFileSync(0, 'utf8'))
assert.match(project, /^e2e-[a-f0-9]{16}(-mini)?$/)
assert.match(port, /^\d{1,5}$/)
assert.match(base, /^\/(?:[\w-]+\/)*$/)
const origin = new URL('http://127.0.0.1:' + port).origin
const browser = await chromium.launch()
const page = await browser.newPage({
  viewport: { width: 1360, height: 900 },
  locale: 'zh-CN',
  reducedMotion: 'reduce',
  serviceWorkers: 'block',
})
const timeout = 12000
page.setDefaultTimeout(timeout)
const expect = uiExpect.configure({ timeout })
const failures = new Set()
const apiPath = '/admin-api/v1/'
const authPath = apiPath + 'auth/'
const protectedURL = origin + base + 'system/menus'
page.on('pageerror', () => failures.add('script error'))
page.on('requestfailed', (request) => {
  if (new URL(request.url()).pathname.startsWith(apiPath))
    failures.add('API request failed')
})
page.on('response', (response) => {
  if (response.status() >= 400) failures.add(response)
})
await page.route('**/*', (route) => {
  const request = route.request()
  const url = new URL(request.url())
  if (
    url.origin === origin &&
    (request.method() === 'GET' ||
      (request.method() === 'POST' &&
        ['login', 'refresh', 'logout'].some(
          (name) => url.pathname === authPath + name,
        )))
  )
    return route.continue()
  failures.add('unexpected request')
  return route.abort()
})

async function request(method, endpoint, action) {
  const [response] = await Promise.all([
    page.waitForResponse(
      (res) =>
        res.request().method() === method &&
        new URL(res.url()).pathname === apiPath + endpoint,
    ),
    action(),
  ])
  return response
}
async function success(response) {
  assert.ok(response.ok())
  const { code, data } = await response.json()
  assert.equal(code, 0)
  return data
}

// A full navigation starts a fresh store. Only these two anonymous visits
// (before login and after logout) may return a refresh 401.
async function checkSignedOut() {
  const response = await request('POST', 'auth/refresh', () =>
    page.goto(protectedURL),
  )
  assert.equal(response.status(), 401)
  assert.equal((await response.json()).code, 100401)
  failures.delete(response)
  await expect(button(page, '登录')).toBeVisible()
  const url = new URL(page.url())
  assert.equal(url.pathname, base + 'login')
  assert.equal(url.searchParams.get('redirect'), '/system/menus')
  await expect(menu).toBeHidden()
}

const menu = role(page, 'navigation', '主导航')
const pages = [
  ['管理员管理', 'system/administrators', 'username'],
  ['角色管理', 'system/roles', 'code'],
  ['字典管理', 'system/dictionaries'],
  ['系统配置', 'system/settings', 'code'],
  ['文件管理', 'system/files', 'name'],
  ['任务中心', 'system/tasks', 'id'],
  ...(!project.endsWith('-mini')
    ? [['定时任务', 'system/schedules', 'name']]
    : []),
  ['会员管理', 'member/users', 'username'],
  ['操作日志', 'system/audit-logs', 'actionName'],
]
async function checkTable(count) {
  const table = page.locator('.management-table[aria-busy="false"] .user-table')
  await expect(table).toBeVisible()
  const rows = table.locator('.el-table__row:visible')
  await expect(rows).toHaveCount(count)
  if (count === 0) {
    const empty = table.locator('.el-table__empty-text')
    await expect(empty).toBeVisible()
    await expect(empty).toHaveText(/^暂无/)
  }
  return rows
}
async function checkDictionaries(items) {
  if (!items.length) {
    const empty = page.locator('.plain-empty[aria-busy="false"]')
    await expect(empty).toBeVisible()
    await expect(empty).toHaveText('暂无字典')
    return
  }
  const nav = page.locator('.dictionary-nav[aria-busy="false"]')
  await expect(nav.getByRole('button')).toHaveCount(items.length)
  await expect(nav.locator('[aria-pressed="true"]')).toContainText(
    items[0].code,
  )
  // The selected dictionary loads its items in a separate request.
  await checkTable(items[0].itemCount)
}
async function checkPage(title, endpoint, field) {
  const link = menu.getByText(title, { exact: true })
  if (title === '会员管理' && !(await link.isVisible()))
    await menu.getByText('业务管理', { exact: true }).click()
  const { items, total } = await success(
    await request('GET', endpoint, () => link.click()),
  )
  assert.ok(Array.isArray(items))
  await expect(role(page, 'heading', title)).toBeVisible()
  if (title === '字典管理') await checkDictionaries(items)
  else {
    const rows = await checkTable(items.length)
    if (items.length) {
      assert.ok(items[0][field])
      await expect(rows.first()).toContainText(items[0][field])
    }
    await expect(page.locator('.table-pagination > span')).toHaveText(
      `共 ${total} 条`,
    )
  }
  await expect(page.locator('.request-error:visible')).toHaveCount(0)
  if (title === '系统配置') {
    const registration = page.locator('.el-table__row:visible').filter({
      hasText: 'member_register_per_minute',
    })
    await expect(registration).toContainText('会员注册限额')
    await expect(registration).not.toContainText('内置')
    await button(registration, '编辑').click()
    const edit = role(page, 'dialog', '编辑配置')
    await expect(edit.getByLabel('配置名称')).toBeEnabled()
    await expect(edit.getByLabel('说明')).toBeEnabled()
    await expect(edit.getByRole('switch')).toBeEnabled()
    await button(edit, '取消').click()
    await expect(edit).toBeHidden()
  }
  if (title === '管理员管理') {
    await expect(page.getByText('当前账户', { exact: true })).toBeVisible()
    await button(page, '表格设置').click()
    await expect(role(page, 'radiogroup', '行密度')).toBeVisible()
    await role(page, 'heading', title).click()
  }
}

let stage = '匿名访问'
try {
  await checkSignedOut()
  stage = '登录'
  // A different process answering the port must never receive credentials.
  await expect(page.locator('.login-brand strong')).toHaveText(project)
  await page.getByLabel('账号', { exact: true }).fill('admin')
  await page.getByLabel('密码', { exact: true }).fill(password)
  const login = await success(
    await request('POST', 'auth/login', () => button(page, '登录').click()),
  )
  assert.equal(login.admin.username, 'admin')
  stage = '菜单管理'
  await expect(role(page, 'heading', stage)).toBeVisible()
  const directory = page.locator('.menu-table tr').filter({
    has: page.getByText('概览', { exact: true }),
  })
  await button(directory, '编辑').click()
  const dialog = role(page, 'dialog', '编辑目录')
  await expect(role(dialog, 'spinbutton', '排序')).toHaveValue('10')
  await button(dialog, '取消').click()
  await expect(dialog).toBeHidden()
  stage = '刷新恢复会话'
  const restored = await success(
    await request('POST', 'auth/refresh', () => page.reload()),
  )
  assert.equal(restored.admin.id, login.admin.id)
  await expect(button(directory, '编辑')).toBeVisible()
  for (const [title, endpoint, field] of pages) {
    stage = title
    await checkPage(title, endpoint, field)
  }
  stage = '退出登录'
  await button(page, '账户菜单').click()
  const logout = await success(
    await request('POST', 'auth/logout', () =>
      role(page, 'menuitem', '退出登录').click(),
    ),
  )
  assert.equal(logout.success, true)
  await expect(button(page, '登录')).toBeVisible()
  stage = '退出后重新访问'
  await checkSignedOut()
  assert.equal(failures.size, 0)
} catch {
  // Playwright diagnostics can contain request and field values.
  console.error('Browser check failed at ' + stage)
  process.exitCode = 1
} finally {
  await browser.close()
}
