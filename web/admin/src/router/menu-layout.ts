import { defineAsyncComponent, type Component } from 'vue'
import type { components } from '../api/generated/schema'
import { menuIcon } from './navigation'
import { pageLoadError } from './page-error'

type MenuTree = components['schemas']['MenuTree']

// Database values select a bundled component. Never import a URL provided by the server.
const modules = import.meta.glob<{ default: Component }>([
  '../features/**/*Page.vue',
  '!../features/auth/pages/LoginPage.vue',
  '!../features/auth/pages/ForbiddenPage.vue',
])
const views = new Map(
  Object.entries(modules).map(([file, load]) => [
    file.slice('../features/'.length, -4),
    defineAsyncComponent({
      loader: load,
      onError(error, _retry, fail) {
        pageLoadError(error)
        fail()
      },
    }),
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
        const view = views.get(page.component)
        if (
          !view ||
          !page.path ||
          !page.active ||
          !page.enabled ||
          !has(page.permission)
        )
          return []
        return [
          { ...page, group: group.title, icon: menuIcon(page.icon), view },
        ]
      }),
    }))
    .filter((group) => group.items.length > 0)
}

export type PresentationGroup = ReturnType<typeof presentationGroups>[number]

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
