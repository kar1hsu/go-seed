<script setup lang="ts">
import ActionColumn, {
  type RowAction,
} from '../../../components/ActionColumn.vue'
import PageHeader from '../../../components/PageHeader.vue'
import AdminDialog from '../../../components/AdminDialog.vue'
import ListPanel from '../../../components/ListPanel.vue'
import { randomUUID } from '../../../lib/random'
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ElButton,
  ElTable,
  ElTableColumn,
  ElTag,
  ElMessage,
  ElMessageBox,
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
import { authMessage, useAuthStore } from '../../auth/store'
const auth = useAuthStore()
const { query, filters, items, total, loading, error, load, search, reset } =
  useResourceList(tasks.list, true)
const route = useRoute(),
  router = useRouter()
function taskId(value: unknown) {
  return typeof value === 'string' && /^[1-9]\d{0,19}$/.test(value) ? value : ''
}
query.keyword = filters.keyword = taskId(route.query.taskId)
watch(
  () => route.query.taskId,
  (value) => {
    const id = taskId(value)
    if (id) {
      filters.status = ''
      filters.keyword = id
      search()
    }
  },
)
function resetSearch() {
  if (route.query.taskId) void router.replace({ path: route.path })
  reset()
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
    ElMessage.error(authMessage(cause))
  } finally {
    creating.value = false
  }
}
async function retry(row: TaskRecord) {
  try {
    await ElMessageBox.confirm(
      '确认重新执行此任务？系统会重新检查当前权限。',
      '重试任务',
      { confirmButtonText: '重试', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  retrying.value = row.id
  try {
    await tasks.retry(row.id)
    ElMessage.success('任务已重新排队')
    await load()
  } catch (cause) {
    ElMessage.error(authMessage(cause))
  } finally {
    retrying.value = ''
  }
}
async function download(row: TaskRecord) {
  try {
    await files.download(row.fileId, `dictionaries-${row.id}.csv`)
  } catch (cause) {
    ElMessage.error(authMessage(cause))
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
  <div v-if="error" class="error-notice" role="alert">{{ error }}</div>
  <ListPanel
    title="任务列表"
    :total="total"
    :loading="loading"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    @refresh="load"
    :page-sizes="[10, 20, 50, 100]"
    @current-change="load"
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
    <ElTable
      :data="items"
      row-key="id"
      :empty-text="loading ? '加载中…' : '暂无任务'"
    >
      <ElTableColumn label="任务" min-width="220"
        ><template #default="{ row }"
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
        ></ElTableColumn
      >
      <ElTableColumn label="状态" width="105"
        ><template #default="{ row }"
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
        ></ElTableColumn
      >
      <ElTableColumn label="执行次数" width="100"
        ><template #default="{ row }"
          >{{ row.attempts }} / {{ row.maxAttempts }}</template
        ></ElTableColumn
      >
      <ElTableColumn
        prop="error"
        label="最近结果"
        min-width="240"
        show-overflow-tooltip
        ><template #default="{ row }">{{
          row.error || (row.status === 'succeeded' ? '执行成功' : '—')
        }}</template></ElTableColumn
      >
      <ElTableColumn label="提交时间" min-width="175"
        ><template #default="{ row }">{{
          timeLabel(row.createdAt)
        }}</template></ElTableColumn
      >
      <ActionColumn
        :width="180"
        :label="(row) => '任务 ' + row.id"
        :actions="rowActions"
      />
    </ElTable>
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
