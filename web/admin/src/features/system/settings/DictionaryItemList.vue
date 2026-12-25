<script setup lang="ts">
import ErrorNotice from '../../../components/ErrorNotice.vue'
import {
  requestFailure,
  type Notice,
} from '../../../components/request-failure'
import ListTable from '../../../components/ListTable.vue'
import type { TableSettings } from '../../../components/table-settings'
import StatusIndicator from '../../../components/StatusIndicator.vue'
import { ref, watch } from 'vue'
import { usePageLoad } from '../../../composables/use-page-load'
import { ElButton } from 'element-plus'
import { settings, type Dictionary, type DictionaryItem } from './api'

const props = defineProps<{ record: Dictionary; table: TableSettings }>()
const items = ref<DictionaryItem[]>([])
const loading = ref(false)
const error = ref<Notice>('')
let sequence = 0
const load = usePageLoad(loading, read, () => {
  sequence++
  loading.value = false
})
watch(() => props.record, load)
async function read() {
  const attempt = ++sequence
  items.value = []
  error.value = ''
  loading.value = true
  try {
    const detail = await settings.dictionary(props.record.id)
    if (attempt === sequence) items.value = detail.items
  } catch (cause) {
    if (attempt === sequence) error.value = requestFailure(cause)
  } finally {
    if (attempt === sequence) loading.value = false
  }
}
</script>

<template>
  <div class="panel-table management-table" :aria-busy="loading">
    <ErrorNotice v-if="error" :error="error">
      <ElButton link type="primary" @click="load">重试</ElButton>
    </ErrorNotice>
    <ListTable
      :table="table"
      v-else
      :data="items"
      row-key="value"
      :empty-text="loading ? '正在加载字典项…' : '暂无字典项'"
    >
      <template #value="{ row }"
        ><code>{{ row.value }}</code></template
      >
      <template #enabled="{ row }">
        <StatusIndicator :enabled="row.enabled" />
      </template>
    </ListTable>
  </div>
</template>
