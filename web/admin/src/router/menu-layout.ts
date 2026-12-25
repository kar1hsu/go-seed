import type { Component } from 'vue'
import type { components } from '../api/generated/schema'
import { menuIcon } from './navigation'

type MenuTree = components['schemas']['MenuTree']

// Database values select a bundled component. Never import a URL provided by the server.
const modules = import.meta.glob<{ default: Component }>([
  '../features/**/*Page.vue',
  '!../features/auth/pages/LoginPage.vue',
  '!../features/auth/pages/ForbiddenPage.vue',
])
// Hover and rendering share one import. A failed preload must not prevent retry.
export function pageLoader(load: () => Promise<{ default: Component }>) {
  let pending: Promise<Component> | undefined
  return () =>
    (pending ??= load()
      .then((module) => module.default)
      .catch((error) => {
        pending = undefined
        throw error
      }))
}
const views = new Map(
  Object.entries(modules).map(([file, load]) => [
    file.slice('../features/'.length, -4),
    pageLoader(load),
  ]),
)
export const pageComponents = [...views.keys()].sort()

export function presentationGroups(
  tree: MenuTree | null,
  has: (code?: string) => boolean,
) {
  return (tree?.groups || [])
    .filter((group) => group.enabled)
    .map((group) => ({
      id: group.id,
      title: group.title,
      hidden: group.hidden,
      icon: menuIcon(group.icon),
      items: group.pages.flatMap((page) => {
        const load = views.get(page.component)
        if (
          !load ||
          !page.path ||
          !page.active ||
          !page.enabled ||
          !has(page.permission)
        )
          return []
        return [
          { ...page, group: group.title, icon: menuIcon(page.icon), load },
        ]
      }),
    }))
    .filter((group) => group.items.length > 0)
}

export type PresentationGroup = ReturnType<typeof presentationGroups>[number]
export type MenuPage = PresentationGroup['items'][number]

export function shortcut(tree: MenuTree | null, component: string) {
  for (const group of tree?.groups || []) {
    if (!group.enabled || group.hidden) continue
    const page = group.pages.find(
      (page) =>
        page.builtIn &&
        page.active &&
        !page.hidden &&
        page.component === component,
    )
    if (page) return page
  }
}
