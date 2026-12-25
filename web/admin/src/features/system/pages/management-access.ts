import { computed, ref, watch, type Ref } from 'vue'
import {
  requestFailure,
  type Notice,
} from '../../../components/request-failure'
import { useAuthStore } from '../../auth/store'

type Target = { id: string; revision: string; manageable: boolean }
type Mode = '' | 'create' | 'edit' | 'roles' | 'grant'

export function useManagementAccess(
  resource: 'user' | 'role',
  dialog: Ref<Mode>,
  selected: Ref<Target | null>,
  items: Ref<Target[]>,
  load: () => Promise<void>,
) {
  const auth = useAuthStore()
  const read = `system.${resource}.read`
  const create = `system.${resource}.create`
  const update = `system.${resource}.update`
  const refreshError = ref<Notice>('')
  const scopeWarning = ref('')
  const checking = ref(false)
  const canSubmit = computed(() => {
    if (!auth.admin || !auth.has(read) || checking.value || scopeWarning.value)
      return false
    switch (dialog.value) {
      case 'create':
        return auth.has(create)
      case 'edit':
        return !!selected.value?.manageable && auth.has(update)
      case 'roles':
        return (
          !!selected.value?.manageable &&
          auth.has('system.user.assign_role') &&
          auth.has('system.role.read') &&
          (auth.superAdmin || selected.value.id !== auth.admin.id)
        )
      case 'grant':
        return !!selected.value?.manageable && auth.has('system.role.grant')
      default:
        return false
    }
  })

  // A list reload alone cannot clear a failed access refresh.
  watch([() => auth.admin?.id, () => auth.policyVersion], () => {
    refreshError.value = ''
  })
  let refreshingFor: string | undefined
  async function refreshAccess() {
    const owner = auth.admin?.id
    if (!owner) return
    refreshingFor = owner
    refreshError.value = ''
    try {
      await auth.permissionsChanged()
    } catch (cause) {
      if (auth.admin?.id === owner)
        refreshError.value = requestFailure(
          cause,
          '更改已生效，但权限刷新失败，请重新加载页面。',
        )
    } finally {
      refreshingFor = undefined
    }
    if (auth.admin?.id === owner && auth.has(read)) await load()
  }

  let check = 0
  watch(
    dialog,
    () => {
      check++
      scopeWarning.value = ''
      checking.value = false
    },
    { flush: 'sync' },
  )
  watch(
    [
      () => auth.admin?.id,
      () => auth.permissions,
      () => auth.superAdmin,
      () => auth.policyVersion,
      () => auth.roles.join('\n'),
    ],
    async ([owner], [previous, previousPermissions]) => {
      if (
        !owner ||
        owner !== previous ||
        !auth.has(read) ||
        (dialog.value === 'create' && !auth.has(create)) ||
        (dialog.value === 'edit' && !auth.has(update)) ||
        (dialog.value === 'grant' &&
          selected.value?.manageable &&
          previousPermissions.includes('system.role.grant') &&
          !auth.has('system.role.grant')) ||
        (dialog.value === 'roles' &&
          (!auth.has('system.user.assign_role') ||
            !auth.has('system.role.read')))
      )
        dialog.value = ''
      if (!owner || !auth.has(read)) return
      // The save path always refreshes the list after /auth/me settles.
      if (!dialog.value && owner === refreshingFor) return

      // An assignment uses a separate snapshot of assignable roles or grantable
      // permissions. Keep the draft visible, but never submit that old snapshot.
      if (dialog.value === 'roles' || dialog.value === 'grant')
        scopeWarning.value = '授权范围可能已变更，请关闭后重新打开并核对权限。'
      const attempt = ++check
      checking.value = dialog.value === 'edit'
      await load()
      if (attempt !== check || !checking.value) return
      checking.value = false
      const fresh = items.value.find((row) => row.id === selected.value?.id)
      if (!fresh?.manageable || fresh.revision !== selected.value?.revision)
        scopeWarning.value = '无法确认当前记录仍可编辑，请关闭后重新加载列表。'
    },
  )
  return { canSubmit, scopeWarning, refreshError, refreshAccess }
}
