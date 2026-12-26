# Role permissions and menus

[简体中文](authorization.md) · **English**

Use Menu management (菜单管理) to maintain directories, pages, and buttons. Use Role management (角色管理) to grant access to pages and actions, and Administrator management (管理员管理) to assign roles to accounts. See the [audit log](operation-audit.en.md) for the change history.

## Initial setup and upgrades

On first deployment, the system migrations create the menu tables and seed the [initial menus and dependencies](../../services/system/migrations/00015_seed_menus.sql). Run `make bootstrap` or `make compose-bootstrap` to initialize the super administrator. For existing environments, follow the [upgrade guide](deployment.en.md#upgrade-an-existing-installation) to migrate the current layout and role grants. Rebuilding, starting services, or rerunning migrations preserves menus maintained in the admin panel.

`bootstrap` leaves existing passwords unchanged. `policy_states.bootstrapped` records the first super administrator setup so that subsequent runs cannot restore a removed role. If no super administrator is available, investigate the changes and use a controlled recovery procedure. Running bootstrap again cannot elevate an account’s privileges.

Ordinary roles receive no automatic grants for new menus or buttons. The built-in `super_admin` role always has all active permissions. You cannot rename, disable, or delete it or edit its permissions. Only an existing super administrator can grant this role to another account. You cannot disable your own account or remove or disable the last enabled super administrator. The domain command for disabling accounts follows the same rules.

## Permissions and contracts

The following permissions cover accounts, roles, and menus. For dictionaries and settings, files and tasks, and members, see [settings permissions](system-settings.en.md#endpoints-and-permissions), [files and tasks](files-and-tasks.en.md), and the [member module](member-module.en.md).

| Permission key | Page or action |
| --- | --- |
| `system.user.read` | View the administrator menu and list |
| `system.user.create` | Add an administrator |
| `system.user.update` | Edit a display name or enable or disable an account |
| `system.user.assign_role` | Assign roles. Also requires `system.role.read` |
| `system.menu.read` | View the menu tree |
| `system.menu.create` | Add a directory, menu, or button |
| `system.menu.update` | Edit names, icons, order, and visibility, or move pages between groups with the same enabled status |
| `system.menu.manage` | Edit paths, components, permission keys, and enabled status. Also requires `system.menu.update` |
| `system.menu.delete` | Delete an unreferenced custom leaf node |
| `system.role.read` | View the role menu, role list, and permission catalog |
| `system.role.create` | Add a role |
| `system.role.update` | Edit a role’s name or description, or enable or disable it |
| `system.role.grant` | Grant menu and button permissions |
| `system.role.delete` | Delete a role with no assigned accounts |

Button permissions require read access to the corresponding menu. The frontend automatically includes prerequisites, and the server rejects grants with missing dependencies. Ordinary administrators cannot grant permissions they lack, manage roles or accounts with broader permissions than their own, or change their own role assignments. The scope check includes the permissions a disabled role would confer if enabled. The `manageable` and `assignable` fields guide the UI. The server repeats the checks on save.

### Menu management

1. Open System management → Menu management (系统管理 → 菜单管理). Create a directory and enter its name, icon, and sort order. Lower values appear first. Search for icons by name or common Chinese keywords.
2. Add a menu under the directory. Choose a deployed page component and enter an internal path and a unique permission key, such as `/reports/daily` and `report.daily.read`. Omit the deployment prefix `/admin` from the internal path.
3. Add a button under the menu, for example `report.daily.export`. Buttons inherit the page’s read requirement. Leave the path and component blank. Expand a menu to view actions, or search by name, path, or permission key.
4. Select pages and actions in Role management (角色管理). After you save, the sidebar, breadcrumbs, and open tabs reflect the current account’s navigation. Role grants persist in the database, so renaming or reordering nodes preserves existing grants.

Hiding a directory or page removes its navigation entry. Authorized accounts can still access the URL directly. Disabling a node deactivates its descendants and dependent permissions but preserves existing grants. Review those grants before re-enabling it. Built-in pages and buttons cannot be deleted or rebound. The dashboard, account security page, and core nodes needed to maintain permissions cannot be disabled. Before deleting custom nodes, remove role references and dependencies, then delete child nodes first.

For a new feature, add a `*Page.vue` file under [features](../../web/admin/src/features/). Run `make gen-web` to generate the [component manifest](../../services/system/resources/components.generated.json), deploy system-rpc and the admin panel, then configure the menu in the admin panel. Reusing a built-in page still requires the original page permission. Only pages and icons in the deployed manifests are available. After updating icon dependencies, rerun `make gen-web`, deploy the [icon manifest](../../services/system/resources/icons.generated.json) with system-rpc, then update the admin panel.

In the [HTTP contract](../../apps/admin/api/desc/system/menu.api), `@doc` declares an endpoint’s required `permission` or identity requirement `access`. The generator checks routes and middleware and produces API documentation. Domain use cases check permissions for each action, and the frontend shows buttons according to current grants. Adding a button key alone does not implement an endpoint or its business logic. See the [module guide](new-module-guide.en.md) for an example.

## Management API

All management endpoints use the HTTP prefix `/admin-api/v1/system` and require an administrator Bearer token. Writes also require `X-CSRF: 1` and must comply with the same-origin policy.

| Method and path | Behavior |
| --- | --- |
| GET / POST `/menus` | Fetch the menu tree or add a node. Creation returns 201 |
| PUT `/menus/{id}` | Edit a node |
| DELETE `/menus/{id}?revision=...` | Delete a node |
| GET / POST `/administrators` | Filter and paginate administrators or add one. Creation returns 201 |
| PATCH `/administrators/{id}` | Update a display name and status |
| PUT `/administrators/{id}/roles` | Replace the assigned roles |
| GET / POST `/roles` | Filter and paginate roles or add one. Creation returns 201 |
| PATCH `/roles/{id}` | Update the name, description, and status |
| PUT `/roles/{id}/permissions` | Replace role permissions |
| DELETE `/roles/{id}?revision=...` | Delete an unused role |
| GET `/permissions` | Fetch menus, buttons, dependencies, active status, and the tree version for role grants |

Menu writes use the tree’s `revision` and return the complete updated tree. When saving role grants, send both the role’s `revision` and the permission tree’s `menuRevision`. A stale value for either field returns 409.

IDs are decimal strings. Lists default to `page=1&pageSize=20&enabled=all` with a maximum of 100 items per page. `enabled` accepts all, enabled, or disabled. Keywords may contain up to 64 characters. Updates, grants, and deletions require the list record’s `revision`. On a 409 conflict, reload before trying again. The application never overwrites someone else’s changes automatically. For DELETE requests, goctl emits formData for form tags. The generator normalizes these to OpenAPI query parameters to match how httpx actually reads them.

Usernames must be 3–32 lowercase ASCII characters long and begin with a letter. They may also contain digits, periods, underscores, and hyphens. Initial passwords must contain at least 8 characters and occupy at most 72 bytes. New accounts start with no roles. Assign roles explicitly after creation. The admin panel has no option to permanently delete administrators or reset another person’s password. Administrators can change their own password on the account security page.

## Consistency and revocation

`menus` stores nodes and permission keys. `menu_dependencies` stores additional dependencies. `role_menus` links nodes to `roles` by stable node ID, and `admin_roles` links administrators to roles. On every administrator request, a single query against the primary database verifies the account, session, and token version and reads `policy_states.version`. Each process caches roles and permissions by administrator ID in the corresponding Casbin policy snapshot and recomputes them when the version changes. The cache holds no accounts or sessions. The next request still checks for sign-out, account deactivation, or a password change. Relationships and the version come from the same repeatable-read transaction snapshot, so instances detect updates without notifications. If the primary database is unavailable or the policy fails to load, the service returns a service unavailable error and never grants access from stale cache entries.

All role and permission writes lock the policy state row first and update relationships and the version in the same transaction. This serializes concurrent changes and protects the last super administrator. Disabling an account revokes all its sessions. Re-enabling it leaves old tokens invalid. Once a revocation commits, all new authorization checks immediately reflect it. Reads already authorized can finish.

`GET /auth/me` returns `navigation` filtered for the current account, along with `permissions`, `roles`, `policyVersion`, and `superAdmin`. The frontend refreshes menus and buttons on navigation, when the window regains focus, every 30 seconds while the page is visible, and when the browser receives a notification that grants were saved. It refreshes permissions after a 403 response. The backend enforces revocations immediately regardless of the UI refresh interval. Failed writes are never replayed automatically.

Menu changes, audit entries, `menu_states.revision`, and the policy version commit in the same transaction. Changing a role’s grants advances the policy version and leaves the menu tree version unchanged.

## Verification

- `make test-rbac` uses a temporary MySQL database to test upgrades and grant preservation, menu creation, updates and deletion, grant scope, policy revocation, edit conflicts, concurrent protection of the last super administrator, and failure handling.
- `make rbac-smoke` tests filters, CSRF, identity checks, grants, and revocation against a running API. See the [verification checklist](development-guide.en.md#verification-requirements) for the test environment and the scope of data writes.
