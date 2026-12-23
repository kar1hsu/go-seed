import type { components } from '../../../api/generated/schema'

type Schemas = components['schemas']
export type MenuTree = Schemas['MenuTree']
export type MenuKind = 'directory' | 'menu' | 'button'
export type MenuForm = Required<Schemas['CreateMenuRequest']> & {
  kind: MenuKind
}
export type MenuRow = Omit<MenuForm, 'revision'> & {
  id: string
  builtIn: boolean
  assigned: boolean
  active: boolean
  requires: string[]
  children: MenuRow[]
}
export const kindLabel = { directory: '目录', menu: '菜单', button: '按钮' }

export function rowsOf(tree: MenuTree): MenuRow[] {
  return tree.groups.map(({ pages, ...g }) => ({
    ...g,
    kind: 'directory',
    parentId: '0',
    permission: '',
    component: '',
    path: '',
    active: g.enabled,
    assigned: false,
    requires: [],
    children: pages.map(({ buttons, ...p }) => ({
      ...p,
      kind: 'menu',
      parentId: g.id,
      children: buttons.map((b) => ({
        ...b,
        kind: 'button',
        parentId: p.id,
        hidden: false,
        path: '',
        component: '',
        icon: '',
        children: [],
      })),
    })),
  }))
}

export function filterRows(rows: MenuRow[], query: string): MenuRow[] {
  const term = query.trim().toLowerCase()
  if (!term) return rows
  return rows.flatMap((row) => {
    if (
      [row.title, row.permission, row.path, row.component].some((v) =>
        v.toLowerCase().includes(term),
      )
    )
      return [row]
    const children = filterRows(row.children, term)
    return children.length ? [{ ...row, children }] : []
  })
}

export function flatten(rows: MenuRow[]): MenuRow[] {
  return rows.flatMap((row) => [row, ...flatten(row.children)])
}

export function editValues(row: MenuRow, revision: string): MenuForm {
  const {
    kind,
    parentId,
    title,
    icon,
    sort,
    path,
    component,
    permission,
    enabled,
    hidden,
  } = row
  return {
    kind,
    parentId,
    title,
    icon,
    sort,
    path,
    component,
    permission,
    enabled,
    hidden,
    revision,
  }
}

// The server orders by (sort, id). Submit one revision-checked write even
// for a long move. Several successive writes could leave a half-sorted tree.
export function movedSort(rows: MenuRow[], source: MenuRow, target: MenuRow) {
  if (source.parentId !== target.parentId || source.id === target.id) return
  const siblings = rows.filter((r) => r.parentId === source.parentId)
  const from = siblings.findIndex((r) => r.id === source.id)
  const to = siblings.findIndex((r) => r.id === target.id)
  if (from < 0 || to < 0) return
  siblings.splice(from, 1)
  const left = siblings[to - 1],
    right = siblings[to]
  const low = left ? left.sort + Number(BigInt(source.id) < BigInt(left.id)) : 0
  const high = right
    ? right.sort - Number(BigInt(source.id) > BigInt(right.id))
    : 999999
  if (low > high) return
  const preferred = !left
    ? Math.floor(right!.sort / 2)
    : !right
      ? left.sort + 10
      : Math.floor((left.sort + right.sort) / 2)
  return Math.max(low, Math.min(high, preferred))
}

export function toggleGrant(
  nodes: MenuRow[],
  checked: string[],
  code: string,
  add: boolean,
) {
  const next = new Set(checked)
  const byCode = new Map(nodes.map((n) => [n.permission, n]))
  function include(key: string) {
    if (next.has(key)) return
    next.add(key)
    byCode.get(key)?.requires.forEach(include)
  }
  if (add) include(code)
  else {
    next.delete(code)
    // A cross-page dependency may itself be an action with dependents.
    let changed = true
    while (changed) {
      changed = false
      for (const node of nodes) {
        if (
          next.has(node.permission) &&
          node.requires.some((key) => !next.has(key))
        ) {
          next.delete(node.permission)
          changed = true
        }
      }
    }
  }
  return [...next]
}

export function validateNode(
  form: MenuForm,
  rows: MenuRow[],
  current?: MenuRow,
) {
  const { kind, title, sort, path, permission, component, parentId } = form
  if (!title.trim() || [...title].length > 64) return '请输入 1–64 个字符的名称'
  if (!Number.isInteger(sort) || sort < 0 || sort > 999999)
    return '排序应为 0 到 999999 的整数'
  if (kind === 'directory') return ''
  const parent = rows.find((r) => r.id === parentId)
  if (!parent || parent.kind !== (kind === 'menu' ? 'directory' : 'menu'))
    return kind === 'menu' ? '请选择上级目录' : '请选择所属菜单'
  if (kind === 'menu') {
    if (
      !(current?.path === '/' && path === '/') &&
      (!/^\/[A-Za-z0-9_-]+(\/[A-Za-z0-9_-]+)*$/.test(path) ||
        path.length > 192 ||
        /^\/(login|forbidden|admin-api|api|assets|readyz|healthz)(\/|$)/i.test(
          path,
        ))
    )
      return '请输入有效的站内路径，如 /reports/daily'
    if (
      rows.some(
        (r) =>
          r.id !== current?.id && r.path.toLowerCase() === path.toLowerCase(),
      )
    )
      return '页面路径已被使用'
    if (!component) return '请选择页面组件'
  }
  if (current?.builtIn && !current.permission && !permission) return ''
  if (
    !/^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$/.test(permission) ||
    permission.length > 96
  )
    return '权限标识采用 领域.资源.操作 格式，如 reports.daily.read'
  if (rows.some((r) => r.id !== current?.id && r.permission === permission))
    return '权限标识已被使用'
  return ''
}
