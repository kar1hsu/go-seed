// Persist menu paths only. Queries, form fields and responses stay in memory.
function key(owner: string) {
  return [
    'admin:tabs',
    import.meta.env.VITE_PROJECT_NAME,
    import.meta.env.BASE_URL,
    owner,
  ].join(':')
}

export function readTabs(owner: string): string[] {
  try {
    const saved: unknown = JSON.parse(
      sessionStorage.getItem(key(owner)) || '[]',
    )
    if (Array.isArray(saved))
      return saved.filter((path): path is string => typeof path === 'string')
  } catch {
    // Malformed data or storage disabled.
  }
  return []
}

export function saveTabs(owner: string, paths: string[]) {
  try {
    if (paths.length) sessionStorage.setItem(key(owner), JSON.stringify(paths))
    else sessionStorage.removeItem(key(owner))
  } catch {
    // The workspace also works without browser storage.
  }
}
