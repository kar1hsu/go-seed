<script setup lang="ts">
import ErrorNotice, {
  showRequestError,
} from '../../../components/ErrorNotice.vue'
import {
  requestFailure,
  type Notice,
} from '../../../components/request-failure'
import ListTable from '../../../components/ListTable.vue'
import { useTableSettings } from '../../../components/table-settings'
import ActionColumn, {
  type RowAction,
} from '../../../components/ActionColumn.vue'
import PageHeader from '../../../components/PageHeader.vue'
import ListPanel from '../../../components/ListPanel.vue'
import { ref } from 'vue'
import { ElButton, ElTag, ElMessage } from 'element-plus'
import { Upload } from '@element-plus/icons-vue'
import {
  files,
  fileStates,
  fileType,
  stateLabel,
  sizeLabel,
  timeLabel,
  type FileRecord,
} from './api'
import { useResourceList } from './use-resource-list'
import ListFilters from '../../../components/ListFilters.vue'
import FilePreview from './FilePreview.vue'
import { useAuthStore } from '../../auth/store'
import { useActionConfirm } from '../../../composables/use-action-confirm'
const auth = useAuthStore()
const confirmAction = useActionConfirm('system.file.read')
const table = useTableSettings('files', [
  {
    key: 'name',
    label: '文件名称',
    minWidth: 250,
    required: true,
    tooltip: true,
  },
  { key: 'size', label: '大小', width: 100 },
  { key: 'source', label: '来源', width: 90 },
  { key: 'status', label: '状态', width: 105 },
  { key: 'createdAt', label: '创建时间', minWidth: 175 },
])
const previewRecord = ref<FileRecord | null>(null)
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
} = useResourceList(files.list, true)
const input = ref<HTMLInputElement>(),
  uploading = ref(false),
  transferError = ref<Notice>(''),
  pending = ref<{ file: File; id: string } | null>(null),
  downloading = ref('')
async function selected(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (input.value) input.value.value = ''
  if (!file) return
  if (file.size === 0 || file.size > 10 * 1024 * 1024 || !fileType(file)) {
    ElMessage.error(
      '请选择 10 MB 以内的 PNG、JPG、PDF、TXT、CSV、JSON 或 ZIP 文件',
    )
    return
  }
  pending.value = { file, id: '' }
  await upload()
}
async function upload() {
  if (uploading.value || !pending.value) return
  const current = pending.value
  uploading.value = true
  transferError.value = ''
  try {
    if (!current.id)
      current.id = (
        await files.create({
          name: current.file.name,
          size: current.file.size,
          contentType: fileType(current.file),
        })
      ).record.id
    await files.upload(current.id, current.file)
    pending.value = null
    ElMessage.success('文件已上传')
  } catch (cause) {
    transferError.value = requestFailure(cause)
  } finally {
    uploading.value = false
    await load()
  }
}
async function download(row: FileRecord) {
  downloading.value = row.id
  try {
    await files.download(row.id, row.name)
  } catch (cause) {
    showRequestError(cause)
  } finally {
    downloading.value = ''
  }
}
async function remove(row: FileRecord) {
  const confirmed = await confirmAction({
    permission: 'system.file.delete',
    message: `确定删除“${row.name}”？删除后无法下载。`,
    title: '删除文件',
    type: 'warning',
    confirmButtonText: '删除',
    valid: () =>
      items.value.some(
        (current) => current.id === row.id && current.status === 'ready',
      ),
  })
  if (!confirmed) return
  try {
    await files.remove(row.id)
    ElMessage.success('已提交删除任务')
    await load()
  } catch (cause) {
    showRequestError(cause)
  }
}

function rowActions(row: FileRecord) {
  const disabled =
    row.status !== 'ready' ||
    (row.source === 'export' && !auth.has('system.task.export'))
  const actions: RowAction[] = [
    {
      title: '预览',
      disabled,
      run: () => {
        previewRecord.value = row
      },
    },
    {
      title: '下载',
      disabled,
      loading: downloading.value === row.id,
      run: () => download(row),
    },
  ]
  if (auth.has('system.file.delete'))
    actions.push({
      title: '删除',
      danger: true,
      disabled: row.status !== 'ready',
      run: () => remove(row),
    })
  return actions
}
</script>
<template>
  <PageHeader
    title="文件管理"
    description="仅展示自己的私有文件。支持常用图片、文档与压缩包，单个文件不超过 10 MB。"
  />
  <ListFilters
    :filters="filters"
    :states="fileStates"
    placeholder="文件名称"
    :loading="loading"
    @search="search"
    @reset="reset"
  />
  <ErrorNotice v-if="error" :error="error" />
  <ErrorNotice v-if="transferError" :error="transferError">
    <ElButton
      v-if="pending && auth.has('system.file.upload')"
      link
      type="primary"
      :loading="uploading"
      @click="upload"
      >重试上传</ElButton
    >
  </ErrorNotice>
  <ListPanel
    :table="table"
    title="文件列表"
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
      ><input
        ref="input"
        class="visually-hidden"
        type="file"
        accept=".png,.jpg,.jpeg,.pdf,.txt,.csv,.json,.zip"
        aria-label="选择上传文件"
        @change="selected"
      />
      <ElButton
        v-if="auth.has('system.file.upload')"
        type="primary"
        :icon="Upload"
        :loading="uploading"
        @click="input?.click()"
        >{{ uploading ? '上传中…' : '上传文件' }}</ElButton
      ></template
    >
    <ListTable
      :table="table"
      :data="items"
      :empty-text="
        loading ? '加载中…' : '暂无文件，上传文件或完成导出后将在此显示'
      "
    >
      <template #size="{ row }">{{ sizeLabel(row.size) }}</template>
      <template #source="{ row }">{{
        row.source === 'export' ? '任务导出' : '手动上传'
      }}</template>
      <template #status="{ row }"
        ><ElTag
          :type="
            row.status === 'ready'
              ? 'success'
              : row.status === 'deleting'
                ? 'warning'
                : 'info'
          "
          effect="plain"
          size="small"
          >{{ stateLabel(row.status, 'file') }}</ElTag
        ></template
      >
      <template #createdAt="{ row }">{{ timeLabel(row.createdAt) }}</template>
      <template #default>
        <ActionColumn
          :width="190"
          :label="(row) => row.name"
          :actions="rowActions"
        />
      </template>
    </ListTable>
  </ListPanel>
  <p class="list-footnote">
    未完成的上传会在 24
    小时后由定时任务清理。下载链接需登录授权，不提供公开访问地址。
  </p>
  <FilePreview v-model="previewRecord" />
</template>
