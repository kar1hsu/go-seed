SHELL := /bin/bash
export PATH := $(CURDIR)/.tools/bin:$(PATH)
# Project identity is data, never a Make expression or a shell command.
override PROJECT_NAME := $(value PROJECT_NAME)
export PROJECT_NAME
override COMPOSE := python3 scripts/compose.py

.PHONY: help up tools doctor infra-start infra-up infra-down dev build-go build check test gen gen-api gen-rpc gen-web verify-gen smoke compose-up compose-down
help:
	@printf '%s\n' \
	  '本地启动     make up                     首次初始化或保留数据启动' \
	  '部署检查     make preflight              只读预检，另有 status、version' \
	  '服务更新     make compose-up             重建服务镜像，含页面用 rebuild' \
	  '页面发布     make web-publish            退回上一版用 web-rollback' \
	  '日志与停止   make logs                   compose-down 停止并保留命名卷' \
	  '数据备份     make backup                 先停写并执行 compose-down' \
	  '数据校验     make verify-backup BACKUP=<备份目录>' \
	  '数据恢复     make restore BACKUP=<备份目录> CONFIRM=<完整项目名>' \
	  '数据回切     make restore-rollback CONFIRM=<完整项目名>' \
	  '本地验收     make acceptance             先装 browser-tools，见 docs/framework/release.md' \
	  '' \
	  '项目         new MODULE=...  init tools doctor' \
	  '联调         infra-start infra-up infra-down migrate bootstrap dev' \
	  '旧版联调     adopt-infra CONFIRM=<完整项目名>  仅登记旧版基础设施卷' \
	  '开发         gen gen-api gen-rpc gen-web verify-gen check test build build-go' \
	  '集成         test-auth test-rbac test-member test-storage test-runtime test-task-recovery' \
	  '运行检查     smoke logs-smoke auth-smoke rbac-smoke member-smoke' \
	  '专项验收     browser-tools test-ui test-deployment test-observability' \
	  '容器维护     compose-migrate compose-bootstrap' \
	  '可观测性     observability-up observability-down observability-smoke'

tools:
	bash scripts/install-tools.sh
doctor:
	bash scripts/doctor.sh
infra-start:
	$(COMPOSE) up -d --wait mysql redis rabbitmq
infra-up: infra-start
	python3 scripts/provision-member.py
infra-down:
	$(COMPOSE) stop mysql redis rabbitmq
build-go:
	mkdir -p bin
	go build -o bin/admin-api ./apps/admin/api
	go build -o bin/app-api ./apps/app/api
	go build -o bin/system-rpc ./services/system/rpc
	go build -o bin/member-rpc ./services/member/rpc
	go build -o bin/system-worker ./services/system/worker
	go build -o bin/system-scheduler ./services/system/scheduler
	go build -o bin/probe ./cmd/probe
dev: build-go
	python3 scripts/dev.py
build: build-go
	python3 scripts/web.py --build-local
check:
	node web/admin/scripts/resources.mjs --check
	python3 scripts/check.py
	go vet ./...
	pnpm --dir web/admin typecheck
	pnpm --dir web/admin format:check
	$(MAKE) verify-gen
test:
	python3 -m unittest discover -s scripts/tests
	go test ./...
	pnpm --dir web/admin test
gen:
	bash scripts/gen.sh all
gen-api:
	APP="$(APP)" bash scripts/gen.sh api
gen-rpc:
	DOMAIN="$(DOMAIN)" bash scripts/gen.sh rpc
gen-web:
	bash scripts/gen.sh web
verify-gen:
	python3 scripts/verify-gen.py
smoke:
	python3 scripts/smoke.py
# A stale exported variable must never authorize a restore or identity change.
# Use the literal argument without interpreting Make expressions in user input.
override explicit_arg = $(if $(findstring command line,$(origin $(1))),$(value $(1)))
override CONFIRM_DATA_CHANGE := $(call explicit_arg,CONFIRM_DATA_CHANGE)
unexport CONFIRM_DATA_CHANGE
up: export CONFIRM_DATA_CHANGE := $(value CONFIRM_DATA_CHANGE)
up:
	python3 -u scripts/up.py
rebuild:
	python3 -u scripts/up.py --build --publish-web
compose-up:
	python3 -u scripts/up.py --build
compose-down:
	$(COMPOSE) --profile '*' down

.PHONY: rebuild preflight status backup verify-backup restore restore-rollback
.PHONY: adopt-infra
adopt-infra:
	python3 -u scripts/ops.py adopt-infra
preflight status:
	python3 -u scripts/ops.py $@
override BACKUP := $(value BACKUP)
override CONFIRM := $(call explicit_arg,CONFIRM)
override WITHOUT_ROLLBACK := $(call explicit_arg,WITHOUT_ROLLBACK)
export BACKUP CONFIRM WITHOUT_ROLLBACK
backup verify-backup restore restore-rollback:
	python3 -u scripts/backup.py $@

.PHONY: version browser-tools test-ui test-deployment acceptance
version:
	python3 scripts/ops.py version
browser-tools:
	@source tools/versions.env && npm install --prefix .tools/browser --no-save --package-lock=false --ignore-scripts --no-audit --no-fund "playwright@$$PLAYWRIGHT_VERSION"
	PLAYWRIGHT_BROWSERS_PATH="$(CURDIR)/.tools/browser/browsers" .tools/browser/node_modules/.bin/playwright install --only-shell chromium
test-ui:
	python3 scripts/web.py --build-local
	node web/admin/scripts/browser-smoke.mjs
test-deployment:
	python3 -u scripts/test-deployment.py
acceptance:
	$(MAKE) -j1 version check test build
	node web/admin/scripts/browser-smoke.mjs
	python3 -u scripts/test-deployment.py --integration

.PHONY: web-publish web-rollback
web-publish:
	python3 scripts/web.py
web-rollback:
	python3 scripts/web.py --rollback

.PHONY: new logs logs-smoke
# Keep user input as data even for values containing make expansion syntax.
ifneq ($(filter new,$(MAKECMDGOALS)),)
override MODULE := $(value MODULE)
export MODULE
endif
new:
	python3 scripts/new.py
logs:
	@shopt -s nullglob; files=(logs/*/{access,error}.log logs/*/*/{access,error}.log); \
	  if (( $${#files[@]} == 0 )); then echo "No logs yet. Start services with make up."; exit 1; fi; \
	  exec tail -n 10 -F "$${files[@]}"
logs-smoke:
	python3 scripts/logs-smoke.py

.PHONY: init migrate bootstrap compose-migrate compose-bootstrap test-auth
init:
	python3 scripts/init-env.py
migrate:
	python3 scripts/system.py migrate
	python3 scripts/member.py migrate
bootstrap:
	python3 scripts/system.py bootstrap
compose-migrate:
	python3 scripts/system.py --compose migrate
	python3 scripts/member.py --compose migrate
compose-bootstrap:
	python3 scripts/system.py --compose bootstrap
test-auth:
	python3 scripts/test-auth.py

.PHONY: auth-smoke
auth-smoke:
	python3 scripts/test-auth.py --http

.PHONY: test-rbac rbac-smoke test-task-recovery
test-rbac:
	python3 scripts/test-rbac.py
test-task-recovery:
	python3 -u scripts/test-task-recovery.py
rbac-smoke:
	python3 scripts/test-rbac.py --http

.PHONY: test-storage test-runtime
test-storage:
	python3 scripts/test-storage.py
test-runtime:
	python3 scripts/test-runtime.py

.PHONY: test-member member-smoke
test-member:
	python3 scripts/test-member.py
member-smoke:
	python3 scripts/test-member.py --http

.PHONY: observability-up observability-down observability-smoke test-observability
observability-up:
	GRAFANA_ENABLED=true python3 -u scripts/up.py
observability-down:
	python3 scripts/stack.py --disable
observability-smoke:
	python3 scripts/observability-smoke.py

test-observability:
	python3 scripts/test-observability.py
