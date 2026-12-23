import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFile } from 'node:fs/promises'
import { checkEndpoints } from './resources.mjs'

test('every operation documents its authentication and success response', () => {
  const check = (
    entry,
    middleware = 'BrowserOrigin,AdminAccess',
    paths = { '/admin/items/{id}': { put: { responses: { 201: {} } } } },
  ) =>
    checkEndpoints(
      'admin',
      [
        {
          Annotation: { Properties: { prefix: '/admin', middleware } },
          Routes: [
            {
              Method: 'put',
              Path: '/items/:id',
              AtDoc: { Properties: entry },
              ResponseType: {},
            },
          ],
        },
      ],
      paths,
    )
  const entry = { permission: 'system.menu.create', respCode: '201' }
  assert.equal(
    check(entry).get('put /admin/items/{id}').permission,
    entry.permission,
  )
  for (const invalid of [
    {},
    { permission: '*' },
    { ...entry, access: 'session' },
    { ...entry, respCode: '200' },
    { ...entry, responseBody: 'binary' },
  ])
    assert.throws(() => check(invalid))
  assert.throws(() => check(entry, 'BrowserOrigin'))
  assert.throws(() => check(entry, 'AdminAccess'))
  assert.throws(() => check(entry, undefined, {}))
})
test('generated schemas retain binary upload, download, status codes, cookie and bearer requirements', async () => {
  const spec = JSON.parse(
    await readFile(
      new URL('../../../docs/openapi/admin.openapi.json', import.meta.url),
      'utf8',
    ),
  )
  const menus = spec.paths['/admin-api/v1/system/menus']
  assert.deepEqual(menus.get.security, [{ AdminBearer: [] }])
  assert.equal(menus.post['x-permission'], 'system.menu.create')
  assert.ok(menus.post.responses[201])
  assert.ok(spec.paths['/admin-api/v1/system/files/{id}'].delete.responses[202])
  const files = spec.paths['/admin-api/v1/system/files/{id}/content']
  assert.equal(
    files.put.requestBody.content['application/octet-stream'].schema.format,
    'binary',
  )
  assert.equal(
    files.get.responses[200].content['application/octet-stream'].schema.format,
    'binary',
  )
  assert.deepEqual(spec.paths['/admin-api/v1/auth/refresh'].post.security, [
    { AdminRefresh: [] },
  ])
  const app = JSON.parse(
    await readFile(
      new URL('../../../docs/openapi/app.openapi.json', import.meta.url),
      'utf8',
    ),
  )
  assert.ok(app.paths['/api/v1/auth/register'].post.responses[201])
  assert.deepEqual(app.paths['/api/v1/me'].get.security, [{ MemberBearer: [] }])
})
