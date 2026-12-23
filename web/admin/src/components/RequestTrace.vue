<script setup lang="ts">
import { ref } from 'vue'
import { CopyDocument } from '@element-plus/icons-vue'
import { ElButton, ElMessage } from 'element-plus'

const props = defineProps<{ traceId: string }>()
const code = ref<HTMLElement>()

async function copy() {
  const id = props.traceId
  try {
    await navigator.clipboard.writeText(id)
    ElMessage.success('Trace ID 已复制')
  } catch {
    if (!code.value || id !== props.traceId) return
    const selection = window.getSelection()
    if (selection) {
      const range = document.createRange()
      range.selectNodeContents(code.value)
      selection.removeAllRanges()
      selection.addRange(range)
    }
    ElMessage.warning('无法写入剪贴板，请手动复制 Trace ID')
  }
}
</script>

<template>
  <span class="request-trace">
    Trace ID
    <code ref="code">{{ traceId }}</code>
    <ElButton
      link
      type="primary"
      :icon="CopyDocument"
      aria-label="复制 Trace ID"
      title="复制 Trace ID"
      @click="copy"
      >复制</ElButton
    >
  </span>
</template>

<style scoped>
.request-trace {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  color: var(--ui-muted);
  font-size: var(--ui-caption-size);
}
.request-trace code {
  min-width: 0;
  font-family: var(--ui-mono);
  word-break: break-all;
  user-select: all;
  color: var(--ui-text);
}
.request-trace .el-button {
  flex-shrink: 0;
}
</style>
