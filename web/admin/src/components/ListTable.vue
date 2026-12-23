<script setup lang="ts" generic="T extends object">
import { ElTable, ElTableColumn } from 'element-plus'
import type { TableSettings } from './table-settings'

defineProps<{
  table: TableSettings
  data: T[]
  rowKey?: string
  emptyText: string
}>()
</script>

<template>
  <ElTable
    :key="table.revision"
    class="user-table"
    :class="{ 'is-compact': table.choice.compact }"
    border
    :row-key="rowKey || 'id'"
    :data="data"
    :empty-text="emptyText"
    @header-dragend="table.resize"
  >
    <ElTableColumn
      v-for="column in table.visible"
      :key="column.key"
      :column-key="column.key"
      :label="column.label"
      :prop="column.key"
      :width="column.width"
      :min-width="column.minWidth"
      :show-overflow-tooltip="column.tooltip"
    >
      <template #default="{ row, $index }">
        <!-- Element Plus probes the slot with an empty row when registering a column. -->
        <slot v-if="$index >= 0" :name="column.key" :row="row">{{
          row[column.key]
        }}</slot>
      </template>
    </ElTableColumn>
    <slot />
  </ElTable>
</template>

<style scoped>
/* Element Plus exposes drag handles in border mode. Preserve the existing
   open rows and mark only draggable header edges. */
.user-table.el-table--border::before,
.user-table.el-table--border::after,
.user-table.el-table--border :deep(.el-table__inner-wrapper::after),
.user-table.el-table--border :deep(.el-table__inner-wrapper::before) {
  display: none;
}
.user-table.el-table--border :deep(.el-table__cell) {
  border-right: 0;
}
.user-table :deep(th.el-table__cell:not(.el-table-fixed-column--right)::after) {
  content: '';
  position: absolute;
  right: 0;
  top: 30%;
  height: 40%;
  width: 2px;
  background: var(--ui-edge);
  border-radius: 2px;
}
.user-table :deep(th.el-table__cell:hover::after) {
  background: var(--ui-accent-edge);
}
.user-table.is-compact {
  --ui-table-head-height: 34px;
  --ui-row-height: 38px;
}
.user-table.is-compact :deep(.el-table__cell) {
  padding-block: 3px;
}
</style>
