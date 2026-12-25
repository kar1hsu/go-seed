import { onBeforeUnmount, onMounted, ref } from 'vue'

// Measure against the strip without the two controls, so a narrow overflow
// cannot leave the arrows stuck on after tabs are closed.
export function tabScrollState(
  width: number,
  content: number,
  offset: number,
  controls: number,
) {
  const overflow = content > width + controls + 1
  return {
    overflow,
    canLeft: overflow && offset > 1,
    canRight: overflow && offset < content - width - 1,
  }
}

export function useTabScroll() {
  const tabsElement = ref<HTMLElement>()
  const trackElement = ref<HTMLElement>()
  const overflow = ref(false)
  const canLeft = ref(false)
  const canRight = ref(false)
  let observer: ResizeObserver | undefined

  function updateScroll() {
    const nav = tabsElement.value
    if (!nav) return
    const controls =
      nav.parentElement?.querySelectorAll<HTMLElement>('.tab-arrow') || []
    const width = Array.from(controls).reduce(
      (sum, button) => sum + button.offsetWidth,
      0,
    )
    const state = tabScrollState(
      nav.clientWidth,
      nav.scrollWidth,
      nav.scrollLeft,
      width,
    )
    overflow.value = state.overflow
    canLeft.value = state.canLeft
    canRight.value = state.canRight
  }

  function behavior(): ScrollBehavior {
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches
      ? 'instant'
      : 'smooth'
  }
  function revealActive() {
    const nav = tabsElement.value
    const active = nav?.querySelector<HTMLElement>('.page-tab.active')
    if (nav && active) {
      const box = nav.getBoundingClientRect()
      const item = active.getBoundingClientRect()
      const left =
        Math.min(0, item.left - box.left) || Math.max(0, item.right - box.right)
      if (left) nav.scrollBy({ left, behavior: behavior() })
    }
    updateScroll()
  }

  function scrollTabs(direction: 1 | -1) {
    const nav = tabsElement.value
    if (!nav) return
    nav.scrollBy({
      left: direction * Math.max(100, Math.floor(nav.clientWidth * 0.75)),
      behavior: behavior(),
    })
  }

  function wheelTabs(event: WheelEvent) {
    const nav = tabsElement.value
    if (
      !nav ||
      !overflow.value ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey ||
      Math.abs(event.deltaX) >= Math.abs(event.deltaY)
    )
      return
    if (event.deltaY < 0 ? !canLeft.value : !canRight.value) return
    event.preventDefault()
    const scale =
      event.deltaMode === 1 ? 18 : event.deltaMode === 2 ? nav.clientWidth : 1
    nav.scrollLeft += event.deltaY * scale
  }

  onMounted(() => {
    observer = new ResizeObserver(revealActive)
    if (tabsElement.value) observer.observe(tabsElement.value)
    if (trackElement.value) observer.observe(trackElement.value)
    revealActive()
  })
  onBeforeUnmount(() => observer?.disconnect())
  return {
    tabsElement,
    trackElement,
    overflow,
    canLeft,
    canRight,
    scrollTabs,
    wheelTabs,
    updateScroll,
    revealActive,
  }
}
