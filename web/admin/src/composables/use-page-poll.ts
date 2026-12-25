import { onActivated, onBeforeUnmount, onDeactivated, onMounted } from 'vue'

// Async pages may mount after their parent was activated. A restored tab
// only activates, so handle both paths without scheduling two timers.
export function usePagePoll(period: number, poll: () => void) {
  let timer: ReturnType<typeof setInterval> | undefined
  function start() {
    if (timer !== undefined) return
    timer = setInterval(() => {
      if (document.visibilityState === 'visible') poll()
    }, period)
  }
  function stop() {
    clearInterval(timer)
    timer = undefined
  }
  onMounted(start)
  onActivated(start)
  onDeactivated(stop)
  onBeforeUnmount(stop)
}
