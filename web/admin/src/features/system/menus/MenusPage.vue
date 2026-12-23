<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  Plus,
  RefreshRight,
  Search,
  Pointer,
  MoreFilled,
  Lock,
} from '@element-plus/icons-vue'
import {
  ElButton,
  ElDialog,
  ElDropdown,
  ElDropdownMenu,
  ElDropdownItem,
  ElForm,
  ElFormItem,
  ElInput,
  ElInputNumber,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
} from 'element-plus'
import { authMessage, useAuthStore } from '../../auth/store'
import { api, APIError } from '../../../lib/http'
import { unwrap } from '../../../lib/api-response'
import { icons, menuIcon } from '../../../router/navigation'
import { pageComponents } from '../../../router/menu-layout'
import {
  filterRows,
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
const narrowScreen = window.matchMedia('(max-width: 620px)')
const narrow = ref(narrowScreen.matches)
function resizeMenu() {
  narrow.value = narrowScreen.matches
}
const header = { 'X-CSRF': '1' as const }
const tree = ref<MenuTree>({ revision: '', groups: [] })
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const keyword = ref('')
const editing = ref<MenuRow>()
const form = ref<MenuForm>()
const formError = ref('')
const expanded = ref<string[]>([])
const rows = computed(() => rowsOf(tree.value))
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
async function load() {
  const request = ++sequence
  error.value = ''
  loading.value = true
  try {
    const data = await unwrap(api.GET('/admin-api/v1/system/menus'))
    if (request === sequence) received(data)
  } catch (cause) {
    if (request === sequence) error.value = authMessage(cause)
  } finally {
    if (request === sequence) loading.value = false
  }
}
function open(kind: MenuKind, row?: MenuRow, parent?: MenuRow) {
  editing.value = row
  formError.value = ''
  const parentId = row?.parentId ?? parent?.id ?? '0'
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
    title: row?.title ?? '',
    path: row?.path ?? '',
    component: row?.component ?? '',
    permission: row?.permission ?? '',
    icon:
      row?.icon ??
      (kind === 'button'
        ? ''
        : kind === 'directory'
          ? 'FolderOpened'
          : 'Document'),
    sort: row?.sort ?? sort,
    enabled: row?.enabled ?? true,
    hidden: row?.hidden ?? false,
  }
}
function deletionBlock(row: MenuRow) {
  if (row.builtIn) return '内置资源不可删除'
  if (row.assigned) return '请先在角色管理中取消授权'
  if (row.children.length) return '请先移动或删除下级资源'
  return ''
}

function rowActions(row: MenuRow) {
  const actions: {
    title: string
    run: () => void
    reason?: string
    danger?: boolean
  }[] = []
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
  received(data)
  form.value = undefined
  ElMessage.success('菜单已更新')
  try {
    await auth.permissionsChanged()
  } catch {
    error.value = '已保存，侧栏刷新失败，请重新加载页面'
  }
}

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
      ? await unwrap(
          api.PUT('/admin-api/v1/system/menus/{id}', {
            params: { header, path: { id: editing.value.id } },
            body,
          }),
        )
      : await unwrap(
          api.POST('/admin-api/v1/system/menus', { params: { header }, body }),
        )
    if (body.parentId !== '0')
      expanded.value = [...new Set([...expanded.value, body.parentId])]
    await saved(data)
  } catch (cause) {
    formError.value =
      cause instanceof APIError && cause.code === 100409
        ? '菜单已变更或该操作会影响现有授权，请刷新后再试。'
        : authMessage(cause)
  } finally {
    saving.value = false
  }
}

async function remove(row: MenuRow) {
  if (saving.value || deletionBlock(row)) return
  const revision = tree.value.revision
  try {
    await ElMessageBox.confirm(
      '确定删除' + kindLabel[row.kind] + '“' + row.title + '”吗？',
      '删除' + kindLabel[row.kind],
      { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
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
    ElMessage.error(authMessage(cause))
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
onMounted(() => {
  narrowScreen.addEventListener('change', resizeMenu)
  void load()
})
onBeforeUnmount(() => {
  narrowScreen.removeEventListener('change', resizeMenu)
  sequence++
})
</script>

<template>
  <div class="page-heading">
    <div>
      <h1>菜单管理</h1>
      <p>维护侧栏目录、页面路由和操作按钮，在角色管理中分配权限。</p>
    </div>
  </div>
  <div v-if="error" role="alert" class="error-notice">{{ error }}</div>
  <section class="panel">
    <div class="panel-heading menu-toolbar">
      <h2>
        菜单树
        <span class="count-label"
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
    <div class="panel-table management-table menu-table" :aria-busy="loading">
      <ElTable
        :data="matches"
        row-key="id"
        :expand-row-keys="expandedKeys"
        :indent="20"
        :empty-text="
          loading ? '加载中…' : keyword ? '没有匹配的菜单' : '暂无菜单'
        "
        @expand-change="expand"
      >
        <ElTableColumn label="名称" min-width="246" class-name="node-title">
          <template #default="{ row }">
            <span class="node-name" :class="row.kind">
              <component
                :is="row.kind === 'button' ? Pointer : menuIcon(row.icon)"
                class="small-icon"
              />
              <span class="node-label">{{ row.title }}</span>
              <Lock
                v-if="row.builtIn"
                class="tiny-icon builtin"
                aria-label="内置资源"
              />
            </span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="类型" width="82">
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
          min-width="214"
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
        <ElTableColumn label="权限标识" min-width="193" show-overflow-tooltip>
          <template #default="{ row }"
            ><code v-if="row.permission" class="permission-code">{{
              row.permission
            }}</code
            ><span v-else class="muted">{{
              row.kind === 'menu' ? '登录可见' : '—'
            }}</span></template
          >
        </ElTableColumn>
        <ElTableColumn label="排序" width="68" prop="sort" align="center" />
        <ElTableColumn label="侧栏" width="68" align="center">
          <template #default="{ row }"
            ><span :class="{ muted: row.hidden || row.kind === 'button' }">{{
              row.kind === 'button' ? '—' : row.hidden ? '隐藏' : '显示'
            }}</span></template
          >
        </ElTableColumn>
        <ElTableColumn label="状态" width="94">
          <template #default="{ row }"
            ><span class="status-dot" :class="{ enabled: row.active }"></span
            >{{
              !row.enabled ? '停用' : row.active ? '启用' : '未生效'
            }}</template
          >
        </ElTableColumn>
        <ElTableColumn
          v-if="canEdit || canCreate || canDelete"
          label="操作"
          fixed="right"
          :width="narrow ? 64 : 182"
        >
          <template #default="{ row }">
            <ElDropdown
              v-if="narrow && rowActions(row as MenuRow).length"
              trigger="click"
            >
              <button
                class="icon-button"
                :aria-label="row.title + '操作'"
                :disabled="saving || loading"
              >
                <MoreFilled class="icon" />
              </button>
              <template #dropdown>
                <ElDropdownMenu>
                  <ElDropdownItem
                    v-for="action in rowActions(row as MenuRow)"
                    :key="action.title"
                    :disabled="!!action.reason || saving || loading"
                    @click="action.run"
                    ><span
                      :class="{
                        'delete-action': action.danger && !action.reason,
                      }"
                      >{{ action.title }}</span
                    ></ElDropdownItem
                  >
                </ElDropdownMenu>
              </template>
            </ElDropdown>
            <template v-else-if="!narrow">
              <ElButton
                v-for="action in rowActions(row as MenuRow)"
                :key="action.title"
                link
                :type="action.danger ? 'danger' : 'primary'"
                :title="action.reason"
                :disabled="!!action.reason || saving || loading"
                @click="action.run"
                >{{ action.title }}</ElButton
              >
            </template>
          </template>
        </ElTableColumn>
      </ElTable>
    </div>
  </section>
  <ElDialog
    :model-value="!!form"
    class="admin-dialog"
    align-center
    append-to-body
    destroy-on-close
    width="590px"
    :title="(editing ? '编辑' : '新增') + (form ? kindLabel[form.kind] : '')"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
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
            controls-position="right"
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
        <ElSelect v-model="form.icon" filterable>
          <template #prefix
            ><component :is="menuIcon(form.icon)" class="small-icon"
          /></template>
          <ElOption
            v-for="(icon, name) in icons"
            :key="name"
            :label="name"
            :value="name"
            ><span class="node-name"
              ><component :is="icon" class="small-icon" />{{ name }}</span
            ></ElOption
          >
        </ElSelect>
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
      <p v-if="formError || stale" class="error-notice" role="alert">
        {{ stale ? '菜单已被其他人修改，请关闭弹窗后重新编辑。' : formError }}
      </p>
    </ElForm>
    <template #footer>
      <ElButton :disabled="saving" @click="form = undefined">取消</ElButton>
      <ElButton type="primary" :loading="saving" :disabled="stale" @click="save"
        >保存</ElButton
      >
    </template>
  </ElDialog>
</template>
<style scoped>
.menu-toolbar,
.menu-toolbar .table-tools {
  flex-wrap: wrap;
}
.menu-toolbar {
  height: auto;
  min-height: 64px;
  padding: 14px 18px;
}
.menu-search {
  width: 245px;
}
.menu-table {
  padding-bottom: 12px;
}
.menu-table :deep(td.node-title .cell) {
  display: flex;
  align-items: center;
}
.menu-table :deep(td.node-title .cell > .el-table__placeholder),
.menu-table :deep(td.node-title .cell > .el-table__expand-icon) {
  flex: none;
}
.delete-action {
  color: var(--el-color-danger);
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
.node-name > svg {
  flex: none;
}
.node-name.directory {
  font-weight: 600;
}
.node-name.button {
  color: var(--el-text-color-regular);
}
.node-name .small-icon {
  color: #748097;
}
.builtin {
  color: #adb5c1;
}
.route-cell {
  line-height: 20px;
}
.route-cell small {
  display: block;
  color: #8b93a1;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.permission-code {
  color: #536079;
  font:
    12px/1.6 ui-monospace,
    SFMono-Regular,
    Menlo,
    monospace;
}
.node-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 132px;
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
    grid-template-columns: minmax(0, 1fr) 104px;
    gap: 12px;
  }
}
</style>
