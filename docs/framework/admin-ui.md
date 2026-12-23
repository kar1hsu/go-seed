# 管理后台界面规范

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
- [ListFilters](../../web/admin/src/components/ListFilters.vue) 接收查询草稿。`enabled` 使用全部、启用、停用分段选择，切换即查询。`status` 搭配 `states` 用于多状态下拉。处理 `search`、`reset` 时把页码重置为 1。
- [ListPanel](../../web/admin/src/components/ListPanel.vue) 绑定 `v-model:page`、`v-model:page-size`、`total` 和 `loading`。表格放默认插槽，列表操作放 `tools`。刷新监听 `refresh`。分页常用 `change`，有独立处理逻辑时改用 `size-change` 和 `current-change`，避免重复加载。树表、主从列表可以直接复用 `panel`、`panel-heading`、`panel-table`。
- [ActionColumn](../../web/admin/src/components/ActionColumn.vue) 接收列宽、行名称和操作列表。页面根据权限返回可用操作，`disabled` 或 `reason` 控制禁用，`danger` 标记危险操作。宽度不超过 620 px 时自动收进「更多」，两种布局共用同一组操作。
- 行内动作用 `ElButton link`，跳转用 `RouterLink` 搭配 `action-link`。悬停显示浅蓝圆角底和深蓝文字，危险操作使用浅红底和深红文字。保留键盘焦点框。禁用项保持灰色。状态变化不加下划线，不改变尺寸。
- [StatusIndicator](../../web/admin/src/components/StatusIndicator.vue) 区分自身停用和上级停用导致的未生效。其他业务状态使用语义色标签。授权仍由角色和接口决定。
- [AdminDialog](../../web/admin/src/components/AdminDialog.vue) 居中展示，默认宽 520 px。保存时绑定 `busy` 并禁用表单及重复提交，操作放 `footer` 插槽。编辑过程需要防止误关时，设置 `:close-on-click-modal="false"`。长内容只在正文滚动。
- 排序使用 `ElInputNumber` 的左右布局，左减右加，中间可直接输入数字。默认按钮各占 36 × 36 px，预留足够宽度显示最大值。窄屏可把排序移到单独一行。
- [IconPicker](../../web/admin/src/components/IconPicker.vue) 用 `v-model` 绑定图标名称。首次打开或首次展示扩展图标时加载完整的 Element Plus 图标库，后续复用。按名称或常用中文关键词搜索，方向键移动、回车选中、Esc 取消。按名称显示图标时复用 [menuIcon](../../web/admin/src/router/navigation.ts)。固定图标直接从 `@element-plus/icons-vue` 按名称导入。
- 左侧分组导航、面包屑、页签和工作区滚动由布局统一处理。切换页面、重新展开侧栏或打开移动导航时，仅把超出视口的当前项滚入可见区域。保留用户浏览其他分组时的滚动位置。只含图标的按钮应有明确的 `aria-label`。
- 窄屏优先保留关键列和操作入口，次要信息可以放进详情。需要根据屏宽调整组件时复用 [useMediaQuery](../../web/admin/src/composables/use-media-query.ts)，参考[检查记录](../../web/admin/src/features/dashboard/components/ProbeRecords.vue)。宽表仅在表格内横向滚动。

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

在仓库根目录执行 `pnpm --dir web/admin test`、`pnpm --dir web/admin format:check` 和 `pnpm --dir web/admin build`。用桌面和窄屏检查折叠菜单、页签溢出、查询与重置、空列表、长字段、弹窗操作区和键盘焦点。
