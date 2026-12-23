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
import AdminDialog from '../../../components/AdminDialog.vue'
import ListPanel from '../../../components/ListPanel.vue'
import StatusIndicator from '../../../components/StatusIndicator.vue'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import {
  ElButton,
  ElForm,
  ElFormItem,
  ElInput,
  ElSwitch,
  ElSelect,
  ElOption,
  ElTag,
  ElMessage,
  type FormInstance,
} from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { settings, type Setting } from './api'
import {
  auditRetentionCode,
  resourceRules,
  validateSettingValue,
  shortensRetention,
} from './form'
import { formatSettingJson } from './format-json'
import DictionarySettingFields from './DictionarySettingFields.vue'
import { useList } from '../../../composables/use-list'
import ListFilters from '../../../components/ListFilters.vue'
import { useAuthStore } from '../../auth/store'
import { useActionConfirm } from '../../../composables/use-action-confirm'
const auth = useAuthStore()
const confirmAction = useActionConfirm('system.setting.read')
const table = useTableSettings('settings', [
  { key: 'name', label: '配置', minWidth: 220, required: true },
  { key: 'type', label: '类型', width: 95 },
  { key: 'value', label: '配置值', minWidth: 210, tooltip: true },
  { key: 'description', label: '说明', minWidth: 180, tooltip: true },
  { key: 'enabled', label: '状态', width: 100 },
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
} = useList(settings.settings)
const dialog = ref(false),
  selected = ref<Setting | null>(null)
const preview = ref<Setting | null>(null)
const form = reactive({
  code: '',
  name: '',
  description: '',
  enabled: true,
  type: 'text',
  dictionaryCode: '',
  value: '',
})
const formRef = ref<FormInstance>()
const saving = ref(false),
  formError = ref<Notice>('')
const canReadDictionary = computed(() => auth.has('system.dictionary.read'))
function canEdit(row: Setting) {
  return (
    auth.has('system.setting.update') &&
    auth.has(row.rule?.permission) &&
    (row.type !== 'dictionary' || canReadDictionary.value)
  )
}
const editable = computed(() =>
  selected.value
    ? canEdit(selected.value)
    : auth.has('system.setting.create') &&
      (form.type !== 'dictionary' || canReadDictionary.value),
)
const rule = computed(() => selected.value?.rule)
const dictionaryReady = ref(false)
const types = [
  { value: 'text', label: '文本' },
  { value: 'integer', label: '整数' },
  { value: 'boolean', label: '布尔值' },
  { value: 'json', label: 'JSON' },
  { value: 'dictionary', label: '字典' },
]
function typeName(type: string) {
  return types.find((item) => item.value === type)?.label || type
}
async function open(row?: Setting) {
  selected.value = row || null
  Object.assign(form, {
    code: row?.code || '',
    name: row?.name || '',
    description: row?.description || '',
    enabled: row?.enabled ?? true,
    type: row?.type || 'text',
    dictionaryCode: row?.dictionaryCode || '',
    value: row?.value || '',
  })
  formError.value = ''
  dictionaryReady.value = false
  dialog.value = true
  await nextTick()
  formRef.value?.clearValidate()
}
function changeType() {
  dictionaryReady.value = false
  form.dictionaryCode = ''
  form.value =
    { text: '', integer: '0', boolean: 'false', json: '{}' }[form.type] || ''
  formError.value = ''
}
async function save() {
  if (
    saving.value ||
    !editable.value ||
    !(await formRef.value?.validate().catch(() => false))
  )
    return
  if (form.type === 'dictionary' && !dictionaryReady.value) {
    formError.value = '请选择启用的字典和字典项'
    return
  }
  formError.value = validateSettingValue(form.type, form.value, rule.value)
  if (formError.value) return
  saving.value = true
  try {
    const body = {
      name: form.name.trim(),
      description: form.description.trim(),
      enabled: form.enabled,
      value: form.value,
      ...(form.type === 'dictionary'
        ? { dictionaryCode: form.dictionaryCode }
        : {}),
    }
    if (selected.value && shortensRetention(selected.value, body.value)) {
      const target = selected.value
      const confirmed = await confirmAction({
        permission: 'system.setting.update',
        message: `下次清理任务将删除超过 ${body.value} 天的操作日志，删除后无法恢复。确定缩短保留期吗？`,
        title: '缩短操作日志保留期',
        type: 'warning',
        confirmButtonText: '确认保存',
        valid: () =>
          dialog.value && editable.value && selected.value === target,
      })
      if (!confirmed) return
    }
    if (selected.value)
      await settings.updateSetting(selected.value.id, {
        ...body,
        revision: selected.value.revision,
      })
    else
      await settings.createSetting({
        ...body,
        code: form.code,
        type: form.type,
      })
    dialog.value = false
    ElMessage.success('配置已保存')
    await load()
  } catch (cause) {
    formError.value = requestFailure(cause)
  } finally {
    saving.value = false
  }
}
async function remove(row: Setting) {
  const confirmed = await confirmAction({
    permission: 'system.setting.delete',
    message: `确定删除配置“${row.name}”？此操作无法撤销。`,
    title: '删除系统配置',
    type: 'warning',
    confirmButtonText: '删除',
  })
  if (!confirmed) return
  try {
    await settings.deleteSetting(row.id, row.revision)
    ElMessage.success('配置已删除')
  } catch (cause) {
    showRequestError(cause)
  }
  await load()
}
watch(
  () => auth.permissions,
  () => {
    if (!auth.has('system.setting.read')) preview.value = null
    if (!auth.has('system.setting.read') || !editable.value)
      dialog.value = false
  },
)

function rowActions(row: Setting) {
  const actions: RowAction[] = [
    { title: canEdit(row) ? '编辑' : '查看', run: () => open(row) },
  ]
  if (!row.rule && auth.has('system.setting.delete'))
    actions.push({
      title: '删除',
      danger: true,
      reason: row.enabled ? '请先停用配置' : undefined,
      run: () => remove(row),
    })
  return actions
}
</script>
<template>
  <PageHeader
    title="系统配置"
    description="管理内置配置和业务参数。密码、令牌及连接密钥请使用部署环境配置。"
  />
  <ListFilters
    :filters="filters"
    placeholder="配置名称 / 配置键"
    :loading="loading"
    @search="search"
    @reset="reset"
  />
  <ErrorNotice v-if="error" :error="error" />
  <ListPanel
    :table="table"
    title="配置列表"
    :total="total"
    :loading="loading"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    @refresh="load"
    @change="onPageChange"
  >
    <template #tools
      ><ElButton
        v-if="auth.has('system.setting.create')"
        type="primary"
        :icon="Plus"
        @click="open()"
        >新增配置</ElButton
      ></template
    >
    <ListTable
      :table="table"
      :data="items"
      :empty-text="loading ? '加载中…' : '暂无配置，可新增普通业务参数'"
    >
      <template #name="{ row }"
        ><div class="role-cell">
          <strong
            >{{ row.name }}
            <ElTag v-if="row.rule" type="info" effect="plain" size="small"
              >内置</ElTag
            ></strong
          >
          <small>{{ row.code }}</small>
        </div></template
      >
      <template #type="{ row }"
        ><ElTag type="info" effect="plain" size="small">{{
          typeName(row.type)
        }}</ElTag></template
      >
      <template #value="{ row }">
        <ElButton
          v-if="row.type === 'json'"
          link
          type="primary"
          @click="preview = row as Setting"
          >查看 JSON</ElButton
        >
        <div v-else-if="row.type === 'dictionary'" class="role-cell">
          <strong>{{ row.valueLabel || row.value }}</strong>
          <small
            >{{ row.dictionaryName || row.dictionaryCode
            }}<template v-if="row.valueLabel">
              · {{ row.value }}</template
            ></small
          >
        </div>
        <span v-else-if="row.rule && row.code === auditRetentionCode">{{
          row.value === '0' ? '永久保留' : `${row.value} 天`
        }}</span>
        <span v-else-if="row.rule">{{ row.value }} 次 / 分钟 / IP</span>
        <span v-else>{{ row.value }}</span>
      </template>
      <template #enabled="{ row }"
        ><StatusIndicator :enabled="row.enabled"
      /></template>
      <template #default>
        <ActionColumn
          :width="140"
          :label="(row) => row.name"
          :actions="rowActions"
        />
      </template>
    </ListTable>
  </ListPanel>
  <AdminDialog
    :model-value="!!preview"
    :title="preview ? `${preview.name} · JSON 配置值` : 'JSON 配置值'"
    width="600px"
    @close="preview = null"
  >
    <pre v-if="preview" class="code-block json-preview" tabindex="0">{{
      formatSettingJson(preview.value)
    }}</pre>
    <template #footer>
      <ElButton @click="preview = null">关闭</ElButton>
    </template>
  </AdminDialog>
  <AdminDialog
    :model-value="dialog"
    :title="
      rule
        ? form.name
        : selected
          ? editable
            ? '编辑配置'
            : '查看配置'
          : '新增配置'
    "
    width="560px"
    :draft="editable ? form : undefined"
    :busy="saving"
    @update:model-value="dialog = false"
  >
    <p v-if="rule" class="dialog-intro">{{ form.description }}</p>
    <p v-else class="dialog-intro">
      配置键和值类型创建后不可修改，变更会记录到操作日志。
    </p>
    <ErrorNotice v-if="formError" :error="formError" />
    <ElForm
      ref="formRef"
      :model="form"
      :rules="resourceRules"
      label-position="top"
      :disabled="saving || !editable"
      @submit.prevent="save"
    >
      <ElFormItem label="配置键" prop="code"
        ><ElInput
          v-model="form.code"
          :disabled="!!selected"
          maxlength="64"
          placeholder="例如 site_title"
      /></ElFormItem>
      <ElFormItem v-if="!rule" label="配置名称" prop="name"
        ><ElInput v-model="form.name" maxlength="64"
      /></ElFormItem>
      <ElFormItem v-if="!rule" label="值类型"
        ><ElSelect
          v-model="form.type"
          :disabled="!!selected"
          aria-label="值类型"
          @change="changeType"
          ><ElOption
            v-for="type in types"
            :key="type.value"
            :value="type.value"
            :disabled="type.value === 'dictionary' && !canReadDictionary"
            :label="type.label" /></ElSelect
      ></ElFormItem>
      <DictionarySettingFields
        v-if="form.type === 'dictionary' && editable"
        v-model:code="form.dictionaryCode"
        v-model:value="form.value"
        @ready="dictionaryReady = $event"
        @change="formError = ''"
      />
      <template v-else-if="form.type === 'dictionary'">
        <ElFormItem label="关联字典">{{
          selected?.dictionaryName || form.dictionaryCode
        }}</ElFormItem>
        <ElFormItem label="配置值">
          {{
            selected?.valueLabel
              ? `${selected.valueLabel}（${form.value}）`
              : form.value
          }}
        </ElFormItem>
      </template>
      <ElFormItem v-else label="配置值" required>
        <ElSwitch
          v-if="form.type === 'boolean'"
          v-model="form.value"
          active-value="true"
          inactive-value="false"
          active-text="true"
          inactive-text="false"
          aria-label="配置值"
        />
        <ElInput
          v-else
          v-model="form.value"
          :type="form.type === 'integer' ? 'text' : 'textarea'"
          :inputmode="form.type === 'integer' ? 'numeric' : 'text'"
          :rows="form.type === 'json' ? 8 : 4"
          maxlength="4096"
          aria-label="配置值"
          :placeholder="
            rule
              ? `${rule.min}–${rule.max}`
              : form.type === 'json'
                ? '请输入有效的 JSON'
                : form.type === 'integer'
                  ? '请输入整数，例如 100'
                  : '请输入文本'
          "
          :class="{ 'code-value': form.type === 'json' }"
        />
        <div v-if="rule" class="field-hint">
          请输入 {{ rule.min }}–{{ rule.max }} 的整数。
          {{
            form.code === auditRetentionCode
              ? '保存后从下次清理任务开始执行。'
              : '保存后从下一次请求生效，当前计数保留。'
          }}
        </div>
        <div v-else class="field-hint">
          最多 4096 字节。文本允许为空，整数支持完整的 64 位范围。
        </div>
      </ElFormItem>
      <ElFormItem v-if="!rule" label="说明" prop="description"
        ><ElInput
          v-model="form.description"
          type="textarea"
          :rows="2"
          maxlength="256"
      /></ElFormItem>
      <ElFormItem v-if="!rule" label="状态"
        ><ElSwitch
          v-model="form.enabled"
          active-text="启用"
          inactive-text="停用"
      /></ElFormItem>
    </ElForm>
    <template #footer="{ close }"
      ><ElButton :disabled="saving" @click="close">{{
        editable ? '取消' : '关闭'
      }}</ElButton
      ><ElButton v-if="editable" type="primary" :loading="saving" @click="save"
        >保存配置</ElButton
      ></template
    >
  </AdminDialog>
</template>
<style scoped>
.json-preview {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
