# 管理后台界面规范

**简体中文** · [English](admin-ui.en.md)

新列表可参考[管理员管理](../../web/admin/src/features/system/pages/AdministratorsPage.vue)，多条件查询参考[操作日志](../../web/admin/src/features/system/audit/AuditLogsPage.vue)，树表参考[菜单管理](../../web/admin/src/features/system/menus/MenusPage.vue)。

## 样式入口

[主题变量](../../web/admin/src/styles/tokens.css)集中定义颜色、文字、间距和 Element Plus 变量。改品牌色时同步检查悬停、按下、选中、聚焦和禁用状态。公共控件样式放在 [controls.css](../../web/admin/src/styles/controls.css)，列表、卡片和弹窗布局放在 [panels.css](../../web/admin/src/styles/panels.css)。页面只在 scoped 样式中处理特有布局。

| 用途 | 变量与默认值 |
| --- | --- |
| 画布、面板、边线 | `--ui-canvas` 浅灰蓝、`--ui-surface` 白、`--ui-edge` 浅灰，面板圆角 12 px |
| 强调与状态 | `--ui-accent` 主蓝 `#215ce3`、`--ui-selected` 浅蓝选中底色。成功、警告、危险分别用 `--ui-success`、`--ui-warning`、`--ui-danger`，始终提供文字 |
| 标题与说明 | `--ui-title-size` 25 px，窄屏 21 px。卡片标题 16 px，控件 13 px，说明 12 px |
| 控件与留白 | `--ui-control-height` 38 px，工具栏 `--ui-compact-height` 32 px，控件圆角 8 px。卡片内边距和区块间距默认 18 px，窄屏 14 px |
| 表格 | `--ui-table-head-height` 42 px，`--ui-row-height` 54 px。多行数据可撑高，次要标识放到名称下方 |

## 页面组成

- [PageHeader](../../web/admin/src/components/PageHeader.vue) 提供唯一的页面标题。说明放 `description`，动态说明用同名插槽，页面级操作放默认插槽。
- [FilterForm](../../web/admin/src/components/FilterForm.vue) 统一表单回车查询和重置。多条件查询可用 `advanced` 放折叠筛选、`active` 显示生效条件。收起时保留已应用的条件，重置时同时清空草稿和条件。
- [ListFilters](../../web/admin/src/components/ListFilters.vue) 接收查询草稿。`enabled` 使用全部、启用、停用分段选择，切换即查询。`status` 搭配 `states` 用于多状态下拉。处理 `search`、`reset` 时把页码重置为 1。
- [ListPanel](../../web/admin/src/components/ListPanel.vue) 绑定 `v-model:page`、`v-model:page-size`、`total` 和 `loading`。表格放默认插槽，列表操作放 `tools`。使用 [usePagedList](../../web/admin/src/composables/use-paged-list.ts) 的列表，刷新和保存后调用 `load`，分页的 `change` 绑定 `onPageChange`。若每页条数需单独处理，用 `size-change` 和 `current-change` 代替 `change`。这样分页不会重复请求，保存后也能获取新数据。树表、主从列表可以直接复用 `panel`、`panel-heading`、`panel-table`。
- [useTableSettings](../../web/admin/src/components/table-settings.ts) 使用稳定的页面标识和列定义，主列设 `required`。将同一个 `table` 传给 `ListPanel` 和 [ListTable](../../web/admin/src/components/ListTable.vue)，按列键提供单元格插槽，固定操作列放在默认插槽。列显隐、拖动列宽和紧凑模式按项目、后台路径、管理员和页面保存在当前浏览器，仅保存显示偏好，支持恢复默认。
- [ActionColumn](../../web/admin/src/components/ActionColumn.vue) 接收列宽、行名称和操作列表。页面根据权限返回可用操作，`disabled` 或 `reason` 控制禁用，`danger` 标记危险操作。宽度不超过 620 px 时自动收进「更多」，两种布局共用同一组操作。
- 行内动作用 `ElButton link`，跳转用 `RouterLink` 搭配 `action-link`。悬停显示浅蓝圆角底和深蓝文字，危险操作使用浅红底和深红文字。保留键盘焦点框。禁用项保持灰色。状态变化不加下划线，不改变尺寸。
- [StatusIndicator](../../web/admin/src/components/StatusIndicator.vue) 区分自身停用和上级停用导致的未生效。其他业务状态使用语义色标签。授权仍由角色和接口决定。
- [AdminDialog](../../web/admin/src/components/AdminDialog.vue) 默认宽 520 px，长内容只在正文滚动。编辑时传入可序列化的 `draft`，异步读取详情期间传 `draft-loading`。遮罩不关闭编辑框，取消、Esc、关闭或切换页面时，未保存的修改会触发确认。刷新和离开站点时使用浏览器的离开提醒。登录失效和权限拦截优先。取消按钮调用 `#footer="{ close }"` 提供的 `close`。保存时绑定 `busy` 并禁用表单和重复提交，成功后关闭。
- 接口出错用 [requestFailure](../../web/admin/src/components/request-failure.ts) 转为本地文案，交给 [ErrorNotice](../../web/admin/src/components/ErrorNotice.vue) 展示。有效的 Trace ID 可复制，便于查日志。不要直接显示响应正文或堆栈。
- 排序使用 `ElInputNumber` 的左右布局，左减右加，中间可直接输入数字。默认按钮各占 36 × 36 px，预留足够宽度显示最大值。窄屏可把排序移到单独一行。
- [IconPicker](../../web/admin/src/components/IconPicker.vue) 用 `v-model` 绑定图标名称。首次打开或首次展示扩展图标时加载完整的 Element Plus 图标库，后续复用。按分组、名称或中文关键词筛选，方向键移动、回车选中、Esc 取消，空结果时回车不改变当前选择。按名称显示图标时复用 [menuIcon](../../web/admin/src/router/navigation.ts)。固定图标直接从 `@element-plus/icons-vue` 按名称导入。
- 菜单管理仅支持同级排序，可拖动手柄或聚焦后用 Alt + ↑ / ↓ 移动。没有可用排序值时，先编辑相邻节点的排序，留出间隔。
- 左侧分组导航、面包屑、页签和工作区滚动由布局统一处理。切换页面、重新展开侧栏或打开移动导航时，仅把超出视口的当前项滚入可见区域。保留用户浏览其他分组时的滚动位置。只含图标的按钮应有明确的 `aria-label`。
- 窄屏优先保留关键列和操作入口，次要信息可以放进详情。需要根据屏宽调整组件时复用 [useMediaQuery](../../web/admin/src/composables/use-media-query.ts)，参考[检查记录](../../web/admin/src/features/dashboard/components/ProbeRecords.vue)。宽表仅在表格内横向滚动。

## 页签和页面生命周期

- [usePageTabs](../../web/admin/src/layouts/use-page-tabs.ts) 按菜单路径区分页面。同一个组件绑定到两个路径时，筛选、分页和滚动位置各自独立。变更查询参数或手动刷新只重建目标页面。关闭页签会释放对应实例，超过 10 个实例时淘汰最久未使用的页面，页签仍保留。
- 页签顺序按项目、后台路径和管理员 ID 存在 `sessionStorage`，只写入菜单路径。恢复时用当前权限和组件白名单重新过滤。退出清除记录，切换账号或权限变更时清理旧缓存。账户安全页禁用缓存。权限变化时，当前编辑弹窗需复核操作权限，仍有权限时保留草稿，失去权限时关闭。
- [WorkspacePage](../../web/admin/src/layouts/WorkspacePage.vue) 管理页面滚动和加载反馈。悬停或键盘聚焦侧栏时只预加载页面代码，业务请求放在页面挂载后。模块加载超过 200 ms 才显示骨架屏。
- 分页列表使用 `usePagedList`，独立列表可使用 [usePageLoad](../../web/admin/src/composables/use-page-load.ts)。离开时使未完成的读取失效，切回只补读一次。请求同时返回额外数据时，在写入前检查 `current()`。轮询统一使用 [usePagePoll](../../web/admin/src/composables/use-page-poll.ts)，离开页签时暂停，页面销毁时清理。弹窗、预览和其他临时资源也要处理 `onDeactivated`。

## 日期范围

[DateRangeFilter](../../web/admin/src/components/DateRangeFilter.vue) 绑定 `DateRange | null`。面板中的选择是草稿。确认后发出 `change`，清空立即传回 `null`。取消、Esc 和点面板外部保留原值。键盘方向键移动一天或一周，回车选中。近 7 天和近 30 天均截至昨天，本月包含今天。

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
    label="操作日期"
    placeholder="默认最近 90 天"
    :max-days="366"
    past-only
    @change="emit('search', localInterval($event))"
  />
</template>
```

日期模型是两个含首尾的 `YYYY-MM-DD` 字符串。[localInterval](../../web/admin/src/lib/date-range.ts) 按浏览器本地时区把首日零点和结束日次日零点转换成 UTC 时间，跨夏令时仍按自然日计算。清空后交由[操作日志接口](operation-audit.md)使用默认窗口。仅接受日期字符串的接口可直接传递模型值。

## 验证

在仓库根目录执行 `pnpm --dir web/admin test`、`pnpm --dir web/admin format:check` 和 `pnpm --dir web/admin build`。首次运行 `make browser-tools`，再用 `make test-ui` 执行[浏览器验收](release.md#发版基线)。用桌面和窄屏检查折叠菜单、页签溢出、查询与重置、空列表、长字段、弹窗操作区和键盘焦点。
