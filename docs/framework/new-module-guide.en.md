# Build a new module using the member example

[简体中文](new-module-guide.md) · **English**

## Establish data ownership first

To extend a member profile, add fields and use cases in `services/member` without creating a new RPC service. Create `services/<domain>` only for a domain with its own lifecycle and data ownership. The member domain continues to manage member identities, and the system domain continues to manage administrator permissions. Other domains must never read either database directly.

## Extend an existing domain

Suppose you want to change the member filters in the admin panel. First, review the query structures in [users.api](../../apps/admin/api/desc/member/users.api) and [member.proto](../../services/member/rpc/member.proto). Check that the API accepts each field, the use case validates it, and the repository applies it. Then update the inputs and requests on the [Members page](../../web/admin/src/features/member/users/MembersPage.vue). A filter change alone requires no new process or project setup.

For a new admin panel page, also register its permissions, menu entries, and components. Run the commands that apply to your changes.

```bash
make gen-api APP=admin       # After changing the admin HTTP contract
make gen-rpc DOMAIN=member   # After changing the member RPC contract
make gen-web                 # Update HTTP types, documentation, and the page component list
make check test build
```

Run `make migrate` if you have new SQL migrations. After deploying the new components and services, add menu entries and buttons in [Menu management](authorization.en.md#menu-management), then grant access in Role management. For container deployments, follow the [upgrade procedure](deployment.en.md#upgrade-an-existing-installation).

## Reference files

| Task | Files to consult |
| --- | --- |
| Define HTTP contracts and separate public DTOs from admin DTOs | [Member-facing contract](../../apps/app/api/desc/member/auth.api), [admin contract](../../apps/admin/api/desc/member/users.api) |
| Define RPC use cases | [member.proto](../../services/member/rpc/member.proto) |
| Implement business rules, authorization, and transactions | [Member use cases](../../services/member/internal/application/account/profile.go), [admin use cases](../../services/member/internal/application/management/service.go) |
| Implement GORM queries, locks, and pagination snapshots | [Repository](../../services/member/internal/repository/users.go) |
| Add a versioned migration | [SQL](../../services/member/migrations/00001_member_users.sql), [explicit migration command](../../services/member/cmd/member/main.go) |
| Wire dependencies and adapt calls across domains | [ServiceContext](../../services/member/rpc/internal/svc/service_context.go) |
| Map domain permissions to endpoints | [Permission constants](../../services/member/resources/catalog.go), [admin contract](../../apps/admin/api/desc/member/users.api), [member-facing contract](../../apps/app/api/desc/app.api) |
| Build an admin panel feature | [Page](../../web/admin/src/features/member/users/MembersPage.vue), [request adapter](../../web/admin/src/features/member/users/api.ts) |
| Use a dedicated client for member-facing requests | [member-client.ts](../../web/admin/src/api/member-client.ts) |
| Test concurrency, rollback on failure, and live endpoints | [Domain tests](../../services/member/internal/application/account/service_integration_test.go), [HTTP tests](../../services/member/internal/application/account/http_integration_test.go) |

## When you need a separate domain

1. Document who owns the data, which operations are allowed, how state changes, and which idempotency rules apply. Specify the identity source and data scope for both administrator and member operations. Never trust a user ID or permission supplied in the request body.
2. Create only the directories the new domain needs, such as `rpc/internal`, the domain's `internal/application|repository|model`, `migrations`, and `resources`. Keep one go.mod at the repository root. Avoid empty worker and scheduler processes or a generic CRUD base class.
3. Write the `.api` and `.proto` files first and define public and admin DTOs separately. Import the HTTP contract into the entry point's `.api` file and use each route's `@doc` to declare `permission` or `access`. Use strings for IDs and an opaque version value for revision. Keep GORM entities out of API responses.
4. Add the new domain to the default list and validation allowlist in `scripts/gen.sh`. Generate the HTTP entry point with `make gen-api`. Generate the RPC service with a command such as `make gen-rpc DOMAIN=member`, substituting the actual domain name. Fill in the initial logic, handler, and ServiceContext files. Maintain pb/client/server/routes/types through code generation.
5. Implement the application layer and repositories. For administrator operations, specify the permission key in the use case and call the system domain's CheckAccess method to obtain a trusted actor ID. In the system domain's `DomainCallers`, configure a separate credential and a precise permission prefix for the new service. Never grant it the `system.` scope. Before other domains can look up member sessions, design a public authorization contract in the member domain. The administrator CheckAccess method cannot serve this purpose.
6. Write business data and the corresponding audit or reliable job records in the same domain transaction. Follow the member domain's use of single-row locks and revision checks. If you need asynchronous execution, create `jobs/` in the domain and connect it to the [shared job registry](files-and-tasks.en.md#extending-and-testing-tasks). Limit each transaction to data owned by that domain.
7. Add a dedicated database account, an explicit migration command, startup configuration, and health checks. Update `.env.example`, the initialization script, the process configuration mapping in `scripts/env.py`, the Makefile, `scripts/dev.py`, Compose, and the Dockerfile together. Add only missing defaults to local configuration and preserve existing passwords.
8. Check the operation's fixed permission, such as `member.user.read`, in the domain use case. After deploying the `*Page.vue` component, configure the page path, component, and matching permission identifier in Menu management. Add action buttons under the page, for example one with `member.user.update_status`. Grant permissions explicitly in Role management and verify that unauthorized requests are rejected.
9. Organize frontend code under `features/<domain>/<resource>`. Depend only on shared components and utilities and generated HTTP types. Button permissions control interactions. The backend makes the final authorization decision. When copying a list implementation, keep its request sequence checks and safeguards against updates after unmount. Allow users to retry failed requests to load details or submit changes. On conflict, fetch the data again.
10. Add meaningful tests for unauthorized access, concurrency, and failure scenarios. Run `make check test build`, the relevant domain integration tests, and HTTP smoke tests. Use `make verify-gen` to confirm the new contract preserves handwritten implementations. Finish the service README, usage examples, and documentation of current limitations.

To add a field, create a migration and update the contracts, entities, use cases, and pages. Leave applied migrations unchanged. Check domain names, environment variables, ports, and service credentials individually. Never run a repository-wide string replacement in the original working directory.
