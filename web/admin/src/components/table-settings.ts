import { computed, reactive, ref, watch } from 'vue'
import { useAuthStore } from '../features/auth/store'

export type ListColumn = {
  key: string
  label: string
  width?: number
  minWidth?: number
  required?: boolean
  tooltip?: boolean
}

type Choice = {
  compact: boolean
  hidden: string[]
  widths: Partial<Record<string, number>>
}

export function preferenceKey(userId: string | undefined, name: string) {
  return userId
    ? [
        'admin:table:v1',
        import.meta.env.VITE_PROJECT_NAME,
        import.meta.env.BASE_URL,
        userId,
        name,
      ].join(':')
    : ''
}

function boundedWidth(column: ListColumn, width: number) {
  const min = Math.min(
    column.width ?? column.minWidth ?? 80,
    column.required ? 130 : 80,
  )
  return Math.min(900, Math.max(min, Math.round(width)))
}

// Only restore known presentation fields. A stale setting cannot hide the
// row identifier or create a new column when the schema changes.
export function readPreferences(columns: ListColumn[], key: string): Choice {
  const initial: Choice = { compact: false, hidden: [], widths: {} }
  if (!key) return initial
  try {
    const saved = JSON.parse(localStorage.getItem(key) || 'null')
    if (!saved) return initial
    initial.compact = saved.compact === true
    for (const column of columns) {
      if (
        !column.required &&
        Array.isArray(saved.hidden) &&
        saved.hidden.includes(column.key)
      )
        initial.hidden.push(column.key)
      const width = saved.widths?.[column.key]
      if (Number.isFinite(width) && width > 0)
        initial.widths[column.key] = boundedWidth(column, width)
    }
  } catch {
    // Private browsing, disabled storage or a malformed preference.
  }
  return initial
}

export function useTableSettings(name: string, columns: ListColumn[]) {
  const auth = useAuthStore()
  const key = computed(() => preferenceKey(auth.admin?.id, name))
  const choice = ref(readPreferences(columns, key.value))
  const revision = ref(0)
  watch(
    key,
    (newKey) => {
      choice.value = readPreferences(columns, newKey)
      revision.value++
    },
    { flush: 'sync' },
  )
  function save(reset = false) {
    if (!key.value) return
    try {
      if (reset) localStorage.removeItem(key.value)
      else localStorage.setItem(key.value, JSON.stringify(choice.value))
    } catch {
      // Changes still apply in memory if storage is unavailable.
    }
  }
  function setCompact(compact: boolean) {
    choice.value.compact = compact
    save()
  }
  function toggle(column: ListColumn) {
    if (column.required) return
    const hidden = choice.value.hidden
    if (hidden.includes(column.key))
      hidden.splice(hidden.indexOf(column.key), 1)
    else hidden.push(column.key)
    save()
  }
  function resize(
    width: number,
    _previous: number,
    target: { columnKey: string },
  ) {
    const column = columns.find((c) => c.key === target.columnKey)
    if (!column || !Number.isFinite(width)) return
    const next = boundedWidth(column, width)
    choice.value.widths[column.key] = next
    if (
      next !== width ||
      visible.value.some((c) => c.key === column.key && !c.width)
    )
      revision.value++
    save()
  }
  function reset() {
    choice.value = readPreferences(columns, '')
    // Element Plus owns its live drag widths, including formerly flexible columns.
    revision.value++
    save(true)
  }
  const visible = computed(() => {
    const result = columns
      .filter((column) => !choice.value.hidden.includes(column.key))
      .map((column) => ({
        ...column,
        width: choice.value.widths[column.key] ?? column.width,
      }))
    // Never leave a gap before the right-aligned actions when all flexible
    // columns have been hidden or manually sized.
    if (result.every((column) => column.width !== undefined)) {
      const flexible = result.find((column) => column.required)
      if (flexible) {
        flexible.minWidth = flexible.width
        flexible.width = undefined
      }
    }
    return result
  })
  return reactive({
    columns,
    choice,
    visible,
    revision,
    setCompact,
    toggle,
    resize,
    reset,
  })
}

export type TableSettings = ReturnType<typeof useTableSettings>
