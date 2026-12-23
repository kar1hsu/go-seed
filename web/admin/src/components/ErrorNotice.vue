<script lang="ts">
import { computed, h } from 'vue'
import { ElMessage } from 'element-plus'
import RequestTrace from './RequestTrace.vue'
import { displayNotice, requestFailure, type Notice } from './request-failure'

export function showRequestError(cause: unknown) {
  const failure = requestFailure(cause)
  if (typeof failure === 'string') return ElMessage.error(failure)
  return ElMessage.error({
    message: h('div', [
      h('div', failure.message),
      h(RequestTrace, { traceId: failure.traceId }),
    ]),
    showClose: true,
    duration: 10000,
  })
}
</script>

<script setup lang="ts">
const props = defineProps<{ error: Notice }>()
const notice = computed(() => displayNotice(props.error))
</script>

<template>
  <div class="error-notice request-error" role="alert">
    <span>{{ typeof notice === 'string' ? notice : notice.message }}</span>
    <RequestTrace
      v-if="typeof notice !== 'string'"
      :trace-id="notice.traceId"
    />
    <slot />
  </div>
</template>

<style scoped>
.request-error {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 14px;
  line-height: 1.5;
}
</style>
