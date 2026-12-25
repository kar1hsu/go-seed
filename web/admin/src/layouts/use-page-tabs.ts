import {
  computed,
  defineComponent,
  h,
  provide,
  shallowRef,
  watch,
  type ComputedRef,
} from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../features/auth/store'
import type { MenuPage } from '../router/menu-layout'
import { closeTabs, tabEditors, type CloseAction } from './tabs'
import { readTabs, saveTabs } from './tab-session'
import WorkspacePage from './WorkspacePage.vue'

export function usePageTabs(pages: ComputedRef<MenuPage[]>) {
  const auth = useAuthStore()
  const route = useRoute()
  const router = useRouter()
  let serial = 0
  let lastPath = ''
  let refreshOnEntry: { path: string } | undefined
  let closeQueue = Promise.resolve()

  // KeepAlive filters by component name. Two menu paths may use the same view.
  // Key the inner page separately so a reload never consumes another LRU slot.
  function open(page: MenuPage) {
    const name = 'WorkspaceTab' + ++serial
    const load = page.load
    const editors = new Set<symbol>()
    const wrapper = defineComponent({
      name,
      props: { version: Number },
      setup(props) {
        provide(tabEditors, editors)
        return () => h(WorkspacePage, { key: props.version, load })
      },
    })
    return {
      page,
      name,
      wrapper,
      editors,
      grants: access.value,
      to: page.path,
      version: 0,
    }
  }

  const opened = shallowRef<ReturnType<typeof open>[]>([])
  const active = computed(() =>
    opened.value.find((tab) => tab.page.path === route.path),
  )
  const cached = computed(() =>
    opened.value
      .filter((tab) => tab.page.component !== 'auth/pages/SecurityPage')
      .map((tab) => tab.name),
  )
  const owner = computed(() => auth.admin?.id)
  const access = computed(() =>
    JSON.stringify([auth.permissions, auth.roles, auth.superAdmin]),
  )
  watch(
    owner,
    (_, old) => {
      if (old) saveTabs(old, [])
      opened.value = []
      refreshOnEntry = undefined
      closeQueue = Promise.resolve()
    },
    { flush: 'sync' },
  )

  watch(
    [owner, pages, () => route.fullPath, access, () => auth.policyVersion],
    (
      [id, available, , grants, policy],
      [previous, oldPages, , , oldPolicy],
    ) => {
      if (!id || !auth.navigation) return
      const menu = new Map(available.map((page) => [page.path, page]))
      const prior = new Map(opened.value.map((tab) => [tab.page.path, tab]))
      const paths = [
        ...new Set(['/', ...(id === previous ? prior.keys() : readTabs(id))]),
      ].filter((path) => menu.has(path))
      if (menu.has(route.path) && !paths.includes(route.path)) {
        const index = paths.indexOf(lastPath)
        paths.splice(index < 0 ? paths.length : index + 1, 0, route.path)
      }
      const invalidate = oldPages !== available || oldPolicy !== policy
      opened.value = paths.map((path) => {
        const page = menu.get(path)!
        const previousTab = prior.get(path)
        const same =
          previousTab?.page.id === page.id &&
          previousTab.page.component === page.component
        // Keep the active editor long enough for its page to recheck write
        // access. A tab from older grants must never go back into the cache.
        const current = path === lastPath && path === route.path
        const keep =
          previousTab?.grants === grants
            ? !invalidate || current
            : current && previousTab?.editors.size
        const tab = same && keep ? { ...previousTab, page } : open(page)
        if (path === route.path) {
          if (
            refreshOnEntry?.path === path ||
            tab.to.split('#')[0] !== route.fullPath.split('#')[0]
          )
            tab.version++
          tab.to = route.fullPath
        } else if (same) tab.to = previousTab.to
        return tab
      })
      lastPath = route.path
      saveTabs(id, paths)
    },
    { immediate: true },
  )

  function destination(path: string) {
    return opened.value.find((tab) => tab.page.path === path)?.to ?? path
  }

  async function action(path: string, command: string) {
    if (command === 'refresh') {
      if (route.path === path) {
        opened.value = opened.value.map((tab) =>
          tab.page.path === path ? { ...tab, version: tab.version + 1 } : tab,
        )
      } else {
        const request = { path }
        refreshOnEntry = request
        try {
          await router.push(destination(path))
        } finally {
          if (refreshOnEntry === request) refreshOnEntry = undefined
        }
      }
      return
    }
    if (!['close', 'others', 'right', 'all'].includes(command)) return
    // A second close can target the page the first close is navigating to.
    // Recompute its neighbor only after that navigation has settled.
    const valid = auth.captureSession()
    const operation = closeQueue.then(() => {
      if (valid()) return close(path, command as CloseAction)
    })
    closeQueue = operation.catch(() => {})
    return operation
  }

  async function close(path: string, command: CloseAction) {
    const result = closeTabs(
      opened.value.map(({ page }) => page.path),
      route.path,
      path,
      command,
    )
    if (route.path !== result.active) {
      // A rejected draft prompt or failed auth check must not discard tabs.
      if (await router.push(destination(result.active))) return
      if (route.path !== result.active) return
    }
    opened.value = opened.value.filter(({ page }) =>
      result.paths.includes(page.path),
    )
    if (owner.value)
      saveTabs(
        owner.value,
        opened.value.map(({ page }) => page.path),
      )
  }

  return { opened, active, cached, destination, action }
}
