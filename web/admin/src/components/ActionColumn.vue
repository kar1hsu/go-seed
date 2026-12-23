<script lang="ts">
export type RowAction = {
  title: string
  run: () => void
  danger?: boolean
  disabled?: boolean
  reason?: string
  loading?: boolean
}
</script>
<script setup lang="ts" generic="T">
import { useMediaQuery } from '../composables/use-media-query'
import {
  ElButton,
  ElDropdown,
  ElDropdownItem,
  ElDropdownMenu,
  ElTableColumn,
} from 'element-plus'
import { MoreFilled } from '@element-plus/icons-vue'

defineProps<{
  width: number
  label: (row: T) => string
  actions: (row: T) => RowAction[]
  busy?: boolean
}>()

const compact = useMediaQuery('(max-width: 620px)')
</script>
<template>
  <ElTableColumn
    label="操作"
    fixed="right"
    :resizable="false"
    :width="compact ? 64 : width"
  >
    <template #default="{ row }">
      <ElDropdown
        v-if="compact && actions(row).length"
        trigger="click"
        :disabled="busy"
      >
        <button
          class="icon-button"
          type="button"
          :aria-label="label(row) + '操作'"
          title="更多操作"
          :disabled="busy"
        >
          <MoreFilled class="icon" />
        </button>
        <template #dropdown>
          <ElDropdownMenu>
            <ElDropdownItem
              v-for="action in actions(row)"
              :key="action.title"
              :class="{ 'danger-action': action.danger }"
              :title="action.reason"
              :disabled="
                busy || action.loading || action.disabled || !!action.reason
              "
              @click="action.run"
            >
              {{ action.title }}
            </ElDropdownItem>
          </ElDropdownMenu>
        </template>
      </ElDropdown>
      <template v-else-if="!compact">
        <ElButton
          v-for="action in actions(row)"
          :key="action.title"
          link
          :type="action.danger ? 'danger' : 'primary'"
          :title="action.reason"
          :loading="action.loading"
          :disabled="busy || action.disabled || !!action.reason"
          @click="action.run"
          >{{ action.title }}</ElButton
        >
      </template>
    </template>
  </ElTableColumn>
</template>
