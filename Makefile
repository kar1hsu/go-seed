SHELL := /bin/bash
export PATH := $(CURDIR)/.tools/bin:$(PATH)
COMPOSE := docker compose --env-file .env -p goseed -f deploy/compose/compose.yaml

.PHONY: help tools doctor infra-up infra-down dev build-go build check test gen gen-api gen-rpc gen-web verify-gen smoke compose-up compose-down
help:
	@echo 'init tools doctor infra-up infra-down migrate bootstrap dev gen check test test-auth test-rbac test-task-recovery test-member test-storage test-runtime sync-resources build smoke auth-smoke rbac-smoke member-smoke compose-up compose-migrate compose-bootstrap compose-down observability-up observability-down observability-smoke test-observability'
tools:
	bash scripts/install-tools.sh
doctor:
	bash scripts/doctor.sh
infra-up:
	$(COMPOSE) up -d --wait mysql redis rabbitmq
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
	pnpm --dir web/admin build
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
compose-up: infra-up
	$(COMPOSE) up -d --build --wait
compose-down:
	$(COMPOSE) --profile '*' down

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

.PHONY: sync-resources compose-sync-resources test-rbac rbac-smoke test-task-recovery
sync-resources:
	python3 scripts/system.py sync-resources
compose-sync-resources:
	python3 scripts/system.py --compose sync-resources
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
observability-up: infra-up
	COMPOSE_OTEL_ENDPOINT=alloy:4317 $(COMPOSE) --profile observability up -d --build --wait
observability-down:
	$(COMPOSE) --profile observability stop alloy loki tempo grafana
observability-smoke:
	python3 scripts/observability-smoke.py

test-observability:
	python3 scripts/test-observability.py
