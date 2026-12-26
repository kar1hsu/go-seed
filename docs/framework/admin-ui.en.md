# Admin panel UI guidelines

[简体中文](admin-ui.md) · **English**

Use [Administrators](../../web/admin/src/features/system/pages/AdministratorsPage.vue) as a starting point for a new list, [Operation logs](../../web/admin/src/features/system/audit/AuditLogsPage.vue) for queries with multiple filters, and [Menu management](../../web/admin/src/features/system/menus/MenusPage.vue) for tree tables.

## Stylesheets

[Theme variables](../../web/admin/src/styles/tokens.css) define colors, typography, spacing, and Element Plus variables in one place. When changing the brand color, check the hover, pressed, selected, focused, and disabled states. Put shared control styles in [controls.css](../../web/admin/src/styles/controls.css) and layouts for lists, cards, and dialogs in [panels.css](../../web/admin/src/styles/panels.css). Reserve each page's scoped styles for its own layout.

| Purpose | Variables and defaults |
| --- | --- |
| Canvas, panels, and borders | `--ui-canvas` is light blue-gray, `--ui-surface` is white, and `--ui-edge` is light gray. Panels have a 12 px corner radius. |
| Emphasis and status | `--ui-accent` sets the primary blue to `#215ce3`. `--ui-selected` gives selected items a light blue background. Use `--ui-success`, `--ui-warning`, and `--ui-danger` for success, warning, and danger states. Always include text. |
| Headings and descriptions | `--ui-title-size` is 25 px, or 21 px on narrow screens. Use 16 px for card titles, 13 px for controls, and 12 px for descriptions. |
| Controls and spacing | `--ui-control-height` is 38 px. Toolbars use `--ui-compact-height` at 32 px. Controls have an 8 px corner radius. Card padding and spacing between sections default to 18 px, or 14 px on narrow screens. |
| Tables | `--ui-table-head-height` is 42 px and `--ui-row-height` is 54 px. Allow rows to grow for multiline content. Place secondary identifiers below the name. |

## Page components

- Use [PageHeader](../../web/admin/src/components/PageHeader.vue) for the page's only title. Put the description in `description`, use the slot of the same name for dynamic descriptions, and place page actions in the default slot.
- [FilterForm](../../web/admin/src/components/FilterForm.vue) handles search on Enter and form resets. For complex queries, use `advanced` for collapsible filters and `active` to show which filters apply. Keep applied filters when collapsing the form. Reset clears both draft and applied values.
- [ListFilters](../../web/admin/src/components/ListFilters.vue) accepts draft filters. The `enabled` segmented control offers All, Enabled, and Disabled and runs the query immediately when the selection changes. Use `status` with `states` for a dropdown with multiple possible statuses. Reset the page number to 1 when handling `search` or `reset`.
- Bind `v-model:page`, `v-model:page-size`, `total`, and `loading` on [ListPanel](../../web/admin/src/components/ListPanel.vue). Put the table in the default slot and list actions in `tools`. For lists that use [usePagedList](../../web/admin/src/composables/use-paged-list.ts), call `load` on refresh and after saving. Bind the pagination `change` event to `onPageChange`. If page size needs separate handling, bind `size-change` and `current-change` in place of `change`. This avoids duplicate requests during pagination and fetches fresh data after a save. Tree tables and master-detail lists can reuse `panel`, `panel-heading`, and `panel-table` directly.
- Give [useTableSettings](../../web/admin/src/components/table-settings.ts) a stable page ID and column definitions. Mark the primary column as `required`. Pass the same `table` to `ListPanel` and [ListTable](../../web/admin/src/components/ListTable.vue). Provide cell slots by column key and put the fixed action column in the default slot. The current browser saves only display preferences for column visibility, resized column widths, and compact mode. It stores these separately for each project, admin panel path, administrator, and page. Users can restore the defaults.
- [ActionColumn](../../web/admin/src/components/ActionColumn.vue) accepts a column width, a row name, and a list of actions. Return the actions available under the current permissions. Set `disabled` or `reason` to disable an action and `danger` to mark a destructive action. At widths of 620 px or less, actions move into the More menu (“更多”). Both layouts use the same list of actions.
- Use `ElButton link` for inline actions and `RouterLink` with `action-link` for navigation. On hover, show a rounded light blue background with dark blue text. Use a light red background and dark red text for destructive actions. Keep the keyboard focus outline visible. Disabled items stay gray. State changes must preserve dimensions and avoid adding underlines.
- [StatusIndicator](../../web/admin/src/components/StatusIndicator.vue) distinguishes an item that is disabled directly from one that is inactive because its parent is disabled. Use tags with semantic colors for other business states. Roles and API checks still determine access.
- [AdminDialog](../../web/admin/src/components/AdminDialog.vue) defaults to 520 px wide. For long content, only the body scrolls. When editing, pass a serializable `draft` and set `draft-loading` while fetching details asynchronously. Clicking the backdrop keeps the editor open. Cancel, Esc, closing the dialog, and navigating to another page prompt for confirmation if there are unsaved changes. Use the browser's leave-page warning on reload or when leaving the site. Session expiration and permission checks take precedence. Use `#footer="{ close }"` and call its `close` function from the Cancel button. Bind `busy` while saving, disable the form and duplicate submissions, and close the dialog on success.
- Use [requestFailure](../../web/admin/src/components/request-failure.ts) to turn API errors into localized messages and display them with [ErrorNotice](../../web/admin/src/components/ErrorNotice.vue). Users can copy a valid Trace ID to look up logs. Never display raw response bodies or stack traces.
- Use `ElInputNumber` with controls on either side of the sort order. Decrement on the left, increment on the right, and allow direct numeric input in the middle. Each button defaults to 36 × 36 px. Allow enough width for the maximum value. On narrow screens, the sort field can occupy a separate row.
- Bind [IconPicker](../../web/admin/src/components/IconPicker.vue) to the icon name with `v-model`. Load the full Element Plus icon library the first time the picker opens or an extended icon appears, then reuse it. Users can filter by group, name, or Chinese keyword. The arrow keys move the selection, Enter selects, and Esc cancels. When there are no matches, Enter leaves the current selection unchanged. Use [menuIcon](../../web/admin/src/router/navigation.ts) to display icons by name. Import fixed icons by name directly from `@element-plus/icons-vue`.
- Menu management supports reordering among siblings only. Drag the handle or focus it and press Alt + ↑ / ↓. If there is no available sort value, edit adjacent nodes' sort values to leave a gap.
- The layout manages grouped sidebar navigation, breadcrumbs, tabs, and workspace scrolling. On page changes, sidebar expansion, or opening mobile navigation, scroll the current item into view only if it falls outside the viewport. Preserve the scroll position as users browse other groups. Give icon-only buttons a clear `aria-label`.
- On narrow screens, keep essential columns and actions visible. Move secondary information into the detail view as needed. Use [useMediaQuery](../../web/admin/src/composables/use-media-query.ts) to adapt components to the screen width, as in [Probe records](../../web/admin/src/features/dashboard/components/ProbeRecords.vue). Confine horizontal scrolling to the table when it is too wide.

## Tabs and page lifecycle

- [usePageTabs](../../web/admin/src/layouts/use-page-tabs.ts) identifies pages by menu path. Two paths bound to the same component maintain independent filters, pagination, and scroll positions. Changing query parameters or refreshing manually recreates only the target page. Closing a tab releases its instance. When the cache exceeds 10 instances, it evicts the least recently used page and keeps its tab open.
- `sessionStorage` stores tab order by project, admin panel path, and administrator ID. It records only menu paths. On restore, filter those paths again against current permissions and the component allowlist. Clear the records on logout and discard stale caches when the account or permissions change. Disable caching for the Account security page. When permissions change, recheck whether the administrator can still perform the operation in the active editor. Keep the draft if the administrator still has permission and close the dialog if access was revoked.
- [WorkspacePage](../../web/admin/src/layouts/WorkspacePage.vue) manages scrolling and loading feedback. Hovering over a sidebar item or focusing it with the keyboard preloads only the page code. Send business requests after the page mounts. Show the skeleton only if the module takes longer than 200 ms to load.
- Use `usePagedList` for paginated lists and [usePageLoad](../../web/admin/src/composables/use-page-load.ts) for standalone lists. Invalidate pending reads on departure and retry them just once on return. If a request also returns extra data, check `current()` before updating state. Use [usePagePoll](../../web/admin/src/composables/use-page-poll.ts) for polling. Pause when leaving the tab and clean up when the page is destroyed. Handle `onDeactivated` for dialogs, previews, and other temporary resources as well.

## Date ranges

Bind [DateRangeFilter](../../web/admin/src/components/DateRangeFilter.vue) to a `DateRange | null` value. Selections in the panel are drafts. Confirming emits `change`, and clearing returns `null` immediately. Cancel, Esc, or a click outside the panel preserves the previous value. The arrow keys move by one day or week, and Enter selects the date. The last 7 days and last 30 days both end yesterday. The current month includes today.

```vue
<script setup lang="ts">
import { ref } from 'vue'
import DateRangeFilter from '../../../components/DateRangeFilter.vue'
import { localInterval, type DateRange } from '../../../lib/date-range'

const dates = ref<DateRange | null>(null)
const emit = defineEmits<{ search: [query: ReturnType<typeof localInterval>] }>()
</script>

<template>
  <DateRangeFilter
    v-model="dates"
    label="Operation date"
    placeholder="Last 90 days by default"
    :max-days="366"
    past-only
    @change="emit('search', localInterval($event))"
  />
</template>
```

The model holds two `YYYY-MM-DD` strings with both endpoints inclusive. [localInterval](../../web/admin/src/lib/date-range.ts) uses the browser's local time zone to convert midnight on the first day and midnight on the day after the last day to UTC. It counts calendar days even across daylight saving time changes. When the range is cleared, the [operation log API](operation-audit.en.md) applies its default window. For APIs that accept only date strings, pass the model values directly.

## Verification

From the repository root, run `pnpm --dir web/admin test`, `pnpm --dir web/admin format:check`, and `pnpm --dir web/admin build`. Run `make browser-tools` once before running the [browser acceptance tests](release.en.md#release-checklist) with `make test-ui`. On desktop and narrow screens, check collapsed menus, overflowing tabs, search and reset, empty lists, long field values, dialog actions, and keyboard focus.
