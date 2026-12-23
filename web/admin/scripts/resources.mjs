import * as icons from '@element-plus/icons-vue'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../../../', import.meta.url))
const permissionKey = /^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$/

// Use the same goctl parser as the router and Swagger generator. The plugin
// passes the parsed spec on stdin, so no extra endpoint registry is needed.
export function endpointsFor(app, swagger) {
  const spec = JSON.parse(
    execFileSync(
      'goctl',
      [
        'api',
        'plugin',
        '--api',
        'apps/' + app + '/api/desc/' + app + '.api',
        '--plugin',
        'cat',
        '--style',
        'go_zero',
      ],
      {
        cwd: root,
        env: {
          ...process.env,
          PATH:
            path.join(root, '.tools/bin') + path.delimiter + process.env.PATH,
        },
        encoding: 'utf8',
        maxBuffer: 16 * 1024 * 1024,
      },
    ),
  )
  return checkEndpoints(app, spec.Api.Service.Groups, swagger.paths)
}

export function checkEndpoints(app, groups, paths) {
  const endpoints = new Map()
  for (const group of groups) {
    const { prefix = '', middleware = '' } = group.Annotation.Properties
    const chain = middleware.split(',').map((name) => name.trim())
    const signedIn = chain.includes(
      app === 'admin' ? 'AdminAccess' : 'MemberAccess',
    )
    for (const route of group.Routes) {
      const method = route.Method.toLowerCase()
      const url = path.posix.join(prefix, route.Path).replace(/:(\w+)/g, '{$1}')
      const key = method + ' ' + url
      const entry = route.AtDoc.Properties || {}
      const {
        permission,
        access,
        requestBody,
        responseBody,
        respCode = '200',
      } = entry
      const validAccess = permission
        ? !access &&
          permissionKey.test(permission) &&
          app === 'admin' &&
          signedIn
        : signedIn
          ? access === 'session'
          : ['public', 'cookie'].includes(access)
      if (
        !validAccess ||
        (method !== 'get' && !chain.includes('BrowserOrigin'))
      )
        throw Error('Invalid @doc access or middleware: ' + key)
      if (
        (requestBody &&
          (requestBody !== 'binary' ||
            !['put', 'post'].includes(method) ||
            route.RequestType?.Members?.some((m) =>
              m.Tag?.includes('json:'),
            ))) ||
        (responseBody &&
          (responseBody !== 'binary' ||
            method !== 'get' ||
            route.ResponseType)) ||
        (!responseBody && !route.ResponseType)
      )
        throw Error('Invalid @doc body format: ' + key)
      if (
        endpoints.has(key) ||
        !/^2\d\d$/.test(respCode) ||
        !paths[url]?.[method]?.responses?.[respCode]
      )
        throw Error('Duplicate route or unknown success response: ' + key)
      endpoints.set(key, entry)
    }
  }
  for (const [route, item] of Object.entries(paths))
    for (const method of ['get', 'post', 'put', 'patch', 'delete'])
      if (item[method] && !endpoints.has(method + ' ' + route))
        throw Error('Undeclared endpoint: ' + method + ' ' + route)
  return endpoints
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const features = path.join(root, 'web/admin/src/features')
  const pages = (
    await fs.readdir(features, { recursive: true, withFileTypes: true })
  )
    .filter((entry) => entry.isFile() && entry.name.endsWith('Page.vue'))
    .map((entry) =>
      path
        .relative(features, path.join(entry.parentPath, entry.name))
        .split(path.sep)
        .join('/'),
    )
    .filter(
      (file) =>
        !['auth/pages/LoginPage.vue', 'auth/pages/ForbiddenPage.vue'].includes(
          file,
        ),
    )
    .map((file) => file.slice(0, -4))
    .sort()
  const names = Object.keys(icons).sort()
  if (
    !names.length ||
    names.some((name) => !/^[A-Z][a-zA-Z0-9]{0,47}$/.test(name))
  )
    throw Error('Icon names must fit menus.icon')
  for (const [key, values] of Object.entries({
    components: pages,
    icons: names,
  })) {
    const target = path.join(
      root,
      'services/system/resources',
      key + '.generated.json',
    )
    const source = JSON.stringify(values, null, 2) + '\n'
    if (process.argv.includes('--write')) await fs.writeFile(target, source)
    else if ((await fs.readFile(target, 'utf8')) !== source)
      throw Error(key + ' manifest is stale; run make gen-web')
  }
  if (!process.argv.includes('--write')) {
    for (const app of ['admin', 'app'])
      endpointsFor(
        app,
        JSON.parse(
          await fs.readFile(
            path.join(root, 'docs/openapi/' + app + '.json'),
            'utf8',
          ),
        ),
      )
  }
  console.log('Component and icon manifests verified.')
}
