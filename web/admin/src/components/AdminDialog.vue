<script setup lang="ts">
import { ElDialog } from 'element-plus'

withDefaults(
  defineProps<{
    title: string
    width?: string
    busy?: boolean
    closeOnClickModal?: boolean
  }>(),
  { width: '520px', closeOnClickModal: true },
)
const visible = defineModel<boolean>({ required: true })
</script>

<template>
  <ElDialog
    v-model="visible"
    class="admin-dialog"
    :title="title"
    :width="width"
    align-center
    append-to-body
    destroy-on-close
    :close-on-click-modal="!busy && closeOnClickModal"
    :close-on-press-escape="!busy"
    :show-close="!busy"
  >
    <slot />
    <template v-if="$slots.footer" #footer><slot name="footer" /></template>
  </ElDialog>
</template>
