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
import { ElButton } from 'element-plus'
import { settings, type Dictionary, type DictionaryItem } from './api'

const props = defineProps<{ record: Dictionary; table: TableSettings }>()
const items = ref<DictionaryItem[]>([])
const loading = ref(false)
const error = ref<Notice>('')
const retry = ref(0)

watch(
  [() => props.record, retry],
  async ([record], _, onCleanup) => {
    let current = true
    onCleanup(() => {
      current = false
    })
    items.value = []
    error.value = ''
    loading.value = true
    try {
      const detail = await settings.dictionary(record.id)
      if (current) items.value = detail.items
    } catch (cause) {
      if (current) error.value = requestFailure(cause)
    } finally {
      if (current) loading.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <div class="panel-table management-table" :aria-busy="loading">
    <ErrorNotice v-if="error" :error="error">
      <ElButton link type="primary" @click="retry++">重试</ElButton>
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
