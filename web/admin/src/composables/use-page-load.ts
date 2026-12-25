import {
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  type Ref,
} from 'vue'

// Completed reads stay cached. Coalesce an interrupted read and any reloads
// requested offscreen (e.g. by a save) into a single read on return.
export function usePageLoad(
  loading: Ref<boolean>,
  read: () => Promise<void>,
  invalidate: () => void,
) {
  let active = true
  let pending = false
  function load() {
    if (active) return read()
    pending = true
    return Promise.resolve()
  }
  onMounted(load)
  onDeactivated(() => {
    active = false
    if (loading.value) {
      pending = true
      invalidate()
    }
  })
  onActivated(() => {
    active = true
    if (pending) {
      pending = false
      void load()
    }
  })
  onBeforeUnmount(() => {
    active = false
    invalidate()
  })
  return load
}
