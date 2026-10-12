# Hewn. Plain GNU Make (3.81 on macOS). Design §10.7.
# `make check` is the definition of done for every slice.

HOST     ?= 165.227.236.140
SSH_KEY  ?= $(HOME)/.ssh/spotr
export HOST SSH_KEY

GOLANGCI_LINT_VERSION := v2.14.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.8.0

# Local development database (make run-dev, make migrate).
DEV_DIR  := build/dev
DEV_DB   := $(DEV_DIR)/hewn.db
DEV_ADDR ?= 127.0.0.1:8080

.PHONY: check lint fuzz golden build run-dev smoke migrate \
	provision deploy rollback user-add logs restore-check baseline

check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt -l reports:"; echo "$$out"; exit 1; fi
	go mod tidy -diff
	go vet ./...
	go fix -diff ./...
	go test -race -shuffle=on ./...
	$(GOVULNCHECK) ./...

lint:
	@if command -v golangci-lint >/dev/null 2>&1 && golangci-lint --version | grep -q 'version 2\.14\.0 '; then \
		golangci-lint run ./...; \
	else \
		go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...; \
	fi

# 30 seconds per fuzz target, every package.
fuzz:
	@for pkg in $$(go list ./...); do \
		for f in $$(go test -list '^Fuzz' $$pkg | grep '^Fuzz'); do \
			echo "== $$pkg $$f"; \
			go test -run '^$$' -fuzz "^$$f\$$" -fuzztime 30s $$pkg || exit 1; \
		done; \
	done

# Regenerate tool snapshots and golden files, then show what changed.
golden:
	HEWN_UPDATE_GOLDEN=1 go test ./...
	@git status --short

# The production artifact: a static linux/amd64 binary (droplet-inventory.md).
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/hewn ./cmd/hewn

# Local server for agent QA through Claude Code (docs/runbook.md).
run-dev:
	@mkdir -p $(DEV_DIR)
	@test -s $(DEV_DIR)/token || (LC_ALL=C tr -dc 'a-z0-9' </dev/urandom | head -c 32 > $(DEV_DIR)/token)
	@echo "dev token (Authorization: Bearer <token>): $$(cat $(DEV_DIR)/token)"
	@echo "MCP URL: http://$(DEV_ADDR)/mcp   enable the dev user once: HEWN_DB_PATH=$(DEV_DB) go run ./cmd/hewn user add --subject dev --name Dev"
	HEWN_ENV=development HEWN_ADDR=$(DEV_ADDR) HEWN_PUBLIC_URL=http://$(DEV_ADDR) HEWN_DB_PATH=$(DEV_DB) \
		HEWN_DEV_TOKEN=$$(cat $(DEV_DIR)/token) go run ./cmd/hewn serve

smoke:
	scripts/smoke.sh

migrate:
	@mkdir -p $(DEV_DIR)
	HEWN_DB_PATH=$(DEV_DB) go run ./cmd/hewn migrate

# --- Operations (scripts/; docs/runbook.md). provision and user-add are the orchestrator's.

provision:
	scripts/provision.sh

deploy:
	scripts/deploy.sh

rollback:
	@test -n "$(SHA)" || (echo "usage: make rollback SHA=<sha>" && exit 2)
	scripts/remote.sh rollback "$(SHA)"

user-add:
	@test -n "$(SUBJECT)" -a -n "$(NAME)" || (echo "usage: make user-add SUBJECT=<sub> NAME=<name>" && exit 2)
	scripts/remote.sh user-add "$(SUBJECT)" "$(NAME)"

logs:
	scripts/remote.sh logs

restore-check:
	scripts/remote.sh restore-check

# Freeze the tool-contract baseline (at each tag, from v0.1.0).
baseline:
	rm -rf internal/mcpserver/testdata/tools-baseline
	cp -R internal/mcpserver/testdata/tools internal/mcpserver/testdata/tools-baseline
	@git status --short internal/mcpserver/testdata/tools-baseline
