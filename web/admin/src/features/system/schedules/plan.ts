import { randomUUID } from '../../../lib/random'
import type { PresentationGroup } from '../../../router/menu-layout'
import type { schedules } from './api'

export function taskPagePath(groups: PresentationGroup[]) {
  return groups
    .flatMap((group) => group.items)
    .find((item) => item.component === 'system/files/TasksPage')?.path
}

// Keep the same idempotency key across an uncertain response. Each plan has
// its own key so that retrying one does not resubmit another.
export function createRunRequests(run: typeof schedules.run) {
  const keys = new Map<string, string>()
  return async (id: string, revision: string) => {
    const requestKey = keys.get(id) || randomUUID()
    keys.set(id, requestKey)
    const result = await run(id, { revision, requestKey })
    keys.delete(id)
    return result
  }
}

export function scheduleTime(value: string, timezone: string) {
  if (!value) return '—'
  const date = new Date(value)
  try {
    return date.toLocaleString('zh-CN', { timeZone: timezone, hour12: false })
  } catch {
    return date.toISOString()
  }
}
