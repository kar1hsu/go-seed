# GoSeed Mini

[简体中文](README.md) · **English**

[![CI](https://github.com/kar1hsu/go-seed/actions/workflows/ci.yaml/badge.svg?branch=mini)](https://github.com/kar1hsu/go-seed/actions/workflows/ci.yaml?query=branch%3Amini)

GoSeed is a Go starter built on go-zero. It includes separate HTTP APIs for administrators and end users, two RPC services (`system` and `member`), a background worker, and a scheduler. The backend uses GORM, MySQL, Redis, and Casbin. The admin panel uses Vue 3, TypeScript, and Element Plus.

[Quick start](#quick-start) · [Use your own Go module](#use-your-own-go-module) · [Local development](#local-development) · [Built-in features](#built-in-features) · [Documentation](#documentation) · [License](#license)

## Choose an edition

Both editions run the same six Go processes. Choose the queue and scheduling model that fits your project.

| Branch | Queue and scheduling | Environment file | Admin port |
| --- | --- | --- | --- |
| [`main`](https://github.com/kar1hsu/go-seed/blob/main/README.en.md) | RabbitMQ and `robfig/cron`. Edit schedules in the admin panel and run multiple scheduler replicas coordinated by Redis locks. | `.env` | `8088` |
| [`mini`](https://github.com/kar1hsu/go-seed/blob/mini/README.en.md) | Asynq uses the existing Redis instance. A single scheduler runs cleanup at the start of each UTC hour. | `.env.mini` | `8188` |

To run both editions on one machine, use separate checkouts and data volumes. The [deployment guide](docs/framework/deployment.en.md#run-both-editions-side-by-side) lists the default ports and project names.

## Quick start

On macOS, Linux, or WSL, install Git, Make, Python 3.10 or later, and Docker with Compose and BuildKit. Docker builds the Go services and the admin panel, so you can skip installing Go, Node.js, and pnpm on the host.

**Upgrading an existing installation?** Read the [upgrade guide](docs/framework/deployment.en.md#upgrade-an-existing-installation) first. For a new project with a custom Go module, run [`make new`](#use-your-own-go-module) before the first `make up`.

```bash
git clone --branch mini https://github.com/kar1hsu/go-seed.git goseed-mini
cd goseed-mini
make up
```

Open the [admin panel](http://127.0.0.1:8188/admin/) and sign in with `admin` and password `admin123`. MySQL listens on `127.0.0.1:14306` with the local root account `root` and password `root`. **Use these defaults only for local development.**

The first run initializes both empty databases, creates the administrator and permissions, and checks the web page, login flow, and logs. Each database gets a separate application user and a random password. GoSeed generates a Redis password when it creates `.env.mini` and preserves existing Redis settings on later runs.

To customize the first installation, run `make init` before `make up` and edit `ADMIN_WEB_PATH`, `ADMIN_BOOTSTRAP_PASSWORD`, or `MYSQL_ROOT_PASSWORD` in `.env.mini`. Changing these values later does not reset existing accounts. Run `make up` again after changing the [admin path](docs/framework/deployment.en.md#admin-panel-path).

| Task | Command |
| --- | --- |
| [Publish only the admin panel](docs/framework/deployment.en.md#publish-the-admin-panel-independently) | `make web-publish`. Use `make web-rollback` to restore the previous build. |
| Check configuration, status, and version | `make preflight`, `make status`, `make version` |
| Rebuild service images | `make compose-up`. Use `make rebuild` to include the admin panel. Either command can interrupt requests. |
| [Back up data](docs/framework/release.en.md#offline-backups) | Stop writes, run `make compose-down`, then run `make backup`. |
| Follow logs | `make logs`. [Grafana](docs/framework/observability.en.md#query-logs-and-traces-locally) is off by default. |
| Stop the stack and keep data volumes | `make compose-down` |

## Use your own Go module

In a fresh checkout, install the [pinned Go version](tools/versions.env), Make, Python 3.10 or later, curl, and unzip. GoSeed installs missing code generators in `.tools/bin`.

```bash
make new MODULE=example.com/team/shop
make up
```

`make new` updates the module path, internal imports, templates, and Protobuf `go_package` options in a temporary directory. It regenerates the API and RPC code and checks dependencies before writing the changes back. A short module name such as `MODULE=go-demo` also works.

GoSeed derives the Compose project name and admin panel title from the module on first startup. This example uses `shop-mini`. Check the startup output for the assigned ports. To run a second instance of this edition in another directory, use `make up PROJECT_NAME=shop-dev` on its first run. Existing installations keep their configuration, credentials, and volume names. See [project isolation](docs/framework/deployment.en.md#run-both-editions-side-by-side) and [admin branding](web/admin/src/app/project.ts).

## Local development

Check [tools/versions.env](tools/versions.env) for the Go toolchain and generators and [package.json](web/admin/package.json) for Node.js and pnpm. Host processes use the same API ports as their containers. If the stack is already running, stop it with `make compose-down` first.

```bash
make init tools
pnpm --dir web/admin install --frozen-lockfile
make doctor
make infra-up migrate bootstrap
make dev
```

Open the [Vite development server](http://127.0.0.1:5273/admin/). Run `make smoke` in another terminal to check the services. Press Ctrl+C to stop the development processes, then run `make infra-down` to stop the infrastructure.

Run `make check test build` before committing. Before a release, follow the [acceptance checklist](docs/framework/release.en.md#release-checklist). The [development guide](docs/framework/development-guide.en.md#verification-requirements) describes additional checks.

## Built-in features

| Area | What's included |
| --- | --- |
| [Administrator accounts](docs/framework/authentication.en.md) | Ed25519-signed JWTs, refresh token rotation, session revocation, and password changes |
| [Roles and menus](docs/framework/authorization.en.md) | A database-backed menu tree, page and button permissions, role assignments, and Casbin policies |
| [Audit logs](docs/framework/operation-audit.en.md) | Audit records in the same transaction as the change, before-and-after snapshots, and trace ID search |
| [Dictionaries and settings](docs/framework/system-settings.en.md) | Member registration and login limits, audit retention, single-select fields, JSON previews, and concurrent edit checks |
| [Files and jobs](docs/framework/files-and-tasks.en.md) | Private local or S3 storage, file previews, dictionary exports, retries, and scheduled cleanup |
| [Member example](docs/framework/member-module.en.md) | Registration and login with a username and password, profiles, separate sessions, and admin controls to find, enable, or disable accounts |

## Documentation

Start with the [framework guide](docs/framework/README.en.md), follow the [tutorial for adding a module](docs/framework/new-module-guide.en.md), or browse the [project documentation](docs/README.en.md). The [admin API](docs/openapi/admin.openapi.json) and [end-user API](docs/openapi/app.openapi.json) specifications are generated with `make gen-web`.

For optional AI-assisted development, see the [go-zero reference material](docs/framework/ai-development.en.md). You can add an `AGENTS.md` file at the repository root. You can build and test the project without these files.

## License

GoSeed is available under the [MIT License](LICENSE). The bundled goctl templates retain [their original MIT license](templates/goctl/LICENSE).
