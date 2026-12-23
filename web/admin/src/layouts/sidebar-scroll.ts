// Only move the sidebar. scrollIntoView can also move a surrounding dialog.
export function revealMenuItem(viewport: HTMLElement, item: HTMLElement) {
  const bounds = viewport.getBoundingClientRect()
  const row = item.getBoundingClientRect()
  if (!bounds.height || !row.height) return
  if (row.top < bounds.top) viewport.scrollTop += row.top - bounds.top
  else if (row.bottom > bounds.bottom)
    viewport.scrollTop += row.bottom - bounds.bottom
}
