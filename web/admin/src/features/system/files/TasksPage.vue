<script setup lang="ts">
import ErrorNotice, {
  showRequestError,
} from '../../../components/ErrorNotice.vue'
import ListTable from '../../../components/ListTable.vue'
import { useTableSettings } from '../../../components/table-settings'
import ActionColumn, {
  type RowAction,
} from '../../../components/ActionColumn.vue'
import PageHeader from '../../../components/PageHeader.vue'
import AdminDialog from '../../../components/AdminDialog.vue'
import ListPanel from '../../../components/ListPanel.vue'
import { randomUUID } from '../../../lib/random'
import { onActivated, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ElButton,
  ElTag,
  ElMessage,
  ElDescriptions,
  ElDescriptionsItem,
} from 'element-plus'
import { Download } from '@element-plus/icons-vue'
import {
  tasks,
  files,
  taskStates,
  stateLabel,
  taskNames,
  timeLabel,
  type TaskRecord,
} from './api'
import { useResourceList } from './use-resource-list'
import ListFilters from '../../../components/ListFilters.vue'
import { useAuthStore } from '../../auth/store'
import { useActionConfirm } from '../../../composables/use-action-confirm'
const auth = useAuthStore()
const confirmAction = useActionConfirm('system.task.read')
const table = useTableSettings('tasks', [
  { key: 'kind', label: '任务', minWidth: 220, required: true },
  { key: 'status', label: '状态', width: 105 },
  { key: 'attempts', label: '执行次数', width: 100 },
  { key: 'error', label: '最近结果', minWidth: 240, tooltip: true },
  { key: 'createdAt', label: '提交时间', minWidth: 175 },
])
const {
  query,
  filters,
  items,
  total,
  loading,
  error,
  load,
  onPageChange,
  search,
  reset,
} = useResourceList(tasks.list, true)
const route = useRoute(),
  router = useRouter()
function taskId(value: unknown) {
  return typeof value === 'string' && /^[1-9]\d{0,19}$/.test(value) ? value : ''
}
query.keyword = filters.keyword = taskId(route.query.taskId)
// A schedule link may reuse the same URL after a manual search. Ordinary
// tab switches carry no schedule state and keep their cached filters.
onActivated(() => {
  if (!router.options.history.state.fromSchedule) return
  const id = taskId(route.query.taskId)
  if (!id) return
  filters.keyword = id
  filters.status = ''
  search()
})
function resetSearch() {
  if (route.query.taskId) void router.replace({ path: route.path })
  else reset()
}
const creating = ref(false),
  requestKey = ref(''),
  selected = ref<TaskRecord | null>(null),
  dialog = ref(false),
  retrying = ref('')
async function create() {
  if (creating.value) return
  creating.value = true
  try {
    if (!requestKey.value) requestKey.value = randomUUID()
    await tasks.export(requestKey.value)
    requestKey.value = ''
    ElMessage.success('导出任务已提交')
    await load()
  } catch (cause) {
    showRequestError(cause)
  } finally {
    creating.value = false
  }
}
async function retry(row: TaskRecord) {
  const confirmed = await confirmAction({
    permission: 'system.task.retry',
    message: '确认重新执行此任务？系统会重新检查当前权限。',
    title: '重试任务',
    confirmButtonText: '重试',
    valid: () =>
      items.value.some((current) => current.id === row.id && current.retryable),
  })
  if (!confirmed) return
  retrying.value = row.id
  try {
    await tasks.retry(row.id)
    ElMessage.success('任务已重新排队')
    await load()
  } catch (cause) {
    showRequestError(cause)
  } finally {
    retrying.value = ''
  }
}
async function download(row: TaskRecord) {
  try {
    await files.download(row.fileId, `dictionaries-${row.id}.csv`)
  } catch (cause) {
    showRequestError(cause)
  }
}
function details(row: TaskRecord) {
  selected.value = row
  dialog.value = true
}

function rowActions(row: TaskRecord) {
  const actions: RowAction[] = [{ title: '详情', run: () => details(row) }]
  if (
    row.kind === 'system.dictionary_export.v1' &&
    auth.has('system.task.export')
  )
    actions.push({
      title: '下载',
      disabled: row.status !== 'succeeded',
      run: () => download(row),
    })
  if (row.retryable && auth.has('system.task.retry'))
    actions.push({
      title: '重试',
      loading: retrying.value === row.id,
      run: () => retry(row),
    })
  return actions
}
</script>
<template>
  <PageHeader
    title="任务中心"
    description="查看异步任务进度与执行结果。列表每 5 秒更新，失败任务可在修复原因后重试。"
  />
  <ListFilters
    :filters="filters"
    :states="taskStates"
    placeholder="任务编号 / 计划名称 / 类型 / Trace ID"
    :loading="loading"
    @search="search"
    @reset="resetSearch"
  />
  <ErrorNotice v-if="error" :error="error" />
  <ListPanel
    :table="table"
    title="任务列表"
    :total="total"
    :loading="loading"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    @refresh="load"
    :page-sizes="[10, 20, 50, 100]"
    @current-change="onPageChange"
    @size-change="search"
  >
    <template #tools
      ><ElButton
        v-if="auth.has('system.task.export')"
        type="primary"
        :icon="Download"
        :loading="creating"
        @click="create"
        >导出字典 CSV</ElButton
      ></template
    >
    <ListTable
      :table="table"
      :data="items"
      :empty-text="loading ? '加载中…' : '暂无任务'"
    >
      <template #kind="{ row }"
        ><div class="role-cell">
          <strong>{{ taskNames[row.kind] || row.kind }}</strong
          ><small
            >#{{ row.id
            }}<template v-if="row.scheduleName">
              · {{ row.scheduleName }} ·
              {{ row.trigger === 'manual' ? '手动' : '定时' }}</template
            ></small
          >
        </div></template
      >
      <template #status="{ row }"
        ><ElTag
          :type="
            row.status === 'succeeded'
              ? 'success'
              : row.status === 'failed'
                ? 'danger'
                : row.status === 'running'
                  ? 'primary'
                  : 'info'
          "
          effect="plain"
          size="small"
          >{{ stateLabel(row.status, 'task') }}</ElTag
        ></template
      >
      <template #attempts="{ row }"
        >{{ row.attempts }} / {{ row.maxAttempts }}</template
      >
      <template #error="{ row }">{{
        row.error || (row.status === 'succeeded' ? '执行成功' : '—')
      }}</template>
      <template #createdAt="{ row }">{{ timeLabel(row.createdAt) }}</template>
      <template #default>
        <ActionColumn
          :width="180"
          :label="(row) => '任务 ' + row.id"
          :actions="rowActions"
        />
      </template>
    </ListTable>
  </ListPanel>
  <AdminDialog v-model="dialog" title="任务详情" width="580px"
    ><ElDescriptions v-if="selected" :column="1" border>
      <ElDescriptionsItem label="任务 ID">{{ selected.id }}</ElDescriptionsItem
      ><ElDescriptionsItem label="类型">{{
        taskNames[selected.kind] || selected.kind
      }}</ElDescriptionsItem
      ><ElDescriptionsItem v-if="selected.scheduleName" label="来源计划"
        >{{ selected.scheduleName }} ·
        {{
          selected.trigger === 'manual' ? '手动执行' : '定时触发'
        }}</ElDescriptionsItem
      >
      <ElDescriptionsItem v-if="selected.scheduledAt" label="计划时间">{{
        timeLabel(selected.scheduledAt)
      }}</ElDescriptionsItem>
      <ElDescriptionsItem label="状态">{{
        stateLabel(selected.status, 'task')
      }}</ElDescriptionsItem
      ><ElDescriptionsItem label="执行次数"
        >{{ selected.attempts }} /
        {{ selected.maxAttempts }}</ElDescriptionsItem
      ><ElDescriptionsItem label="提交时间">{{
        timeLabel(selected.createdAt)
      }}</ElDescriptionsItem
      ><ElDescriptionsItem label="更新时间">{{
        timeLabel(selected.updatedAt)
      }}</ElDescriptionsItem
      ><ElDescriptionsItem
        v-if="selected.status === 'pending'"
        label="最早执行时间"
        >{{ timeLabel(selected.nextRunAt) }}</ElDescriptionsItem
      ><ElDescriptionsItem label="Trace ID"
        ><span class="break-word">{{
          selected.traceId || '系统定时任务'
        }}</span></ElDescriptionsItem
      ><ElDescriptionsItem label="最近结果">{{
        selected.error || '—'
      }}</ElDescriptionsItem>
    </ElDescriptions></AdminDialog
  >
</template>
