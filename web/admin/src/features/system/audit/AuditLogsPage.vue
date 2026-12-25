<script setup lang="ts">
import ErrorNotice from '../../../components/ErrorNotice.vue'
import ListTable from '../../../components/ListTable.vue'
import { useTableSettings } from '../../../components/table-settings'
import DateRangeFilter from '../../../components/DateRangeFilter.vue'
import { localInterval, type DateRange } from '../../../lib/date-range'
import PageHeader from '../../../components/PageHeader.vue'
import AdminDialog from '../../../components/AdminDialog.vue'
import ListPanel from '../../../components/ListPanel.vue'
import { reactive, ref, watch } from 'vue'
import { usePageLoad } from '../../../composables/use-page-load'
import {
  ElButton,
  ElDescriptions,
  ElDescriptionsItem,
  ElEmpty,
  ElInput,
  ElOption,
  ElSelect,
  ElTable,
  ElTableColumn,
  ElTag,
} from 'element-plus'
import FilterForm from '../../../components/FilterForm.vue'
import { useAuthStore } from '../../auth/store'
import { createAuditState } from './state'
import type { AuditLog } from './api'

const auth = useAuthStore()
const table = useTableSettings('audit', [
  { key: 'createdAt', label: '操作时间', width: 185 },
  { key: 'actorName', label: '操作人', minWidth: 150 },
  { key: 'actionName', label: '操作类型', minWidth: 170, required: true },
  { key: 'targetName', label: '操作对象', minWidth: 215 },
  { key: 'source', label: '来源', width: 110 },
])
const {
  query,
  items,
  actions,
  total,
  loading,
  error,
  detail,
  detailLoading,
  detailError,
  selectedId,
  load: read,
  open,
  close,
  invalidate,
  clear,
} = createAuditState()
const load = usePageLoad(loading, read, invalidate)
const filters = reactive({ keyword: '', action: '', traceId: '', actorId: '' })
const dates = ref<DateRange | null>(null)
const actorLabel = ref('')
function search() {
  Object.assign(query, filters, {
    keyword: filters.keyword.trim(),
    traceId: filters.traceId.trim(),
    page: 1,
    ...localInterval(dates.value),
  })
  void load()
}
function reset() {
  Object.assign(filters, { keyword: '', action: '', traceId: '', actorId: '' })
  dates.value = null
  actorLabel.value = ''
  search()
}
function byActor(row: AuditLog) {
  filters.actorId = row.actorId
  actorLabel.value = row.actorName
  search()
}
function clearActor() {
  filters.actorId = ''
  actorLabel.value = ''
  search()
}
function clearTrace() {
  filters.traceId = ''
  search()
}
function byTrace(traceId: string) {
  filters.traceId = traceId
  close()
  search()
}
function time(value: string) {
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}
watch(
  () => auth.permissions,
  () => {
    clear()
    if (auth.has('system.audit.read')) void load()
  },
)
function targetName(type: string) {
  return (
    (
      {
        administrator: '管理员',
        role: '角色',
        menu: '菜单',
        file: '文件',
        task: '任务',
        schedule: '定时任务',
        dictionary: '字典',
        setting: '系统配置',
      } as Record<string, string>
    )[type] || type
  )
}
</script>

<template>
  <PageHeader
    title="操作日志"
    description="默认查询最近 90 天，最长可查一年。超过 10,000 条请缩小筛选范围。"
  />
  <FilterForm
    class="audit-filters"
    :loading="loading"
    @search="search"
    @reset="reset"
    @collapse="filters.traceId = query.traceId"
  >
    <label
      ><span>关键词</span
      ><ElInput
        v-model="filters.keyword"
        placeholder="操作人 / 操作对象"
        aria-label="日志关键词"
        @clear="search"
        maxlength="64"
        clearable
    /></label>
    <label
      ><span>操作类型</span
      ><ElSelect
        v-model="filters.action"
        placeholder="全部操作"
        aria-label="操作类型"
        @change="search"
        clearable
        ><ElOption
          v-for="action in actions"
          :key="action.code"
          :label="action.name"
          :value="action.code" /></ElSelect
    ></label>
    <div class="date-filter">
      <span>操作日期</span>
      <DateRangeFilter
        v-model="dates"
        label="操作日期"
        placeholder="默认最近 90 天"
        :max-days="366"
        past-only
        @change="search"
      />
    </div>

    <template #advanced>
      <label class="trace-filter">
        <span>Trace ID</span>
        <ElInput
          v-model="filters.traceId"
          placeholder="输入完整 Trace ID"
          aria-label="Trace ID"
          maxlength="32"
          clearable
          @clear="search"
        />
      </label>
    </template>
    <template #active>
      <div v-if="actorLabel || query.traceId" class="applied-filters">
        <ElTag v-if="actorLabel" closable effect="plain" @close="clearActor"
          >操作人：{{ actorLabel }}</ElTag
        >
        <ElTag v-if="query.traceId" closable effect="plain" @close="clearTrace"
          >Trace ID：{{ query.traceId }}</ElTag
        >
      </div>
    </template>
  </FilterForm>
  <ErrorNotice v-if="error" :error="error" />
  <ListPanel
    :table="table"
    title="日志列表"
    :total="total"
    :loading="loading"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    @refresh="load"
    refresh-label="刷新操作日志"
    :limit="10000"
    @change="load"
  >
    <template #tools
      ><span class="audit-hint">仅记录已提交的操作</span></template
    >
    <ListTable
      :table="table"
      :data="items"
      :empty-text="loading ? '加载中…' : '暂无操作记录'"
    >
      <template #createdAt="{ row }">{{ time(row.createdAt) }}</template>
      <template #actorName="{ row }"
        ><div class="audit-person">
          <ElButton link type="primary" @click="byActor(row as AuditLog)">{{
            row.actorName
          }}</ElButton
          ><small>{{ row.actorUsername }}</small>
        </div></template
      >
      <template #targetName="{ row }"
        ><div class="role-cell">
          <strong>{{ row.targetName }}</strong
          ><small>{{ targetName(row.targetType) }} · {{ row.targetKey }}</small>
        </div></template
      >
      <template #source="{ row }"
        ><ElTag size="small" type="info" effect="plain">{{
          row.source === 'command' ? '运维命令' : '管理后台'
        }}</ElTag></template
      >
      <template #default>
        <ElTableColumn label="操作" :resizable="false" width="95" fixed="right"
          ><template #default="{ row }"
            ><ElButton link type="primary" @click="open(row.id)"
              >详情</ElButton
            ></template
          ></ElTableColumn
        >
      </template>
    </ListTable>
  </ListPanel>
  <AdminDialog
    :model-value="!!selectedId"
    title="操作详情"
    width="780px"
    @update:model-value="close"
  >
    <p v-if="detailLoading" class="muted" role="status">正在加载操作详情…</p>
    <ErrorNotice v-if="detailError" :error="detailError">
      <ElButton link type="primary" @click="open(selectedId)">重试</ElButton>
    </ErrorNotice>
    <template v-if="detail">
      <div class="audit-detail-heading">
        <h3>{{ detail.record.actionName }}</h3>
        <ElTag type="success" effect="plain">已提交</ElTag>
      </div>
      <p class="dialog-intro">
        {{ time(detail.record.createdAt) }} · 记录 #{{ detail.record.id }}
      </p>
      <ElDescriptions :column="2" border class="audit-meta">
        <ElDescriptionsItem label="操作人"
          >{{ detail.record.actorName
          }}<small
            >{{ detail.record.actorUsername }} · #{{
              detail.record.actorId
            }}</small
          ></ElDescriptionsItem
        >
        <ElDescriptionsItem label="来源">{{
          detail.record.source === 'command' ? '领域运维命令' : '管理后台'
        }}</ElDescriptionsItem>
        <ElDescriptionsItem label="操作对象" :span="2"
          >{{ detail.record.targetName
          }}<small
            >{{ detail.record.targetKey }} · #{{
              detail.record.targetId
            }}</small
          ></ElDescriptionsItem
        >
        <ElDescriptionsItem label="Trace ID" :span="2"
          ><code>{{ detail.record.traceId || '—' }}</code
          ><ElButton
            v-if="detail.record.traceId"
            link
            type="primary"
            @click="byTrace(detail.record.traceId)"
            >查看关联记录</ElButton
          ></ElDescriptionsItem
        >
      </ElDescriptions>
      <h3 class="audit-section-title">变更内容</h3>
      <ElTable
        v-if="detail.changes.length"
        :data="detail.changes"
        border
        class="audit-changes"
      >
        <ElTableColumn prop="label" label="字段" width="100" />
        <ElTableColumn label="修改前" min-width="200"
          ><template #default="{ row }"
            ><ul v-if="row.before.length" class="change-values before">
              <li v-for="(value, index) in row.before" :key="index">
                {{ value || '（空）' }}
              </li>
            </ul>
            <span v-else class="muted">—</span></template
          ></ElTableColumn
        >
        <ElTableColumn label="修改后" min-width="200"
          ><template #default="{ row }"
            ><ul v-if="row.after.length" class="change-values after">
              <li v-for="(value, index) in row.after" :key="index">
                {{ value || '（空）' }}
              </li>
            </ul>
            <span v-else class="muted">—</span></template
          ></ElTableColumn
        >
      </ElTable>
      <ElEmpty v-else description="本次提交未改变可记录字段" :image-size="70" />
      <p class="field-help">
        记录保留操作发生时的信息。密码和令牌不会写入日志。
      </p>
    </template>
    <template #footer><ElButton @click="close">关闭</ElButton></template>
  </AdminDialog>
</template>

<style scoped>
.audit-filters {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 12px;
  margin-bottom: var(--ui-gap);
}
.audit-filters label,
.audit-filters .date-filter {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1 1 165px;
  min-width: 0;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
.audit-filters .date-filter {
  flex-basis: 275px;
}

.trace-filter {
  max-width: min(400px, 100%);
}
.applied-filters {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  width: 100%;
}
.applied-filters .el-tag {
  min-width: 0;
  max-width: 100%;
  height: auto;
  padding-block: 4px;
}
.applied-filters :deep(.el-tag__content) {
  overflow-wrap: anywhere;
  white-space: normal;
  line-height: 1.4;
}
.audit-hint {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.audit-person {
  display: flex;
  align-items: start;
  flex-direction: column;
  gap: 1px;
}
.audit-person small,
.audit-meta small {
  display: block;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.audit-detail-heading {
  display: flex;
  align-items: center;
  gap: 12px;
}
.audit-detail-heading h3 {
  margin: 0;
  font-size: 17px;
}
.audit-meta {
  margin-top: 24px;
}
.audit-meta code {
  font-size: 12px;
  word-break: break-all;
  margin-right: 12px;
}
.audit-section-title {
  margin: 28px 0 14px;
  font-size: 14px;
}
.change-values {
  list-style: none;
  padding: 0;
  margin: 0;
  font-size: 12px;
  line-height: 1.8;
  word-break: break-word;
  white-space: pre-wrap;
}
.change-values.after {
  color: var(--ui-success);
}
.change-values.before {
  color: var(--el-text-color-regular);
}
@media (max-width: 700px) {
  .audit-filters label,
  .audit-filters .date-filter {
    flex-basis: 100%;
  }
  .audit-hint {
    display: none;
  }
}
</style>
