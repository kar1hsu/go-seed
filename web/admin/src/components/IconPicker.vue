<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { ArrowDown, Search } from '@element-plus/icons-vue'
import { ElButton, ElInput } from 'element-plus'
import AdminDialog from './AdminDialog.vue'
import {
  commonIcons,
  filterIcons,
  iconKeywords,
  searchSelection,
} from './icon-search'
import { loadIcons, menuIcon, type IconCatalog } from '../router/navigation'

const props = defineProps<{ disabled?: boolean }>()
const value = defineModel<string>({ required: true })
const visible = ref(false)
const icons = shallowRef<IconCatalog>()
const failed = ref(false)
const search = ref('')
const input = ref<InstanceType<typeof ElInput>>()
const grid = ref<HTMLElement>()
const preview = ref('')
const filters = ['全部', '常用', '最近使用'] as const
const category = ref<(typeof filters)[number]>('全部')
const recent = ref<string[]>([])
const recentKey = 'admin:recent-menu-icons'
const names = computed(() => Object.keys(icons.value ?? {}).sort())
const results = computed(() => {
  if (category.value === '全部') return filterIcons(names.value, search.value)
  const group = category.value === '常用' ? commonIcons : recent.value
  return group.filter((name) => names.value.includes(name))
})
const selection = computed(() =>
  searchSelection(results.value, search.value, value.value),
)
const active = computed(
  () => preview.value || selection.value || results.value[0] || '',
)

function changeGroup(group: typeof category.value) {
  search.value = ''
  category.value = group
  preview.value = ''
  grid.value?.scrollTo(0, 0)
}

async function open() {
  if (props.disabled) return
  visible.value = true
  failed.value = false
  changeGroup('全部')
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(recentKey) || '[]')
    if (Array.isArray(stored))
      recent.value = [
        ...new Set(stored.filter((n): n is string => typeof n === 'string')),
      ].slice(0, 20)
  } catch {
    /* Storage may be disabled. */
  }
  preview.value = value.value
  try {
    icons.value ??= await loadIcons()
    await reveal()
  } catch {
    failed.value = true
  }
}

function onOpened() {
  input.value?.focus()
  void reveal()
}

async function reveal() {
  await nextTick()
  const selected = grid.value?.querySelector('[aria-pressed="true"]')
  selected?.scrollIntoView({ block: 'nearest' })
}

function choose(name: string) {
  if (props.disabled || !icons.value || !Object.hasOwn(icons.value, name))
    return
  value.value = name
  recent.value = [name, ...recent.value.filter((n) => n !== name)].slice(0, 20)
  try {
    localStorage.setItem(recentKey, JSON.stringify(recent.value))
  } catch {
    /* A storage error must not block selection. */
  }
  visible.value = false
}

function navigate(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return
  if (event.key === 'Enter' && event.target instanceof HTMLInputElement) {
    event.preventDefault()
    if (selection.value) choose(selection.value)
    return
  }
  if (!grid.value || !results.value.length) return
  const buttons = grid.value.querySelectorAll('button')
  const index = Array.from(buttons).findIndex(
    (button) => button === event.target,
  )
  if (index < 0 && !(event.target instanceof HTMLInputElement)) return
  if (index < 0 && !['ArrowDown', 'ArrowUp'].includes(event.key)) return
  const columns = getComputedStyle(grid.value).gridTemplateColumns.split(
    ' ',
  ).length
  const steps: Record<string, number> = {
    ArrowDown: columns,
    ArrowUp: -columns,
    ArrowLeft: -1,
    ArrowRight: 1,
  }
  if (Object.hasOwn(steps, event.key)) {
    event.preventDefault()
    const target =
      index < 0
        ? event.key === 'ArrowDown'
          ? 0
          : buttons.length - 1
        : index + steps[event.key]
    buttons[target]?.focus()
  }
}

watch(search, (query) => {
  if (query.trim()) category.value = '全部'
  preview.value = ''
  grid.value?.scrollTo(0, 0)
})
</script>

<template>
  <button
    type="button"
    class="icon-trigger"
    aria-haspopup="dialog"
    :aria-expanded="visible"
    :aria-label="'选择图标，' + value"
    :disabled="disabled"
    @click="open"
  >
    <component :is="menuIcon(value)" class="small-icon" />
    <span>{{ value || '选择图标' }}</span>
    <ArrowDown class="small-icon" />
  </button>
  <AdminDialog
    v-model="visible"
    title="选择图标"
    width="544px"
    @opened="onOpened"
  >
    <div class="icon-panel" @keydown="navigate">
      <ElInput
        ref="input"
        v-model="search"
        clearable
        :prefix-icon="Search"
        aria-label="搜索图标"
        placeholder="搜索图标名称或中文关键词，如 User、用户"
      />
      <div class="icon-categories" role="group" aria-label="图标分组">
        <button
          v-for="group in filters"
          :key="group"
          type="button"
          :aria-pressed="category === group"
          @click="changeGroup(group)"
        >
          {{ group }}
        </button>
      </div>
      <div v-if="failed" class="icon-message" role="alert">
        加载图标失败
        <ElButton link type="primary" @click="open">重试</ElButton>
      </div>
      <div v-else-if="!icons" class="icon-message" role="status">
        正在加载图标…
      </div>
      <div v-else-if="!results.length" class="icon-message" role="status">
        {{ category === '最近使用' ? '暂无最近使用的图标' : '未找到匹配图标' }}
        <ElButton link type="primary" @click="changeGroup('全部')">{{
          search ? '清空搜索' : '查看全部'
        }}</ElButton>
      </div>
      <div
        v-else
        ref="grid"
        class="icon-grid"
        role="group"
        aria-label="图标列表"
        @mouseleave="preview = results.includes(value) ? value : ''"
      >
        <button
          v-for="name in results"
          :key="name"
          type="button"
          :title="name + ' · ' + iconKeywords(name).split(' ')[0]"
          :aria-label="name"
          :aria-pressed="name === value"
          :tabindex="name === active ? 0 : -1"
          @mousemove="preview = name"
          @focus="preview = name"
          @click="choose(name)"
        >
          <component :is="icons[name]" aria-hidden="true" />
        </button>
      </div>
      <div class="icon-summary">
        <template v-if="icons && active && icons[active]">
          <component :is="icons[active]" class="small-icon" />
          <span>{{ active }}</span>
        </template>
        <small aria-live="polite">{{ results.length }} 个图标</small>
      </div>
    </div>
  </AdminDialog>
</template>

<style scoped>
.icon-trigger,
.icon-summary {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  color: var(--ui-text);
  font-size: var(--ui-control-size);
}
.icon-trigger {
  height: var(--ui-control-height);
  padding: 0 12px;
  background: var(--ui-surface);
  border: 1px solid var(--ui-input-edge);
  border-radius: var(--ui-control-radius);
  box-shadow: var(--ui-control-shadow);
}
.icon-trigger:hover {
  border-color: var(--ui-hover-edge);
}
.icon-trigger span,
.icon-summary span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.icon-trigger svg:last-child,
.icon-summary small {
  margin-left: auto;
  color: var(--ui-muted);
  flex-shrink: 0;
}
.icon-categories {
  display: flex;
  gap: 4px;
  margin-top: 12px;
}
.icon-categories button {
  padding: 6px 12px;
  border: 0;
  border-radius: var(--ui-small-radius);
  background: transparent;
  color: var(--ui-muted);
  font-size: var(--ui-control-size);
}
.icon-categories button:hover {
  background: var(--ui-hover);
  color: var(--ui-accent-hover);
}
.icon-categories button[aria-pressed='true'] {
  background: var(--ui-selected);
  color: var(--ui-accent);
  font-weight: 600;
}
.icon-grid,
.icon-message {
  height: clamp(144px, 43dvh, 300px);
  margin-block: 14px;
}
.icon-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(39px, 1fr));
  grid-auto-rows: 40px;
  align-content: start;
  gap: 4px;
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding-block: 4px;
  scrollbar-gutter: stable;
}
.icon-grid button {
  display: grid;
  place-items: center;
  padding: 0;
  color: var(--ui-text);
  background: transparent;
  border-radius: var(--ui-control-radius);
  border: 1px solid transparent;
}
.icon-grid svg {
  width: 20px;
  height: 20px;
}
.icon-grid button:hover,
.icon-grid button:focus-visible {
  color: var(--ui-accent-hover);
  background: var(--ui-hover);
  outline-offset: -2px;
}
.icon-grid [aria-pressed='true'] {
  color: var(--ui-accent);
  background: var(--ui-selected);
  border-color: var(--ui-accent-edge);
}
.icon-message {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--ui-muted);
}
.icon-summary {
  border-top: 1px solid var(--ui-line);
  padding-top: 14px;
  min-height: 34px;
}
.icon-summary svg {
  color: var(--ui-accent);
}
.icon-summary small {
  font-size: var(--ui-caption-size);
}
</style>
