-- +goose Up
-- Bootstrap once. After installation, edit resources in the admin console.
-- Each button automatically requires its parent page.
INSERT INTO menus (id, parent_id, kind, title, path, component, permission, icon, sort, hidden, built_in)
VALUES
    (1000, 0, 'directory', '概览', '', '', '', 'DataBoard', 10, FALSE, FALSE),
    (1100, 1000, 'menu', '工作台', '/', 'dashboard/pages/DashboardPage', '', 'DataBoard', 10, FALSE, TRUE),
    (1200, 1000, 'menu', '服务状态', '/monitor', 'dashboard/pages/MonitorPage', '', 'Monitor', 20, FALSE, TRUE),
    (2000, 0, 'directory', '系统管理', '', '', '', 'User', 20, FALSE, FALSE),
    (2100, 2000, 'menu', '管理员管理', '/system/administrators', 'system/pages/AdministratorsPage', 'system.user.read', 'User', 10, FALSE, TRUE),
    (2101, 2100, 'button', '新增管理员', '', '', 'system.user.create', '', 10, FALSE, TRUE),
    (2102, 2100, 'button', '编辑与启停管理员', '', '', 'system.user.update', '', 20, FALSE, TRUE),
    (2103, 2100, 'button', '分配管理员角色', '', '', 'system.user.assign_role', '', 30, FALSE, TRUE),
    (2200, 2000, 'menu', '角色管理', '/system/roles', 'system/pages/RolesPage', 'system.role.read', 'Key', 20, FALSE, TRUE),
    (2201, 2200, 'button', '新增角色', '', '', 'system.role.create', '', 10, FALSE, TRUE),
    (2202, 2200, 'button', '编辑与启停角色', '', '', 'system.role.update', '', 20, FALSE, TRUE),
    (2203, 2200, 'button', '设置角色权限', '', '', 'system.role.grant', '', 30, FALSE, TRUE),
    (2204, 2200, 'button', '删除未使用角色', '', '', 'system.role.delete', '', 40, FALSE, TRUE),
    (2300, 2000, 'menu', '菜单管理', '/system/menus', 'system/menus/MenusPage', 'system.menu.read', 'Menu', 30, FALSE, TRUE),
    (2301, 2300, 'button', '调整菜单布局', '', '', 'system.menu.update', '', 10, FALSE, TRUE),
    (2302, 2300, 'button', '新增目录、菜单和按钮', '', '', 'system.menu.create', '', 20, FALSE, TRUE),
    (2303, 2300, 'button', '删除目录、菜单和按钮', '', '', 'system.menu.delete', '', 30, FALSE, TRUE),
    (2304, 2300, 'button', '配置路由、权限标识与启停', '', '', 'system.menu.manage', '', 40, FALSE, TRUE),
    (2400, 2000, 'menu', '操作日志', '/system/audit-logs', 'system/audit/AuditLogsPage', 'system.audit.read', 'Document', 40, FALSE, TRUE),
    (2500, 2000, 'menu', '字典管理', '/system/dictionaries', 'system/settings/DictionariesPage', 'system.dictionary.read', 'Collection', 50, FALSE, TRUE),
    (2501, 2500, 'button', '新增字典', '', '', 'system.dictionary.create', '', 10, FALSE, TRUE),
    (2502, 2500, 'button', '编辑与启停字典', '', '', 'system.dictionary.update', '', 20, FALSE, TRUE),
    (2503, 2500, 'button', '删除字典', '', '', 'system.dictionary.delete', '', 30, FALSE, TRUE),
    (2600, 2000, 'menu', '系统配置', '/system/settings', 'system/settings/SettingsPage', 'system.setting.read', 'Setting', 60, FALSE, TRUE),
    (2601, 2600, 'button', '新增系统配置', '', '', 'system.setting.create', '', 10, FALSE, TRUE),
    (2602, 2600, 'button', '编辑与启停系统配置', '', '', 'system.setting.update', '', 20, FALSE, TRUE),
    (2603, 2600, 'button', '调整会员注册和登录限额', '', '', 'system.setting.member_rate', '', 30, FALSE, TRUE),
    (2604, 2600, 'button', '调整操作日志保留期', '', '', 'system.setting.audit_retention', '', 40, FALSE, TRUE),
    (2605, 2600, 'button', '删除系统配置', '', '', 'system.setting.delete', '', 50, FALSE, TRUE),
    (2700, 2000, 'menu', '文件管理', '/system/files', 'system/files/FilesPage', 'system.file.read', 'FolderOpened', 70, FALSE, TRUE),
    (2701, 2700, 'button', '上传文件', '', '', 'system.file.upload', '', 10, FALSE, TRUE),
    (2702, 2700, 'button', '删除自己的文件', '', '', 'system.file.delete', '', 20, FALSE, TRUE),
    (2800, 2000, 'menu', '任务中心', '/system/tasks', 'system/files/TasksPage', 'system.task.read', 'Timer', 80, FALSE, TRUE),
    (2801, 2800, 'button', '导出字典 CSV', '', '', 'system.task.export', '', 10, FALSE, TRUE),
    (2802, 2800, 'button', '重试失败任务', '', '', 'system.task.retry', '', 20, FALSE, TRUE),
    (3000, 0, 'directory', '业务管理', '', '', '', 'User', 30, FALSE, FALSE),
    (3100, 3000, 'menu', '会员管理', '/member/users', 'member/users/MembersPage', 'member.user.read', 'User', 10, FALSE, TRUE),
    (3101, 3100, 'button', '启停会员', '', '', 'member.user.update_status', '', 10, FALSE, TRUE),
    (4000, 0, 'directory', '开发工具', '', '', '', 'Document', 40, FALSE, FALSE),
    (4100, 4000, 'menu', '接口文档', '/api-docs', 'api-docs/pages/ApiDocsPage', '', 'Document', 10, FALSE, TRUE),
    (4200, 4000, 'menu', '项目信息', '/about', 'about/pages/AboutPage', '', 'InfoFilled', 20, FALSE, TRUE),
    (5000, 0, 'directory', '账户', '', '', '', 'Lock', 50, FALSE, FALSE),
    (5100, 5000, 'menu', '账户安全', '/account/security', 'auth/pages/SecurityPage', '', 'Lock', 10, TRUE, TRUE);

-- Only cross-page and additional action dependencies belong here.
INSERT INTO menu_dependencies (menu_id, required_id)
VALUES
    (2103, 2200),
    (2603, 2602),
    (2604, 2602),
    (2801, 2700),
    (2801, 2500),
    (2304, 2301);
