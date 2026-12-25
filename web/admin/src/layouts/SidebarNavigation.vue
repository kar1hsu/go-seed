<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  ElMenu,
  ElSubMenu,
  ElMenuItem,
  ElIcon,
  ElScrollbar,
  type MenuInstance,
  type ScrollbarInstance,
} from 'element-plus'
import type { MenuPage, PresentationGroup } from '../router/menu-layout'
import { revealMenuItem } from './sidebar-scroll'

const props = defineProps<{
  collapsed: boolean
  groups: PresentationGroup[]
  destination: (path: string) => string
}>()
const emit = defineEmits<{ navigate: [] }>()
const route = useRoute()
function activate(event: KeyboardEvent) {
  const item = event.currentTarget
  if (event.repeat || !(item instanceof HTMLElement)) return
  // Element Plus binds the expand/collapse click to the group title.
  const title = item.querySelector<HTMLElement>(':scope > .el-sub-menu__title')
  if (title) title.click()
  else item.click()
}
let preload: ReturnType<typeof setTimeout> | undefined
function cancelPreload() {
  clearTimeout(preload)
}
function warm(item: MenuPage) {
  cancelPreload()
  if (item.path === route.path) return
  preload = setTimeout(() => {
    // Only fetch the bundled module. Report failures on an actual visit.
    void item.load().catch(() => {})
  }, 100)
}
onBeforeUnmount(cancelPreload)
const menu = ref<MenuInstance>()
const scrollbar = ref<ScrollbarInstance>()
function revealActive() {
  const wrap = scrollbar.value?.wrapRef
  if (!wrap) return
  const active = wrap.querySelector<HTMLElement>(
    props.collapsed
      ? '.el-sub-menu.is-active > .el-sub-menu__title'
      : '[aria-current="page"]',
  )
  if (active) revealMenuItem(wrap, active)
}
// Watch the viewport, not the menu content. Opening an unrelated group or
// browsing the list manually should never pull the user back to the active item.
let observer: ResizeObserver
onMounted(() => {
  observer = new ResizeObserver(revealActive)
  if (scrollbar.value?.wrapRef) observer.observe(scrollbar.value.wrapRef)
})
onBeforeUnmount(() => observer?.disconnect())
const groups = computed(() =>
  props.groups
    .filter((g) => !g.hidden)
    .map((g) => ({ ...g, items: g.items.filter((p) => !p.hidden) }))
    .filter((g) => g.items.length),
)
function savedGroups(): string[] {
  try {
    const value: unknown = JSON.parse(
      localStorage.getItem('admin:menu:open-ids') || 'null',
    )
    if (Array.isArray(value) && value.every((item) => typeof item === 'string'))
      return value.filter((id) => groups.value.some((group) => group.id === id))
  } catch {
    /* Storage can be unavailable in private browsing. */
  }
  return groups.value.map((group) => group.id)
}
const opened = ref(savedGroups())
function change(group: string, open: boolean) {
  if (props.collapsed) return
  opened.value = open
    ? [...new Set([...opened.value, group])]
    : opened.value.filter((item) => item !== group)
  try {
    localStorage.setItem('admin:menu:open-ids', JSON.stringify(opened.value))
  } catch {
    /* Optional preference. */
  }
}
watch(
  [() => route.path, () => props.collapsed, groups],
  async (_, __, onCleanup) => {
    let frame = 0
    let stale = false
    onCleanup(() => {
      stale = true
      cancelAnimationFrame(frame)
    })
    const group = groups.value.find((group) =>
      group.items.some((item) => item.path === route.path),
    )
    if (group) change(group.id, true)
    await nextTick()
    if (stale) return
    if (props.collapsed) return revealActive()
    // Preferences may contain groups hidden by this account's current permissions.
    for (const visible of groups.value) {
      if (opened.value.includes(visible.id)) menu.value?.open(visible.id)
    }
    await nextTick()
    if (stale) return
    revealActive()
    // Element Plus starts its height transition in the next animation frame.
    frame = requestAnimationFrame(async () => {
      const transitions = scrollbar.value?.wrapRef
        ?.getAnimations({ subtree: true })
        .filter(
          (a) =>
            'transitionProperty' in a && a.transitionProperty === 'max-height',
        )
      if (!transitions?.length) return
      await Promise.allSettled(transitions.map((a) => a.finished))
      if (!stale) revealActive()
    })
  },
  { immediate: true },
)
</script>

<template>
  <nav class="side-menu" aria-label="主导航">
    <ElScrollbar
      ref="scrollbar"
      wrap-class="side-menu-scroll"
      view-class="side-menu-content"
    >
      <ElMenu
        ref="menu"
        router
        :default-active="route.path"
        :default-openeds="opened"
        :collapse="collapsed"
        :collapse-transition="false"
        @open="(group) => change(group, true)"
        @close="(group) => change(group, false)"
        @select="emit('navigate')"
      >
        <ElSubMenu
          v-for="group in groups"
          :key="group.id"
          :index="group.id"
          :title="collapsed ? group.title : undefined"
          :tabindex="collapsed ? undefined : 0"
          popper-class="sidebar-submenu"
          @keydown.enter.space.self.prevent="activate"
        >
          <template #title
            ><ElIcon><component :is="group.icon" /></ElIcon
            ><span>{{ group.title }}</span></template
          >
          <ElMenuItem
            v-for="item in group.items"
            :key="item.path"
            :index="item.path"
            :route="destination(item.path)"
            :aria-current="route.path === item.path ? 'page' : undefined"
            tabindex="0"
            @keydown.enter.space.prevent="activate"
            @mouseenter="warm(item)"
            @mouseleave="cancelPreload"
            @focusin="warm(item)"
            @focusout="cancelPreload"
          >
            <ElIcon><component :is="item.icon" /></ElIcon
            ><span>{{ item.title }}</span>
          </ElMenuItem>
        </ElSubMenu>
      </ElMenu>
    </ElScrollbar>
  </nav>
</template>
