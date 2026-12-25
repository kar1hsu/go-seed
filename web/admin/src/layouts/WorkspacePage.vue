<script setup lang="ts">
import {
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
  shallowRef,
  type Component,
} from 'vue'
import { ElButton, ElScrollbar, ElSkeleton } from 'element-plus'
import { project } from '../app/project'
import { pageLoadError } from '../router/page-error'

const props = defineProps<{ load: () => Promise<Component> }>()
const view = shallowRef<Component>()
const delayed = ref(false)
const failed = ref(false)
let active = true
let pending = false
let timer: ReturnType<typeof setTimeout> | undefined

// A slow import can finish after deactivation. Do not mount a hidden page,
// start its requests or open a global error prompt until it is selected.
async function show() {
  active = true
  if (view.value || pending) return
  failed.value = false
  pending = true
  timer = setTimeout(() => {
    delayed.value = true
  }, 200)
  try {
    const component = await props.load()
    if (active) view.value = component
  } catch (error) {
    if (active) {
      failed.value = true
      pageLoadError(error)
    }
  } finally {
    pending = false
    clearTimeout(timer)
    delayed.value = false
  }
}
function hide() {
  active = false
}
onMounted(show)
onActivated(show)
onDeactivated(hide)
onBeforeUnmount(() => {
  hide()
  clearTimeout(timer)
})
</script>

<template>
  <ElScrollbar
    class="workspace-scroll"
    wrap-class="workspace-scroll-wrap"
    view-class="workspace-content"
    :tabindex="0"
    aria-label="页面内容"
  >
    <main
      id="main-content"
      tabindex="-1"
      class="page-content"
      :aria-busy="!view && !failed"
    >
      <component v-if="view" :is="view" />
      <div v-else-if="failed" class="panel panel-body" role="alert">
        页面加载失败
        <ElButton link type="primary" @click="show">重试</ElButton>
      </div>
      <div
        v-else-if="delayed"
        class="page-placeholder"
        role="status"
        aria-label="正在加载页面"
      >
        <ElSkeleton :rows="1" />
        <div class="panel panel-body"><ElSkeleton :rows="6" /></div>
      </div>
    </main>
    <footer class="app-footer">{{ project.name }} Admin</footer>
  </ElScrollbar>
</template>
