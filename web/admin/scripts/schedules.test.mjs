import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  configFile: false,
  optimizeDeps: { noDiscovery: true, include: [] },
  server: { middlewareMode: true, hmr: false },
  appType: 'custom',
})
try {
  const { createRunRequests, scheduleTime, taskPagePath } =
    await server.ssrLoadModule('/src/features/system/schedules/plan.ts')
  await test('manual retries keep one key per plan until acknowledged', async () => {
    const calls = []
    const submit = createRunRequests(async (id, body) => {
      calls.push({ id, ...body })
      if (calls.length === 1) throw new Error('response lost')
      return { record: { id: '1001' } }
    })
    await assert.rejects(submit('1', '3'))
    await submit('2', '2')
    await submit('1', '3')
    await submit('1', '4')
    assert.deepEqual(calls[0], calls[2])
    assert.notEqual(calls[1].requestKey, calls[0].requestKey)
    assert.notEqual(calls[3].requestKey, calls[0].requestKey)
    assert.equal(calls[3].revision, '4')
  })
  await test('next execution uses the scheduler calendar, including date rollover', () => {
    const time = '2026-01-31T19:00:00Z'
    assert.match(scheduleTime(time, 'Asia/Shanghai'), /2026.2.1 .*3:00:00/)
    assert.match(scheduleTime(time, 'UTC'), /2026.1.31 19:00:00/)
    assert.equal(scheduleTime('', 'UTC'), '—')
  })
  await test('task history and schedule management use independent page grants', async () => {
    const { presentationGroups } = await server.ssrLoadModule(
      '/src/router/menu-layout.ts',
    )
    const tree = {
      groups: [
        {
          id: '1',
          title: '系统管理',
          enabled: true,
          pages: [
            {
              path: '/system/schedules',
              enabled: true,
              active: true,
              component: 'system/schedules/SchedulesPage',
              permission: 'system.schedule.read',
            },
            {
              path: '/system/tasks',
              enabled: true,
              active: true,
              component: 'system/files/TasksPage',
              permission: 'system.task.read',
            },
          ],
        },
      ],
    }
    const pages = (permission) =>
      presentationGroups(tree, (code) => code === permission).flatMap((group) =>
        group.items.map((item) => item.path),
      )
    assert.deepEqual(pages('system.schedule.read'), ['/system/schedules'])
    assert.deepEqual(pages('system.task.read'), ['/system/tasks'])
    const task = tree.groups[0].pages[1]
    task.path = '/jobs/records'
    const link = (allowed) =>
      taskPagePath(presentationGroups(tree, (code) => code === allowed))
    assert.equal(link('system.task.read'), '/jobs/records')
    assert.equal(link('system.schedule.read'), undefined)
    task.enabled = false
    assert.equal(link('system.task.read'), undefined)
  })
} finally {
  await server.close()
}
