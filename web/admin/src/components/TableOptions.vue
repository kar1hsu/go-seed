<script setup lang="ts">
import { useId } from 'vue'
import { ElButton, ElCheckbox, ElPopover } from 'element-plus'
import { Setting } from '@element-plus/icons-vue'
import type { TableSettings } from './table-settings'

defineProps<{ table: TableSettings }>()
const densityGroup = useId()
</script>

<template>
  <ElPopover
    trigger="click"
    placement="bottom-end"
    role="dialog"
    aria-label="表格设置"
    width="min(248px, calc(100vw - 24px))"
    :show-arrow="false"
    :persistent="false"
    :offset="7"
  >
    <template #reference>
      <ElButton :icon="Setting" aria-label="表格设置" title="表格设置" />
    </template>
    <div class="table-options">
      <div class="options-title">
        <strong>表格设置</strong>
        <ElButton link type="primary" @click="table.reset">恢复默认</ElButton>
      </div>
      <div class="density">
        行密度
        <div class="filter-options" role="radiogroup" aria-label="行密度">
          <label v-for="compact in [false, true]" :key="Number(compact)">
            <input
              class="visually-hidden"
              type="radio"
              :name="densityGroup"
              :checked="compact === table.choice.compact"
              @change="table.setCompact(compact)"
            />
            <span>{{ compact ? '紧凑' : '标准' }}</span>
          </label>
        </div>
      </div>
      <div class="options-columns" role="group" aria-label="显示列">
        <span>显示列</span>
        <ElCheckbox
          v-for="column in table.columns"
          :key="column.key"
          :model-value="!table.choice.hidden.includes(column.key)"
          :disabled="column.required"
          @change="table.toggle(column)"
          >{{ column.label }}</ElCheckbox
        >
      </div>
      <small>拖动表头分隔线可调整列宽</small>
    </div>
  </ElPopover>
</template>

<style scoped>
.table-options {
  max-height: min(420px, 65dvh);
  overflow: auto;
  overscroll-behavior: contain;
  padding: 0 4px;
  font-size: var(--ui-control-size);
  color: var(--ui-text);
}
.options-title,
.density {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.options-title strong {
  color: var(--ui-ink);
  font-size: var(--ui-body-size);
}
.density {
  padding: 10px 0 14px;
  border-bottom: 1px solid var(--ui-line);
}
.filter-options span {
  padding-inline: 14px;
  line-height: 28px;
}
.options-columns {
  display: grid;
  padding-block: 12px 6px;
}
.options-columns > span {
  margin-bottom: 4px;
}
.options-columns .el-checkbox {
  margin: 0;
}
.table-options small {
  font-size: var(--ui-caption-size);
  color: var(--ui-muted);
}
</style>
