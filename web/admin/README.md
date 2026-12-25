# 管理后台

Vue 3、TypeScript、Vite、Pinia、Vue Router 和 Element Plus。默认使用 [Compose 网关](http://127.0.0.1:8088/admin/) 或 [Vite](http://127.0.0.1:5173/admin/) 访问，登录方式见[快速启动](../../README.md#快速启动)。只改页面时执行 `make web-publish`，按[前端发布与回滚](../../docs/framework/deployment.md#仅发布后台页面)检查结果。

`make dev`、`make build` 和 `make web-publish` 会将[完整项目名](../../docs/framework/deployment.md#命名与首次启动)作为 `VITE_PROJECT_NAME` 传给前端。自定义项目默认显示该名称并隐藏框架仓库入口。在 [project.ts](src/app/project.ts) 统一调整登录页、侧栏、浏览器标题、工作台和关于页的名称及仓库链接。版本和依赖从 [package.json](package.json) 读取。替换站点图标与 Logo 时更新 [seed.svg](public/seed.svg)。

## 页面与功能

路由相对于 `ADMIN_WEB_PATH`。默认登录页为 `/admin/login`，接口始终使用 `/admin-api/` 和 `/api/`。`make dev`、`make build` 和容器构建会读取配置。单独运行 pnpm 时可显式传入 `ADMIN_WEB_PATH=/ops/console`。

| 路由 | 页面与行为 |
| --- | --- |
| `/login` | 管理员登录、恢复站内跳转目标 |
| `/` | 工作台、RPC 连通状态、最近检查和快捷入口 |
| `/monitor` | 服务状态、Trace ID 筛选和详情 |
| `/system/administrators` | 列表、新增、编辑、启停和分配角色 |
| `/system/roles` | 角色、页面和按钮权限、授权范围 |
| `/system/menus` | 维护目录、菜单和按钮，配置路径、组件、权限标识及显示顺序 |
| `/system/audit-logs` | 操作人、日期、类型和 Trace ID 筛选，查询变更历史 |
| `/system/dictionaries` | 字典列表和字典项分栏，维护选项值、标签、顺序和状态 |
| `/system/settings` | 五种参数类型，字典单选和 JSON 格式化弹窗 |
| `/system/files` | 私有上传、图片/PDF/文本预览、下载和删除 |
| `/system/tasks` | 字典 CSV 导出、执行记录和失败重试 |
| `/system/schedules` | 五段 Cron 计划、启停、补跑策略、手动触发和最近任务 |
| `/member/users` | 会员查询、详情、最近事件、启用和停用 |
| `/api-docs` | Ping 契约、同源 curl 示例、发送探测请求和查看响应 |
| `/about` | 项目和依赖信息 |
| `/account/security` | 当前管理员改密，成功后重新登录 |
| `/forbidden` | 提示当前账号无权访问 |

工作台页签固定，新页签插在当前项右侧。可用左右箭头或滚轮移动，中键关闭，右键刷新或批量关闭。最近使用的 10 个页面可保留筛选、分页和滚动位置。需要最新数据时用「刷新当前页面」。按 F5 恢复有权访问的页签及顺序，列表重新读取。详见[页签和页面生命周期](../../docs/framework/admin-ui.md#页签和页面生命周期)。

服务状态的检查记录只存于内存，保留最近 20 条。刷新浏览器、退出或切换账号时清空。主内容区独立滚动，顶部和页签保持可见。窄屏导航、编辑和预览使用居中弹窗，长内容只滚动正文。

## 本地开发

推荐从仓库根目录执行 `make dev`，会统一加载 `.env` 中端口并启动所有进程。如需按默认端口单独启动前端，可执行以下命令。

```bash
pnpm --dir web/admin install --frozen-lockfile
pnpm --dir web/admin dev
```

在另一个终端从仓库根目录验证前端。

```bash
pnpm --dir web/admin test
pnpm --dir web/admin typecheck
pnpm --dir web/admin format:check
pnpm --dir web/admin build
```

单独启动 Vite 时需保证 admin-api 已运行。默认代理 `127.0.0.1:8081`，可通过进程环境的 `ADMIN_API_PORT` 和 `WEB_PORT` 调整。自定义部署还需传入 `ADMIN_WEB_PATH` 和 `VITE_PROJECT_NAME`。不要将整个环境文件导入前端进程。浏览器只请求同源 `/admin-api`，开发由 Vite 代理，Compose 由 Nginx 代理。

## 代码入口

| 位置 | 维护内容 |
| --- | --- |
| [router](src/router/) 与 [layouts](src/layouts/) | 页面组件白名单、菜单、页签与侧栏。新增页面见[菜单管理](../../docs/framework/authorization.md#菜单管理) |
| [IconPicker](src/components/IconPicker.vue) 与 [menuIcon](src/router/navigation.ts) | 选择与渲染 Element Plus 图标。更新图标库后运行 `make gen-web` 同步后端清单 |
| [features/auth](src/features/auth/) | [会话恢复、刷新与退出](../../docs/framework/authentication.md#浏览器行为) |
| [features/system](src/features/system/) | 管理员、角色、配置、菜单、审计、文件与任务 |
| [features/member/users](src/features/member/users/) | 后台会员查询和状态变更 |
| [lib/http.ts](src/lib/http.ts) | openapi-fetch 客户端与错误处理。普通请求超时 5 秒，刷新 15 秒，文件传输 60 秒 |
| [api/generated](src/api/generated/) | 通过 `make gen-web` 从 HTTP 契约生成的两套类型 |
| [api/member-client.ts](src/api/member-client.ts) | 独立会员客户端，不读取管理员会话 |
| [components](src/components/)、[composables](src/composables/) 与 [styles](src/styles/) | [管理端界面规范](../../docs/framework/admin-ui.md)、主题变量、共享组件、列表请求与分页逻辑 |
