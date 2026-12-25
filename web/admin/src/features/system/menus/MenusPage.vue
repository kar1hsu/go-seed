<script setup lang="ts">
import ActionColumn, {
  type RowAction,
} from '../../../components/ActionColumn.vue'
import PageHeader from '../../../components/PageHeader.vue'
import AdminDialog from '../../../components/AdminDialog.vue'
import StatusIndicator from '../../../components/StatusIndicator.vue'
import { computed, ref, shallowRef, watch } from 'vue'
import { usePageLoad } from '../../../composables/use-page-load'
import {
  Plus,
  RefreshRight,
  Search,
  Rank,
  Pointer,
  Lock,
} from '@element-plus/icons-vue'
import {
  ElButton,
  ElForm,
  ElFormItem,
  ElInput,
  ElInputNumber,
  ElMessage,
  ElOption,
  ElSelect,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
} from 'element-plus'
import { useAuthStore } from '../../auth/store'
import { useActionConfirm } from '../../../composables/use-action-confirm'
import ErrorNotice, {
  showRequestError,
} from '../../../components/ErrorNotice.vue'
import {
  requestFailure,
  type Notice,
} from '../../../components/request-failure'
import { api, APIError } from '../../../lib/http'
import { unwrap } from '../../../lib/api-response'
import { menuIcon } from '../../../router/navigation'
import IconPicker from '../../../components/IconPicker.vue'
import { pageComponents } from '../../../router/menu-layout'
import {
  filterRows,
  editValues,
  movedSort,
  flatten,
  kindLabel,
  rowsOf,
  validateNode,
  type MenuForm,
  type MenuKind,
  type MenuRow,
  type MenuTree,
} from './tree'

const auth = useAuthStore()
const confirmAction = useActionConfirm('system.menu.read')
const header = { 'X-CSRF': '1' as const }
const tree = ref<MenuTree>({ revision: '', groups: [] })
const loading = ref(false)
const saving = ref(false)
const error = ref<Notice>('')
const keyword = ref('')
const editing = ref<MenuRow>()
const form = ref<MenuForm>()
const formError = ref<Notice>('')
const expanded = ref<string[]>([])
const rows = computed(() => rowsOf(tree.value))
const directoryTones = computed(
  () => new Map(rows.value.map(({ id }, index) => [id, index % 5])),
)
const all = computed(() => flatten(rows.value))
const matches = computed(() => filterRows(rows.value, keyword.value))
const expandable = computed(() =>
  all.value.filter((row) => row.children.length).map((row) => row.id),
)
const expandAll = computed(() =>
  expandable.value.every((id) => expanded.value.includes(id)),
)
const expandedKeys = computed(() =>
  keyword.value.trim() ? expandable.value : expanded.value,
)
const counts = computed(() => ({
  pages: all.value.filter((r) => r.kind === 'menu').length,
  buttons: all.value.filter((r) => r.kind === 'button').length,
}))
const canCreate = computed(() => auth.has('system.menu.create'))
const canEdit = computed(() => auth.has('system.menu.update'))
const canDelete = computed(() => auth.has('system.menu.delete'))
const canConfigure = computed(
  () => !editing.value || auth.has('system.menu.manage'),
)
const bound = computed(
  () => !!editing.value && (editing.value.builtIn || editing.value.assigned),
)
const core = computed(
  () =>
    !!editing.value?.builtIn &&
    (['/', '/account/security'].includes(editing.value.path) ||
      [
        'system.menu.read',
        'system.menu.update',
        'system.menu.create',
        'system.menu.delete',
        'system.menu.manage',
        'system.role.read',
        'system.role.grant',
        'system.user.read',
        'system.user.assign_role',
      ].includes(editing.value.permission)),
)
const parents = computed(() =>
  all.value.filter(
    (row) =>
      row.kind === (form.value?.kind === 'button' ? 'menu' : 'directory'),
  ),
)
const components = computed(() =>
  pageComponents.map((value) => {
    const page = all.value.find((row) => row.builtIn && row.component === value)
    return {
      value,
      label: page ? page.title + ' · ' + value : value,
      disabled: !!page?.permission && !auth.has(page.permission),
    }
  }),
)
const stale = computed(
  () =>
    !!auth.navigation?.revision &&
    !!tree.value.revision &&
    BigInt(auth.navigation.revision) > BigInt(tree.value.revision),
)
let sequence = 0

function expand(row: MenuRow, open: boolean | MenuRow[]) {
  if (typeof open !== 'boolean') return
  if (keyword.value.trim()) return
  const ids = new Set(expanded.value)
  if (open) ids.add(row.id)
  else ids.delete(row.id)
  expanded.value = [...ids]
}
function received(data: MenuTree) {
  const first = !tree.value.revision
  tree.value = data
  expanded.value = first
    ? data.groups.map((group) => group.id)
    : expanded.value.filter((id) => expandable.value.includes(id))
}
const load = usePageLoad(loading, read, () => {
  sequence++
  loading.value = false
})
async function read() {
  const request = ++sequence
  error.value = ''
  loading.value = true
  try {
    const data = await unwrap(api.GET('/admin-api/v1/system/menus'))
    if (request === sequence) received(data)
  } catch (cause) {
    if (request === sequence) error.value = requestFailure(cause)
  } finally {
    if (request === sequence) loading.value = false
  }
}
function open(kind: MenuKind, row?: MenuRow, parent?: MenuRow) {
  editing.value = row
  formError.value = ''
  if (row) {
    form.value = editValues(row, tree.value.revision)
    return
  }
  const parentId = parent?.id ?? '0'
  const siblings = parent
    ? all.value.filter((r) => r.parentId === parent.id)
    : rows.value
  const sort = Math.min(
    999999,
    Math.max(0, ...siblings.map((s) => s.sort)) + 10,
  )
  form.value = {
    kind,
    parentId,
    revision: tree.value.revision,
    title: '',
    path: '',
    component: '',
    permission: '',
    icon:
      kind === 'button'
        ? ''
        : kind === 'directory'
          ? 'FolderOpened'
          : 'Document',
    sort,
    enabled: true,
    hidden: false,
  }
}
function deletionBlock(row: MenuRow) {
  if (row.builtIn) return '内置资源不可删除'
  if (row.assigned) return '请先在角色管理中取消授权'
  if (row.children.length) return '请先移动或删除下级资源'
  return ''
}

function rowActions(row: MenuRow) {
  const actions: RowAction[] = []
  if (canEdit.value)
    actions.push({ title: '编辑', run: () => open(row.kind, row) })
  if (canCreate.value && row.kind !== 'button') {
    const kind = row.kind === 'directory' ? 'menu' : 'button'
    actions.push({
      title: '新增' + kindLabel[kind],
      run: () => open(kind, undefined, row),
    })
  }
  if (canDelete.value && !row.builtIn)
    actions.push({
      title: '删除',
      danger: true,
      reason: deletionBlock(row),
      run: () => remove(row),
    })
  return actions
}

async function saved(data: MenuTree) {
  error.value = ''
  received(data)
  form.value = undefined
  ElMessage.success('菜单已更新')
  try {
    await auth.permissionsChanged()
  } catch (cause) {
    error.value = requestFailure(cause, '已保存，侧栏刷新失败，请重新加载页面')
  }
}

function update(row: MenuRow, body: MenuForm) {
  return unwrap(
    api.PUT('/admin-api/v1/system/menus/{id}', {
      params: { header, path: { id: row.id } },
      body,
    }),
  )
}

const canSort = computed(
  () =>
    canEdit.value &&
    !keyword.value.trim() &&
    !form.value &&
    !saving.value &&
    !loading.value &&
    !stale.value,
)
const dragging = shallowRef<MenuRow>()
const destination = ref('')

function dragClass({ row }: { row: MenuRow }) {
  const source = dragging.value
  if (!source) return ''
  if (row.id === source.id) return 'dragging'
  if (row.id !== destination.value) return ''
  return all.value.findIndex((item) => item.id === row.id) <
    all.value.indexOf(source)
    ? 'drop-above'
    : 'drop-below'
}

function clearDrag() {
  dragging.value = undefined
  destination.value = ''
}

function findRow(id: string) {
  return all.value.find((row) => row.id === id)
}

function editSort(id: string) {
  const row = findRow(id)
  if (canSort.value && row) open(row.kind, row)
}

function beginDrag(event: DragEvent, id: string) {
  const row = findRow(id)
  if (!canSort.value || !row || !event.dataTransfer)
    return event.preventDefault()
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('application/x-menu-row', row.id)
  dragging.value = row
}

function dropTarget(event: DragEvent) {
  const source = dragging.value
  if (!canSort.value || !source || !(event.target instanceof Element)) return
  const id = event.target
    .closest('tr')
    ?.querySelector<HTMLElement>('[data-sort-id]')?.dataset.sortId
  const target = id && findRow(id)
  if (
    !target ||
    target.parentId !== source.parentId ||
    target.id === source.id
  ) {
    destination.value = ''
    return
  }
  event.preventDefault()
  destination.value = target.id
  if (event.type === 'drop') {
    clearDrag()
    void move(source, target)
  }
}

function nudge(id: string, step: number) {
  const row = findRow(id)
  if (!row) return
  const siblings = all.value.filter((item) => item.parentId === row.parentId)
  const target =
    siblings[siblings.findIndex((item) => item.id === row.id) + step]
  if (target) void move(row, target)
}

async function move(row: MenuRow, target: MenuRow) {
  if (!canSort.value) return
  const sort = movedSort(all.value, row, target)
  if (sort === undefined) {
    ElMessage.warning('相邻排序值过于接近，请先编辑排序留出间隔')
    return
  }
  saving.value = true
  try {
    await saved(
      await update(row, { ...editValues(row, tree.value.revision), sort }),
    )
  } catch (cause) {
    if (cause instanceof APIError && cause.code === 100409) await load()
    error.value = requestFailure(cause)
  } finally {
    saving.value = false
  }
}

watch([canSort, tree], clearDrag)

watch(
  () => auth.permissions,
  (_, previous) => {
    if (!form.value) return
    const writable = editing.value ? canEdit.value : canCreate.value
    if (
      !writable ||
      (previous.includes('system.menu.manage') && !canConfigure.value)
    )
      form.value = undefined
  },
)

async function save() {
  if (!form.value || saving.value || stale.value) return
  const body = {
    ...form.value,
    title: form.value.title.trim(),
    permission: form.value.permission.trim(),
    path: form.value.path.trim(),
  }
  formError.value = validateNode(body, all.value, editing.value)
  if (formError.value) return
  saving.value = true
  try {
    const data = editing.value
      ? await update(editing.value, body)
      : await unwrap(
          api.POST('/admin-api/v1/system/menus', { params: { header }, body }),
        )
    if (body.parentId !== '0')
      expanded.value = [...new Set([...expanded.value, body.parentId])]
    await saved(data)
  } catch (cause) {
    formError.value =
      cause instanceof APIError && cause.code === 100409
        ? requestFailure(
            cause,
            '菜单已变更或该操作会影响现有授权，请刷新后再试。',
          )
        : requestFailure(cause)
  } finally {
    saving.value = false
  }
}

async function remove(row: MenuRow) {
  if (saving.value || deletionBlock(row)) return
  const revision = tree.value.revision
  const confirmed = await confirmAction({
    permission: 'system.menu.delete',
    message: '确定删除' + kindLabel[row.kind] + '“' + row.title + '”吗？',
    title: '删除' + kindLabel[row.kind],
    type: 'warning',
    confirmButtonText: '删除',
    valid: () => !stale.value && revision === tree.value.revision,
  })
  if (!confirmed) return
  saving.value = true
  try {
    await saved(
      await unwrap(
        api.DELETE('/admin-api/v1/system/menus/{id}', {
          params: { path: { id: row.id }, header, query: { revision } },
        }),
      ),
    )
  } catch (cause) {
    showRequestError(cause)
    await load()
  } finally {
    saving.value = false
  }
}
watch(
  () => auth.policyVersion,
  () => {
    if (!form.value && !saving.value && auth.has('system.menu.read'))
      void load()
  },
)
watch(
  () => !!form.value,
  (open) => {
    if (!open && stale.value && !saving.value) void load()
  },
)
</script>

<template>
  <PageHeader
    title="菜单管理"
    description="维护侧栏目录、页面路由和操作按钮，在角色管理中分配权限。"
  />
  <ErrorNotice v-if="error" :error="error" />
  <section class="panel">
    <div class="panel-heading menu-toolbar">
      <h2>
        菜单树
        <span class="panel-caption"
          >{{ rows.length }} 个目录 · {{ counts.pages }} 个菜单 ·
          {{ counts.buttons }} 个按钮</span
        >
      </h2>
      <div class="table-tools">
        <ElInput
          v-model="keyword"
          clearable
          :prefix-icon="Search"
          placeholder="搜索名称、路径或权限标识"
          aria-label="搜索菜单"
          class="menu-search"
        />
        <ElButton
          :disabled="!!keyword.trim() || !expandable.length"
          @click="expanded = expandAll ? [] : expandable"
          >{{ expandAll ? '全部收起' : '全部展开' }}</ElButton
        >
        <ElButton
          v-if="canCreate"
          type="primary"
          :icon="Plus"
          :disabled="!tree.revision || loading || saving"
          @click="open('directory')"
          >新增目录</ElButton
        >
        <ElButton
          :icon="RefreshRight"
          :loading="loading"
          :disabled="saving"
          aria-label="刷新菜单"
          @click="load"
        />
      </div>
    </div>
    <div
      class="panel-table management-table menu-table"
      :aria-busy="loading"
      @dragover="dropTarget"
      @drop="dropTarget"
      @dragleave.self="destination = ''"
    >
      <ElTable
        :data="matches"
        :row-class-name="dragClass"
        row-key="id"
        :expand-row-keys="expandedKeys"
        :indent="20"
        :empty-text="
          loading ? '加载中…' : keyword ? '没有匹配的菜单' : '暂无菜单'
        "
        @expand-change="expand"
      >
        <ElTableColumn label="名称" min-width="226" class-name="node-title">
          <template #default="{ row }">
            <span
              class="node-name"
              :class="row.kind"
              :data-tone="directoryTones.get(row.id)"
            >
              <button
                v-if="canEdit"
                type="button"
                class="sort-grip"
                :data-sort-id="row.id"
                :draggable="canSort"
                :disabled="!canSort"
                :aria-label="'调整排序，' + row.title"
                aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
                title="拖到同级位置排序，或用 Alt + ↑ / ↓"
                @dragstart="beginDrag($event, row.id)"
                @dragend="clearDrag"
                @keydown.alt.up.prevent="nudge(row.id, -1)"
                @keydown.alt.down.prevent="nudge(row.id, 1)"
                @click="editSort(row.id)"
              >
                <Rank class="small-icon" />
              </button>
              <span class="node-icon"
                ><component
                  :is="row.kind === 'button' ? Pointer : menuIcon(row.icon)"
                  class="small-icon"
              /></span>
              <span class="node-label">{{ row.title }}</span>
              <Lock
                v-if="row.builtIn"
                class="tiny-icon builtin"
                aria-label="内置资源"
              />
            </span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="类型" width="72">
          <template #default="{ row }"
            ><ElTag
              effect="light"
              :type="
                row.kind === 'directory'
                  ? 'primary'
                  : row.kind === 'menu'
                    ? 'success'
                    : 'info'
              "
              size="small"
              >{{ kindLabel[row.kind as MenuKind] }}</ElTag
            ></template
          >
        </ElTableColumn>
        <ElTableColumn
          label="页面路径 / 组件"
          min-width="174"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <div v-if="row.path" class="route-cell">
              <span>{{ row.path }}</span
              ><small>{{ row.component }}</small>
            </div>
            <span v-else-if="row.kind === 'directory'" class="muted"
              >{{
                all.find((n) => n.id === row.id)?.children.length
              }}
              个菜单</span
            >
            <span v-else class="muted">—</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="权限标识" min-width="163" show-overflow-tooltip>
          <template #default="{ row }"
            ><code v-if="row.permission" class="permission-code">{{
              row.permission
            }}</code
            ><span v-else class="muted">{{
              row.kind === 'menu' ? '登录可见' : '—'
            }}</span></template
          >
        </ElTableColumn>
        <ElTableColumn label="排序" width="76" prop="sort" align="center" />
        <ElTableColumn label="侧栏" width="58" align="center">
          <template #default="{ row }"
            ><span :class="{ muted: row.hidden || row.kind === 'button' }">{{
              row.kind === 'button' ? '—' : row.hidden ? '隐藏' : '显示'
            }}</span></template
          >
        </ElTableColumn>
        <ElTableColumn label="状态" width="82">
          <template #default="{ row }"
            ><StatusIndicator :enabled="row.enabled" :active="row.active"
          /></template>
        </ElTableColumn>
        <ActionColumn
          v-if="canEdit || canCreate || canDelete"
          :busy="saving || loading"
          :width="188"
          :label="(row) => row.title"
          :actions="rowActions"
        />
      </ElTable>
    </div>
  </section>
  <AdminDialog
    :model-value="!!form"
    width="590px"
    :title="(editing ? '编辑' : '新增') + (form ? kindLabel[form.kind] : '')"
    :draft="form"
    :busy="saving"
    @update:model-value="form = undefined"
  >
    <ElForm
      v-if="form"
      label-position="top"
      :disabled="saving"
      @submit.prevent="save"
    >
      <ElFormItem
        v-if="form.kind !== 'directory'"
        :label="form.kind === 'button' ? '所属菜单' : '上级目录'"
        required
      >
        <ElSelect
          v-model="form.parentId"
          filterable
          :disabled="form.kind === 'button' && (!canConfigure || bound)"
        >
          <ElOption
            v-for="parent in parents"
            :key="parent.id"
            :value="parent.id"
            :label="parent.title + (parent.path ? ' · ' + parent.path : '')"
          />
        </ElSelect>
      </ElFormItem>
      <div class="node-grid">
        <ElFormItem :label="kindLabel[form.kind] + '名称'" required
          ><ElInput
            v-model="form.title"
            maxlength="64"
            show-word-limit
            placeholder="请输入名称"
        /></ElFormItem>
        <ElFormItem label="排序" required
          ><ElInputNumber
            v-model="form.sort"
            :min="0"
            :max="999999"
            :precision="0"
            aria-label="排序"
        /></ElFormItem>
      </div>
      <template v-if="form.kind === 'menu'">
        <ElFormItem label="页面路径" required>
          <ElInput
            v-model="form.path"
            :disabled="core || !canConfigure"
            placeholder="/reports/daily"
            maxlength="192"
          />
          <p v-if="!core" class="field-help">
            填写后台内的相对路径，无需加后台挂载前缀。
          </p>
        </ElFormItem>
        <ElFormItem label="页面组件" required>
          <ElSelect
            v-model="form.component"
            filterable
            placeholder="选择已发布的页面组件"
            :disabled="bound || !canConfigure"
          >
            <ElOption v-for="c in components" :key="c.value" v-bind="c" />
          </ElSelect>
        </ElFormItem>
      </template>
      <ElFormItem
        v-if="
          form.kind !== 'directory' && (!editing?.builtIn || form.permission)
        "
        label="权限标识"
        required
      >
        <ElInput
          v-model="form.permission"
          :disabled="bound || !canConfigure"
          :placeholder="
            form.kind === 'button'
              ? 'reports.daily.export'
              : 'reports.daily.read'
          "
          maxlength="96"
        />
        <p v-if="!editing" class="field-help">
          与服务端校验的权限码一致，新增后到角色管理授权。
        </p>
        <p v-else-if="editing.assigned && !editing.builtIn" class="field-help">
          已关联角色，修改权限标识前请先取消授权。
        </p>
      </ElFormItem>
      <ElFormItem v-if="form.kind !== 'button'" label="图标" required>
        <IconPicker v-model="form.icon" :disabled="saving" />
      </ElFormItem>
      <div class="node-flags">
        <ElFormItem label="启用"
          ><ElSwitch
            v-model="form.enabled"
            aria-label="启用"
            :disabled="core || !canConfigure"
        /></ElFormItem>
        <ElFormItem v-if="form.kind !== 'button'" label="侧栏显示"
          ><ElSwitch
            :model-value="!form.hidden"
            aria-label="侧栏显示"
            @update:model-value="form.hidden = !$event"
        /></ElFormItem>
      </div>
      <p v-if="editing?.requires.length" class="field-help">
        依赖权限 {{ editing.requires.join('、') }}
      </p>
      <ErrorNotice
        v-if="formError || stale"
        :error="
          stale ? '菜单已被其他人修改，请关闭弹窗后重新编辑。' : formError
        "
      />
    </ElForm>
    <template #footer="{ close }">
      <ElButton :disabled="saving" @click="close">取消</ElButton>
      <ElButton type="primary" :loading="saving" :disabled="stale" @click="save"
        >保存</ElButton
      >
    </template>
  </AdminDialog>
</template>
<style scoped>
.menu-toolbar,
.menu-toolbar .table-tools {
  flex-wrap: wrap;
}
.menu-toolbar {
  gap: 12px;
}
.menu-search {
  width: 245px;
}
.menu-table {
  --node-tone: var(--ui-accent);
}
.sort-grip {
  display: grid;
  place-items: center;
  flex: none;
  width: 24px;
  height: 28px;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--ui-quiet);
  border-radius: var(--ui-small-radius);
  cursor: grab;
}
.sort-grip:disabled {
  color: var(--ui-disabled);
  cursor: default;
}
.sort-grip:enabled:is(:hover, :focus-visible) {
  background: var(--ui-selected);
  color: var(--ui-accent);
}
.menu-table :deep(.dragging .node-name) {
  opacity: 0.5;
}
.menu-table :deep(.drop-above td.el-table__cell) {
  background: var(--ui-selected);
  box-shadow: inset 0 2px var(--ui-accent);
}
.menu-table :deep(.drop-below td.el-table__cell) {
  background: var(--ui-selected);
  box-shadow: inset 0 -2px var(--ui-accent);
}
.menu-table :deep(td.node-title .cell) {
  display: flex;
  align-items: center;
}
.menu-table :deep(td.node-title .cell > .el-table__placeholder),
.menu-table :deep(td.node-title .cell > .el-table__expand-icon) {
  flex: none;
}
.node-name {
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  vertical-align: middle;
  white-space: nowrap;
}
.node-label {
  min-width: 0;
  white-space: normal;
  overflow-wrap: anywhere;
}
.node-icon {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  color: var(--ui-muted);
  flex: none;
}
.directory .node-icon {
  width: 30px;
  height: 30px;
  color: var(--node-tone);
  background: color-mix(in srgb, var(--node-tone) 10%, var(--ui-surface));
  border-radius: var(--ui-control-radius);
}
.menu-table :deep(.el-table__row--level-0) {
  --el-table-tr-bg-color: var(--ui-hover);
}
.menu-table :deep(.el-table__row--level-2 td.el-table__cell) {
  height: 46px;
  color: var(--ui-muted);
  font-size: 12px;
}
.directory[data-tone='1'] {
  --node-tone: var(--ui-success);
}
.directory[data-tone='2'] {
  --node-tone: var(--ui-violet);
}
.directory[data-tone='3'] {
  --node-tone: var(--ui-orange);
}
.directory[data-tone='4'] {
  --node-tone: var(--ui-sky);
}
.node-name.directory {
  font-weight: 600;
}
.node-name.button {
  color: var(--el-text-color-regular);
}
.node-name.button .node-icon {
  color: var(--ui-disabled);
}
.builtin {
  color: var(--ui-disabled);
}
.route-cell {
  line-height: 20px;
}
.route-cell small {
  display: block;
  color: var(--ui-quiet);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.permission-code {
  color: var(--ui-text);
  font: var(--ui-caption-size) / 1.6 var(--ui-mono);
}
.node-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 156px;
  gap: 18px;
}
.node-grid .el-input-number {
  width: 100%;
}
.node-flags {
  display: flex;
  gap: 42px;
}
.node-flags .el-form-item {
  margin: 0;
}
@media (max-width: 620px) {
  .menu-toolbar .table-tools,
  .menu-search {
    width: 100%;
  }
  .node-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
  }
  .node-grid .el-form-item:last-child {
    margin-bottom: 18px;
  }
}
</style>
