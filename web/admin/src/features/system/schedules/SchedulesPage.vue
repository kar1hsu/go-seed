<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import {
  ElButton,
  ElDialog,
  ElForm,
  ElFormItem,
  ElInput,
  ElSelect,
  ElOption,
  ElSwitch,
  ElMessage,
  ElMessageBox,
  ElTable,
  ElTableColumn,
  ElPagination,
  ElTag,
  ElRadioGroup,
  ElRadio,
} from 'element-plus'
import { Plus, RefreshRight } from '@element-plus/icons-vue'
import { authMessage, useAuthStore } from '../../auth/store'
import { APIError } from '../../../lib/http'
import { createRunRequests, scheduleTime } from './plan'
import ListFilters from '../components/ListFilters.vue'
import { useList } from '../use-list'
import { stateLabel } from '../files/api'
import { schedules, type Schedule, type Kind } from './api'

const auth = useAuthStore()
const timezone = ref(''),
  kinds = ref<Kind[]>([])
const { query, filters, items, total, loading, error, load, search, reset } =
  useList<Schedule>(async (query) => {
    const result = await schedules.list(query)
    timezone.value = result.timezone
    kinds.value = result.kinds
    return result
  })
const timer = ref<ReturnType<typeof setInterval>>()
onMounted(() => {
  timer.value = setInterval(() => {
    if (
      !busy.value &&
      !dialog.value &&
      !loading.value &&
      document.visibilityState === 'visible'
    )
      void load()
  }, 10000)
})
onBeforeUnmount(() => clearInterval(timer.value))
const selected = ref<Schedule | null>(null),
  dialog = ref(false),
  busy = ref(false),
  formError = ref('')
const form = reactive({
  name: '',
  kind: '',
  cron: '',
  misfire: 'once',
  enabled: true,
})
const presets = [
  { name: '每 15 分钟', cron: '*/15 * * * *' },
  { name: '每小时', cron: '0 * * * *' },
  { name: '每天凌晨 2 点', cron: '0 2 * * *' },
  { name: '每周一凌晨 2 点', cron: '0 2 * * 1' },
]
const canEdit = computed(() =>
  auth.has(
    selected.value ? 'system.schedule.update' : 'system.schedule.create',
  ),
)
const actions = computed(() =>
  [
    'system.schedule.update',
    'system.schedule.delete',
    'system.schedule.run',
  ].some((p) => auth.has(p)),
)
const runOnce = createRunRequests(schedules.run)
const kindName = (code: string) =>
  kinds.value.find((item) => item.code === code)?.name || code
function open(row?: Schedule) {
  selected.value = row || null
  Object.assign(form, {
    name: row?.name || '',
    kind: row?.kind || kinds.value[0]?.code || '',
    cron: row?.cron || '0 2 * * *',
    misfire: row?.misfire || 'once',
    enabled: row?.enabled ?? true,
  })
  formError.value = ''
  dialog.value = true
}
async function refresh() {
  if (loading.value) await load()
  await load()
}
async function save() {
  if (busy.value || !canEdit.value) return
  const name = form.name.trim(),
    cron = form.cron.trim()
  if (!name || !form.kind) {
    formError.value = '请填写计划名称并选择任务类型'
    return
  }
  if (cron.split(/\s+/).length !== 5) {
    formError.value = '请依次填写 5 个字段（分、时、日、月、星期）'
    return
  }
  const data = { name, cron, misfire: form.misfire, enabled: form.enabled }
  busy.value = true
  formError.value = ''
  try {
    if (selected.value)
      await schedules.update(selected.value.id, {
        ...data,
        revision: selected.value.revision,
      })
    else await schedules.create({ ...data, kind: form.kind })
    dialog.value = false
    ElMessage.success('计划已保存')
    await refresh()
  } catch (cause) {
    formError.value =
      cause instanceof APIError && cause.code === 100400
        ? '请检查计划名称和 Cron 表达式，确保存在下次执行时间'
        : authMessage(cause)
    if (cause instanceof APIError && cause.code === 100409) await refresh()
  } finally {
    busy.value = false
  }
}
async function act(row: Schedule, action: 'toggle' | 'delete' | 'run') {
  if (busy.value) return
  const label =
    action === 'run'
      ? '立即执行'
      : action === 'delete'
        ? '删除'
        : row.enabled
          ? '停用'
          : '启用'
  const detail =
    action === 'run'
      ? '将提交一次任务，下次执行时间保持不变。'
      : action === 'delete'
        ? '已生成的任务记录会保留。'
        : row.enabled
          ? '已经提交的任务会继续执行。'
          : '将从下一个符合规则的时间开始执行。'
  try {
    await ElMessageBox.confirm(
      '确认' + label + '“' + row.name + '”？' + detail,
      label + '计划',
      {
        confirmButtonText: label,
        cancelButtonText: '取消',
        type: action === 'delete' ? 'warning' : 'info',
      },
    )
  } catch {
    return
  }
  if (busy.value) return
  busy.value = true
  const { id, revision, name, cron, misfire, enabled } = row
  try {
    if (action === 'run') {
      const { record } = await runOnce(id, revision)
      ElMessage.success('已提交任务 #' + record.id)
    } else {
      if (action === 'delete') await schedules.remove(id, revision)
      else
        await schedules.update(id, {
          revision,
          name,
          cron,
          misfire,
          enabled: !enabled,
        })
      ElMessage.success('计划已' + label)
    }
  } catch (cause) {
    ElMessage.error(authMessage(cause))
  } finally {
    await refresh()
    busy.value = false
  }
}
watch(
  () => auth.permissions,
  () => {
    if (!auth.has('system.schedule.read') || !canEdit.value)
      dialog.value = false
  },
)
</script>
<template>
  <div class="page-heading">
    <div>
      <h1>定时任务</h1>
      <p>管理自动执行计划，按服务时区 {{ timezone }} 调度。</p>
    </div>
  </div>
  <ListFilters
    :filters="filters"
    placeholder="计划名称 / 任务类型编码"
    :loading="loading"
    @search="search"
    @reset="reset"
  />
  <div v-if="error" class="error-notice" role="alert">{{ error }}</div>
  <section class="panel">
    <div class="panel-heading">
      <h2>
        执行计划 <span class="count-label">{{ total }}</span>
      </h2>
      <div class="table-tools">
        <ElButton
          v-if="auth.has('system.schedule.create')"
          :disabled="!kinds.length || busy"
          type="primary"
          :icon="Plus"
          @click="open()"
          >新增计划</ElButton
        >
        <ElButton
          :icon="RefreshRight"
          :loading="loading"
          aria-label="刷新计划列表"
          @click="load"
        />
      </div>
    </div>
    <div class="panel-table management-table" :aria-busy="loading">
      <ElTable
        :data="items"
        row-key="id"
        :empty-text="loading ? '加载中…' : '暂无计划'"
      >
        <ElTableColumn label="计划名称" min-width="212">
          <template #default="{ row }"
            ><div class="role-cell">
              <strong
                >{{ row.name }}
                <ElTag
                  v-if="row.builtin"
                  type="info"
                  effect="plain"
                  size="small"
                  >内置</ElTag
                ></strong
              ><small>{{ kindName(row.kind) }}</small>
            </div></template
          >
        </ElTableColumn>
        <ElTableColumn label="Cron 表达式" min-width="146">
          <template #default="{ row }"
            ><div class="role-cell">
              <code>{{ row.cron }}</code
              ><small>{{
                row.misfire === 'once' ? '错过后补跑一次' : '错过后跳过'
              }}</small>
            </div></template
          >
        </ElTableColumn>
        <ElTableColumn label="下次执行" min-width="178">
          <template #default="{ row }">
            <div v-if="row.lastError" class="role-cell">
              <span class="schedule-error">{{ row.lastError }}</span>
              <small v-if="row.retryAfter">
                {{ scheduleTime(row.retryAfter, timezone) }} 重试
              </small>
            </div>
            <span v-else>{{ scheduleTime(row.nextRunAt, timezone) }}</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="最近任务" min-width="132"
          ><template #default="{ row }">
            <RouterLink
              class="task-link"
              v-if="row.lastTaskId && auth.has('system.task.read')"
              :to="{ path: '/system/tasks', query: { taskId: row.lastTaskId } }"
              >#{{ row.lastTaskId }}
              {{ stateLabel(row.lastStatus, 'task') }}</RouterLink
            >
            <span v-else>{{ stateLabel(row.lastStatus, 'task') || '—' }}</span>
          </template></ElTableColumn
        >
        <ElTableColumn label="状态" width="88"
          ><template #default="{ row }"
            ><span class="status-dot" :class="{ enabled: row.enabled }"></span
            >{{ row.enabled ? '启用' : '停用' }}</template
          ></ElTableColumn
        >
        <ElTableColumn v-if="actions" label="操作" fixed="right" width="236"
          ><template #default="{ row }">
            <ElButton
              v-if="auth.has('system.schedule.update')"
              :disabled="busy"
              type="primary"
              link
              @click="open(row as Schedule)"
              >编辑</ElButton
            >
            <ElButton
              v-if="auth.has('system.schedule.update')"
              :disabled="busy"
              type="primary"
              link
              @click="act(row as Schedule, 'toggle')"
              >{{ row.enabled ? '停用' : '启用' }}</ElButton
            >
            <ElButton
              v-if="auth.has('system.schedule.run')"
              :disabled="busy || !row.enabled"
              type="primary"
              link
              @click="act(row as Schedule, 'run')"
              >立即执行</ElButton
            >
            <ElButton
              v-if="!row.builtin && auth.has('system.schedule.delete')"
              :disabled="busy || row.enabled"
              :title="row.enabled ? '请先停用计划' : '删除计划'"
              type="danger"
              link
              @click="act(row as Schedule, 'delete')"
              >删除</ElButton
            >
          </template></ElTableColumn
        >
      </ElTable>
    </div>
    <div class="table-pagination">
      <span>共 {{ total }} 条</span
      ><ElPagination
        v-model:current-page="query.page"
        v-model:page-size="query.pageSize"
        :page-sizes="[10, 20, 50]"
        :total="total"
        layout="sizes, prev, pager, next"
        @change="load"
      />
    </div>
  </section>
  <ElDialog
    class="admin-dialog"
    align-center
    append-to-body
    v-model="dialog"
    :title="selected ? '编辑计划' : '新增计划'"
    width="510px"
    :close-on-click-modal="false"
    :close-on-press-escape="!busy"
    :show-close="!busy"
    destroy-on-close
  >
    <ElForm label-position="top" :disabled="busy" @submit.prevent="save">
      <ElFormItem label="计划名称" required
        ><ElInput
          v-model="form.name"
          maxlength="64"
          placeholder="请输入计划名称"
          show-word-limit
      /></ElFormItem>
      <ElFormItem label="任务类型" required
        ><ElSelect v-model="form.kind" :disabled="!!selected"
          ><ElOption
            v-for="kind in kinds"
            :key="kind.code"
            :value="kind.code"
            :label="kind.name" /></ElSelect
      ></ElFormItem>
      <ElFormItem label="Cron 表达式" required>
        <ElInput v-model="form.cron" maxlength="128" placeholder="0 2 * * *" />
        <div class="help">分　时　日　月　星期（{{ timezone }}）</div>
        <div class="presets">
          <ElButton
            v-for="p in presets"
            :key="p.cron"
            size="small"
            :type="p.cron === form.cron ? 'primary' : 'default'"
            plain
            @click="form.cron = p.cron"
            >{{ p.name }}</ElButton
          >
        </div>
      </ElFormItem>
      <ElFormItem label="错过执行时间时">
        <ElRadioGroup v-model="form.misfire"
          ><ElRadio value="once">恢复后补跑一次</ElRadio
          ><ElRadio value="skip">跳过</ElRadio></ElRadioGroup
        >
      </ElFormItem>
      <ElFormItem label="启用计划"
        ><ElSwitch v-model="form.enabled" aria-label="启用计划"
      /></ElFormItem>
      <div v-if="formError" class="error-notice" role="alert">
        {{ formError }}
      </div>
    </ElForm>
    <template #footer
      ><ElButton :disabled="busy" @click="dialog = false">取消</ElButton
      ><ElButton
        :disabled="!canEdit"
        type="primary"
        :loading="busy"
        @click="save"
        >保存</ElButton
      ></template
    >
  </ElDialog>
</template>
<style scoped>
.schedule-error {
  color: var(--el-color-danger);
}
.task-link {
  color: var(--el-color-primary);
  text-decoration: none;
}
.task-link:hover {
  text-decoration: underline;
}
.help {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.presets {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.presets .el-button {
  margin: 0;
}
code {
  overflow-wrap: anywhere;
}
</style>
