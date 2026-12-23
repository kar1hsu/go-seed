<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Fold,
  Expand,
  ArrowLeft,
  ArrowRight,
  MoreFilled,
  Link,
  Document,
  RefreshRight,
} from '@element-plus/icons-vue'
import {
  ElDialog,
  ElDropdown,
  ElDropdownMenu,
  ElDropdownItem,
  ElMessage,
  ElScrollbar,
  type ScrollbarInstance,
} from 'element-plus'
import { useAuthStore, authMessage } from '../features/auth/store'
import ForbiddenPage from '../features/auth/pages/ForbiddenPage.vue'
import { presentationGroups, shortcut } from '../router/menu-layout'
import SidebarNavigation from './SidebarNavigation.vue'
import PageTab from './PageTab.vue'
import TabActions from './TabActions.vue'
import { closeTabs, type CloseAction } from './tabs'
import { useTabScroll } from './use-tab-scroll'
import { project } from '../app/project'
import { useDashboardStore } from '../features/dashboard/store'

const auth = useAuthStore()
const signingOut = ref(false)
const route = useRoute()
const router = useRouter()
const status = useDashboardStore()
const collapsed = ref(false)
const mobileOpen = ref(false)
const mobile = ref(false)
const visited = ref<string[]>(['/'])
const pageVersion = ref(0)
const workspace = ref<ScrollbarInstance>()
watch(
  [() => route.fullPath, pageVersion],
  () => workspace.value?.setScrollTop(0),
  { flush: 'post' },
)
const {
  tabsElement,
  trackElement,
  overflow,
  canLeft,
  canRight,
  scrollTabs,
  wheelTabs,
  updateScroll,
  revealActive,
} = useTabScroll()
try {
  collapsed.value = localStorage.getItem('admin:menu:collapsed') === 'true'
} catch {
  /* Optional preference. */
}
watch(collapsed, (value) => {
  try {
    localStorage.setItem('admin:menu:collapsed', String(value))
  } catch {
    /* Optional preference. */
  }
})
async function userAction(command: string) {
  if (command === 'security') {
    await router.push('/account/security')
    return
  }
  if (signingOut.value) return
  signingOut.value = true
  try {
    await auth.logout()
    status.clearRecords()
    await router.replace('/login')
  } catch (error) {
    ElMessage.error(authMessage(error))
  } finally {
    signingOut.value = false
  }
}
const groups = computed(() => presentationGroups(auth.navigation, auth.has))
const pages = computed(() => groups.value.flatMap((group) => group.items))
const docs = computed(() =>
  shortcut(auth.navigation, 'api-docs/pages/ApiDocsPage'),
)
const current = computed(
  () =>
    pages.value.find((item) => item.path === route.path) ?? {
      title: '暂无访问权限',
      group: '账户',
      view: ForbiddenPage,
      id: 'forbidden',
    },
)
const tabs = computed(() =>
  visited.value
    .map((path) => pages.value.find((item) => item.path === path)!)
    .filter((item) => item && auth.has(item.permission)),
)
const media = window.matchMedia('(max-width: 760px)')
function updateMedia() {
  mobile.value = media.matches
  mobileOpen.value = false
}
function toggleSidebar() {
  if (mobile.value) mobileOpen.value = !mobileOpen.value
  else collapsed.value = !collapsed.value
}
function tabOptions(path: string) {
  const paths: string[] = tabs.value.map((item) => item.path)
  return {
    pinned: path === '/',
    hasOthers: paths.some((item) => item !== '/' && item !== path),
    hasRight: paths.slice(paths.indexOf(path) + 1).some((item) => item !== '/'),
    hasClosable: paths.some((item) => item !== '/'),
  }
}
async function tabAction(path: string, command: string) {
  if (command === 'refresh') {
    if (route.path === path) pageVersion.value++
    else await router.push(path)
    return
  }
  if (!['close', 'others', 'right', 'all'].includes(command)) return
  const result = closeTabs(
    tabs.value.map((item) => item.path),
    route.path,
    path,
    command as CloseAction,
  )
  visited.value = result.paths
  if (result.active !== route.path) await router.push(result.active)
}
watch([() => route.path, tabs], async () => {
  await nextTick()
  revealActive()
})
watch(
  () => route.path,
  (path) => {
    if (
      pages.value.some((item) => item.path === path) &&
      !visited.value.includes(path)
    )
      visited.value.push(path)
    mobileOpen.value = false
  },
  { immediate: true },
)
watch(pages, (available) => {
  if (!auth.admin) return
  const allowed = new Set(available.map((item) => item.path))
  visited.value = visited.value.filter((path) => allowed.has(path))
  if (route.name === 'workspace' && !allowed.has(route.path))
    void router.replace('/forbidden')
})
watch(
  () => current.value.title,
  (title) => {
    document.title = `${title} - ${project.name}`
  },
  { immediate: true },
)
onMounted(() => {
  updateMedia()
  media.addEventListener('change', updateMedia)
})
onBeforeUnmount(() => media.removeEventListener('change', updateMedia))
</script>

<template>
  <div class="admin-shell" :class="{ 'is-collapsed': collapsed && !mobile }">
    <a class="skip-link" href="#main-content">跳到内容</a>
    <ElDialog
      v-if="mobile"
      v-model="mobileOpen"
      title="导航菜单"
      class="admin-dialog navigation-dialog"
      width="420px"
      align-center
      append-to-body
      destroy-on-close
    >
      <SidebarNavigation
        :groups="groups"
        :collapsed="false"
        @navigate="mobileOpen = false"
      />
    </ElDialog>
    <aside v-else class="app-sidebar" aria-label="侧边导航">
      <RouterLink
        class="app-brand"
        to="/"
        :aria-label="`${project.name} 工作台`"
        ><img :src="project.logo" alt="" /><strong>{{ project.name }}</strong
        ><span>Admin</span></RouterLink
      >
      <SidebarNavigation :groups="groups" :collapsed="collapsed" />
      <div class="sidebar-bottom">
        <span>v{{ project.version }}</span
        ><button
          class="icon-button"
          :aria-label="collapsed ? '展开导航' : '收起导航'"
          @click="toggleSidebar"
        >
          <component :is="collapsed ? Expand : Fold" class="icon" />
        </button>
      </div>
    </aside>
    <div class="app-main">
      <div class="app-chrome">
        <header class="app-header">
          <div class="header-left">
            <button
              class="icon-button"
              :aria-label="mobile ? '打开导航菜单' : '切换侧边栏'"
              :aria-expanded="mobile ? mobileOpen : !collapsed"
              @click="toggleSidebar"
            >
              <component :is="collapsed ? Expand : Fold" class="icon" />
            </button>
            <nav class="breadcrumb" aria-label="面包屑">
              <span>{{ current.group }}</span
              ><ArrowRight class="tiny-icon" /><span>{{ current.title }}</span>
            </nav>
          </div>
          <div class="header-tools">
            <a
              :href="project.repository"
              target="_blank"
              rel="noopener noreferrer"
              class="icon-button"
              aria-label="打开项目仓库"
              title="项目仓库"
              ><Link class="icon" /></a
            ><RouterLink
              v-if="docs"
              :to="docs.path"
              class="icon-button"
              :title="docs.title"
              :aria-label="'打开' + docs.title"
              ><Document class="icon" /></RouterLink
            ><span class="header-divider"></span>
            <ElDropdown trigger="click" @command="userAction">
              <button
                class="account-trigger"
                aria-label="账户菜单"
                :disabled="signingOut"
              >
                <span class="dev-avatar">{{
                  auth.admin?.displayName.slice(0, 1) || 'G'
                }}</span
                ><span class="workspace-name">{{
                  auth.admin?.displayName
                }}</span>
              </button>
              <template #dropdown
                ><ElDropdownMenu
                  ><ElDropdownItem command="security">账户安全</ElDropdownItem
                  ><ElDropdownItem command="logout" divided
                    >退出登录</ElDropdownItem
                  ></ElDropdownMenu
                ></template
              >
            </ElDropdown>
          </div>
        </header>
        <div class="tabs-bar">
          <button
            v-if="overflow"
            class="icon-button tab-arrow"
            aria-label="向左滚动页签"
            title="向左滚动页签"
            :disabled="!canLeft"
            @click="scrollTabs(-1)"
          >
            <ArrowLeft class="small-icon" />
          </button>
          <nav
            ref="tabsElement"
            class="page-tabs"
            aria-label="已打开页面"
            @scroll.passive="updateScroll"
            @wheel="wheelTabs"
          >
            <div ref="trackElement" class="tab-track">
              <PageTab
                v-for="item in tabs"
                :key="item.path"
                :path="item.path"
                :title="item.title"
                :icon="item.icon"
                :active="route.path === item.path"
                v-bind="tabOptions(item.path)"
                @action="(command) => tabAction(item.path, command)"
              />
            </div>
          </nav>
          <button
            v-if="overflow"
            class="icon-button tab-arrow"
            aria-label="向右滚动页签"
            title="向右滚动页签"
            :disabled="!canRight"
            @click="scrollTabs(1)"
          >
            <ArrowRight class="small-icon" />
          </button>
          <div class="tab-tools">
            <button
              class="icon-button tab-refresh"
              aria-label="刷新当前页面"
              title="刷新当前页面"
              @click="pageVersion++"
            >
              <RefreshRight class="icon" />
            </button>
            <ElDropdown
              trigger="click"
              :disabled="!tabs.some((item) => item.path === route.path)"
              @command="(command) => tabAction(route.path, command)"
            >
              <button
                class="icon-button"
                aria-label="页面标签操作"
                title="页面标签操作"
              >
                <MoreFilled class="icon" />
              </button>
              <template #dropdown
                ><TabActions v-bind="tabOptions(route.path)"
              /></template>
            </ElDropdown>
          </div>
        </div>
      </div>
      <ElScrollbar
        ref="workspace"
        class="workspace-scroll"
        wrap-class="workspace-scroll-wrap"
        view-class="workspace-content"
        :tabindex="0"
        aria-label="页面内容"
      >
        <main id="main-content" tabindex="-1" class="page-content">
          <component
            :is="current.view"
            :key="`${current.id}:${route.path}:${JSON.stringify(route.query)}:${pageVersion}`"
          />
        </main>
        <footer class="app-footer">{{ project.name }} Admin</footer>
      </ElScrollbar>
    </div>
  </div>
</template>
