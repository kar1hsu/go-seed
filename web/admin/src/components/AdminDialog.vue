<script setup lang="ts">
import { computed, h, inject, onDeactivated, ref, watch } from 'vue'
import { routerKey } from 'vue-router'
import { ElDialog, ElMessageBox } from 'element-plus'
import { tabEditors } from '../layouts/tabs'

const props = withDefaults(
  defineProps<{
    title: string
    width?: string
    busy?: boolean
    closeOnClickModal?: boolean
    draft?: object
    draftLoading?: boolean
  }>(),
  { width: '520px', closeOnClickModal: true },
)
const visible = defineModel<boolean>({ required: true })
const router = inject(routerKey, null)
const editors = inject(tabEditors, null)
const editor = Symbol()
const confirming = ref(false)
const snapshot = ref<string>()
const dirty = computed(
  () =>
    snapshot.value !== undefined &&
    snapshot.value !== JSON.stringify(props.draft),
)
let pending: Promise<boolean> | undefined
let dismiss: (() => void) | undefined
// Only retain an in-memory baseline while the edit dialog is open. Async
// detail loads become the starting value, never an edit made by the user.
watch(
  [visible, () => props.draftLoading, () => !!props.draft],
  ([open, loading], _, cleanup) => {
    if (open && props.draft) editors?.add(editor)
    snapshot.value = open && !loading ? JSON.stringify(props.draft) : undefined
    cleanup(() => {
      editors?.delete(editor)
      // Only dismiss our own prompt, including on logout and forced redirects.
      dismiss?.()
      dismiss = undefined
      pending = undefined
      confirming.value = false
    })
  },
  { immediate: true },
)

function confirmDiscard() {
  if (props.busy) return false
  if (!dirty.value) return true
  if (pending) return pending
  confirming.value = true
  const decision: Promise<boolean> = ElMessageBox.confirm(
    ({ cancel }) => {
      dismiss = cancel
      return h('span', '关闭后将丢失本次修改。')
    },
    '放弃未保存的修改？',
    {
      type: 'warning',
      confirmButtonText: '放弃修改',
      cancelButtonText: '继续编辑',
      closeOnClickModal: false,
      closeOnHashChange: false,
      autofocus: false,
    },
  )
    .then(
      () => pending === decision && !props.busy,
      () => false,
    )
    .finally(() => {
      if (pending === decision) {
        dismiss = undefined
        pending = undefined
        confirming.value = false
      }
    })
  pending = decision
  return decision
}

async function requestClose() {
  if (!visible.value || confirming.value || props.busy) return
  if (!dirty.value || (await confirmDiscard())) visible.value = false
}

function beforeUnload(event: BeforeUnloadEvent) {
  event.preventDefault()
  event.returnValue = true
}

// Only close once navigation actually succeeds. A cancelled guard keeps the
// editor intact. Teleported content must not follow a cached page offscreen.
onDeactivated(() => {
  if (visible.value) visible.value = false
})

watch(dirty, (edited, _, cleanup) => {
  if (!edited || typeof window === 'undefined') return
  window.addEventListener('beforeunload', beforeUnload)
  // All pages share one workspace route. Run after authentication and keep the
  // draft mounted until the router actually commits the navigation.
  let active = true
  const remove = router?.beforeResolve(async (to, from) => {
    if (to.name === 'login' || to.name === 'forbidden') return true
    if (
      to.path === from.path &&
      JSON.stringify(to.query) === JSON.stringify(from.query)
    )
      return true
    const leave = await confirmDiscard()
    // Each pending back gesture must be undone when the user stays. Do not
    // restore history after a forced redirect has already removed the dialog.
    return !active || leave
  })
  cleanup(() => {
    active = false
    remove?.()
    window.removeEventListener('beforeunload', beforeUnload)
  })
})
</script>

<template>
  <ElDialog
    v-model="visible"
    class="admin-dialog"
    modal-class="admin-dialog-layer"
    :title="title"
    :width="width"
    align-center
    append-to-body
    destroy-on-close
    :before-close="requestClose"
    :close-on-click-modal="!draft && !busy && closeOnClickModal"
    :close-on-press-escape="!busy && !confirming"
    :show-close="!busy"
  >
    <slot />
    <template v-if="$slots.footer" #footer
      ><slot name="footer" :close="requestClose"
    /></template>
  </ElDialog>
</template>
