<script setup lang="ts">
import { ElButton, ElPagination } from 'element-plus'
import { RefreshRight } from '@element-plus/icons-vue'
import TableOptions from './TableOptions.vue'
import type { TableSettings } from './table-settings'

defineProps<{
  title: string
  table?: TableSettings
  total: number
  loading: boolean
  refreshLabel?: string
  limit?: number
  pageSizes?: number[]
}>()
defineEmits<{ refresh: []; change: []; sizeChange: []; currentChange: [] }>()
const page = defineModel<number>('page', { required: true })
const pageSize = defineModel<number>('pageSize', { required: true })
</script>

<template>
  <section class="panel">
    <div class="panel-heading">
      <h2>
        {{ title }} <span class="count-label">{{ total }}</span>
      </h2>
      <div class="table-tools">
        <slot name="tools" />
        <TableOptions v-if="table" :table="table" />
        <ElButton
          :icon="RefreshRight"
          :loading="loading"
          :aria-label="refreshLabel || '刷新' + title"
          :title="refreshLabel || '刷新' + title"
          @click="$emit('refresh')"
        />
      </div>
    </div>
    <slot name="notice" />
    <div class="panel-table management-table" :aria-busy="loading">
      <slot />
    </div>
    <div class="table-pagination">
      <span>共 {{ total }} 条</span>
      <ElPagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :page-sizes="pageSizes || [10, 20, 50]"
        :total="limit === undefined ? total : Math.min(total, limit)"
        layout="sizes, prev, pager, next"
        @change="$emit('change')"
        @current-change="$emit('currentChange')"
        @size-change="$emit('sizeChange')"
      />
    </div>
  </section>
</template>

<style scoped>
.table-tools {
  flex-wrap: wrap;
}
</style>
