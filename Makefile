# Budget local commands.
# Run "make" or "make help" to list the targets.

SHELL := /bin/sh

GO ?= $(shell command -v go 2>/dev/null || printf '%s' "$(HOME)/.local/go/bin/go")
GOBIN ?= $(shell $(GO) env GOPATH)/bin
GOFUMPT ?= $(GOBIN)/gofumpt
GOIMPORTS ?= $(GOBIN)/goimports
GOLINES ?= $(GOBIN)/golines
LINE ?= 100
NPM ?= npm

BIN ?= budget
DATA_DIR ?= ./data
ADDR ?= 127.0.0.1:8080
PID_FILE ?= $(DATA_DIR)/budget.pid
LOG_FILE ?= $(DATA_DIR)/budget.log
ADDR_FILE ?= $(DATA_DIR)/budget.addr

# Systemd user service.
SERVICE ?= budget
SERVICE_FILE ?= $(HOME)/.config/systemd/user/$(SERVICE).service
SYSTEMCTL ?= systemctl --user
INSTALL_BIN ?= $(HOME)/.local/bin/budget

# Host settings. Cloudflare Tunnel is the only way in from outside.
HOSTED_ADDR ?= 127.0.0.1:8080

# Account, import, export, and backup settings.
ACCOUNT ?= Amex
OWNER ?= Alex
TYPE ?= credit_card
CURRENCY ?= CAD
FORMAT ?= amex_ca
FILE ?= activity.csv
PERIOD_START ?=
PERIOD_END ?=
OUT ?= transactions.csv
BACKUP_OUT ?=
SEED_FILE ?= db/seeds/local.sql

# Machine-specific overrides. Git does not track make.local.
-include make.local

.PHONY: help fmt fmt-check web-format web-format-check web-install web-build web-typecheck web-test build test vet bench migrate serve dev-client dev-api deploy relaunch restart start stop status logs open health account import import-list export backup seed clean

.DEFAULT_GOAL := help

help:
	@echo "Budget commands:"
	@echo "  make serve      Build, migrate, and serve in the foreground"
	@echo "  make dev-client Run the Vite development server"
	@echo "  make dev-api    Build, migrate, and run the Go server"
	@echo "  make deploy     Build, install, restart, and check the service"
	@echo "  make restart    Restart the service and check it"
	@echo "  make start      Start the service or a background process"
	@echo "  make stop       Stop the service or the background process"
	@echo "  make status     Show the service state and URLs"
	@echo "  make logs       Follow the service log file"
	@echo "  make open       Open the local URL"
	@echo "  make health     Check the local health endpoint"
	@echo "  make migrate    Apply database migrations"
	@echo "  make seed       Apply the local seed file SEED_FILE"
	@echo ""
	@echo "Data commands:"
	@echo "  make account    Create an account in OWNER"
	@echo "  make import     Import one CSV file"
	@echo "  make import-list  List imports"
	@echo "  make export     Export transactions to CSV"
	@echo "  make backup     Write a database backup"
	@echo ""
	@echo "Development:"
	@echo "  make web-install  Install Node packages"
	@echo "  make web-build    Build the client"
	@echo "  make web-typecheck  Check client types"
	@echo "  make web-test     Run the client tests"
	@echo "  make build        Build the client and the binary"
	@echo "  make test         Run the client and Go tests"
	@echo "  make vet          Run go vet"
	@echo "  make fmt          Format Go and client code"
	@echo "  make fmt-check    Report files that the formatters would change"
	@echo "  make bench        Run the integration benchmark"
	@echo "  make clean        Remove the local binary"
	@echo ""
	@echo "Settings: DATA_DIR=$(DATA_DIR) ADDR=$(ADDR) HOSTED=$(HOSTED_ADDR) GO=$(GO)"

fmt:
	$(GOLINES) -m $(LINE) -t 8 -w ./cmd ./internal ./db
	$(GOFUMPT) -w ./cmd ./internal ./db
	$(GOIMPORTS) -w ./cmd ./internal ./db
	$(NPM) run format

fmt-check:
	@out=$$( $(GOFUMPT) -l ./cmd ./internal ./db ); \
	if [ -n "$$out" ]; then echo "gofumpt: $$out"; exit 1; fi
	@out=$$( $(GOIMPORTS) -l ./cmd ./internal ./db ); \
	if [ -n "$$out" ]; then echo "goimports: $$out"; exit 1; fi
	@out=$$( $(GOLINES) --dry-run -m $(LINE) -t 8 ./cmd ./internal ./db ); \
	if [ -n "$$out" ]; then echo "golines: run make fmt"; exit 1; fi
	$(NPM) run format:check
	@echo "Formatting is clean."

web-format:
	$(NPM) run format

web-format-check:
	$(NPM) run format:check

web-install:
	$(NPM) ci

web-build:
	$(NPM) run build

web-typecheck:
	$(NPM) run typecheck

web-test:
	$(NPM) test

build: web-build
	$(GO) build -o $(BIN) ./cmd/budget

test: web-test
	$(GO) test ./...

vet:
	$(GO) vet ./...

bench:
	$(GO) test ./internal/integration/ -run '^$$' -bench . -benchtime=3s

migrate: build
	./$(BIN) --data-dir $(DATA_DIR) migrate

seed: build
	@if [ ! -f "$(SEED_FILE)" ]; then \
		echo "Copy db/seeds/local.example.sql to $(SEED_FILE) and fill in the values first."; \
		exit 1; \
	fi
	./$(BIN) --data-dir $(DATA_DIR) seed --file "$(SEED_FILE)"

serve: build
	./$(BIN) --data-dir $(DATA_DIR) migrate
	./$(BIN) --data-dir $(DATA_DIR) serve --addr $(ADDR)

dev-client:
	$(NPM) run dev

dev-api: build
	./$(BIN) --data-dir $(DATA_DIR) migrate
	./$(BIN) --data-dir $(DATA_DIR) serve --addr $(ADDR)

deploy: build
	install -Dm755 $(BIN) $(INSTALL_BIN)
	install -Dm644 deploy/budget.service $(SERVICE_FILE)
	$(SYSTEMCTL) daemon-reload
	$(SYSTEMCTL) enable $(SERVICE)
	$(SYSTEMCTL) restart $(SERVICE)
	rm -f "$(PID_FILE)" "$(ADDR_FILE)"
	@$(MAKE) --no-print-directory health

relaunch: deploy

restart:
	$(SYSTEMCTL) restart $(SERVICE)
	@$(MAKE) --no-print-directory health

health:
	@if ! command -v curl >/dev/null 2>&1; then \
		echo "curl is required for the health check"; \
		exit 1; \
	fi; \
	i=0; \
	while [ $$i -lt 20 ]; do \
		code=$$(curl -s -o /dev/null -w '%{http_code}' "http://$(HOSTED_ADDR)/api/v1/health" 2>/dev/null || true); \
		case "$$code" in \
		200|401|403) echo "Health check passed (HTTP $$code)"; exit 0 ;; \
		esac; \
		i=$$((i + 1)); \
		sleep 0.25; \
	done; \
	echo "The health check failed. Read $(LOG_FILE)."; \
	exit 1

start: build
	@if [ -f "$(SERVICE_FILE)" ]; then \
		$(SYSTEMCTL) start $(SERVICE); \
		echo "Budget service started"; \
		echo "Local: http://$(HOSTED_ADDR)"; \
		exit 0; \
	fi; \
	mkdir -p "$(DATA_DIR)"; \
	if [ -f "$(PID_FILE)" ] && kill -0 "$$(cat "$(PID_FILE)")" 2>/dev/null; then \
		addr=$$(cat "$(ADDR_FILE)" 2>/dev/null || echo "$(ADDR)"); \
		echo "Budget already runs with pid $$(cat "$(PID_FILE)")"; \
		echo "Open http://$$addr"; \
		exit 0; \
	fi; \
	if ! command -v curl >/dev/null 2>&1; then \
		echo "curl is required for the health check"; \
		exit 1; \
	fi; \
	./$(BIN) --data-dir "$(DATA_DIR)" migrate >/dev/null; \
	nohup ./$(BIN) --data-dir "$(DATA_DIR)" serve --addr "$(ADDR)" >"$(LOG_FILE)" 2>&1 & echo $$! >"$(PID_FILE)"; \
	i=0; \
	while [ $$i -lt 20 ]; do \
		if curl -fsS "http://$(ADDR)/api/v1/health" >/dev/null 2>&1; then \
			echo "$(ADDR)" >"$(ADDR_FILE)"; \
			echo "Budget runs at http://$(ADDR)"; \
			echo "Log: $(LOG_FILE)"; \
			exit 0; \
		fi; \
		i=$$((i + 1)); \
		sleep 0.25; \
	done; \
	rm -f "$(PID_FILE)" "$(ADDR_FILE)"; \
	echo "The server did not start. Read $(LOG_FILE)."; \
	exit 1

stop:
	@if [ -f "$(SERVICE_FILE)" ]; then \
		$(SYSTEMCTL) stop $(SERVICE); \
		rm -f "$(PID_FILE)" "$(ADDR_FILE)"; \
		echo "Budget service stopped"; \
		exit 0; \
	fi; \
	if [ ! -f "$(PID_FILE)" ]; then \
		echo "Budget is not running"; \
		rm -f "$(ADDR_FILE)"; \
		exit 0; \
	fi; \
	pid=$$(cat "$(PID_FILE)"); \
	if kill -0 "$$pid" 2>/dev/null; then \
		kill "$$pid"; \
		echo "Stopped pid $$pid"; \
	else \
		echo "Removed a stale pid file"; \
	fi; \
	rm -f "$(PID_FILE)" "$(ADDR_FILE)"

status:
	@if [ -f "$(SERVICE_FILE)" ]; then \
		if $(SYSTEMCTL) is-active --quiet $(SERVICE); then \
			echo "Budget service is running"; \
		else \
			echo "Budget service is stopped"; \
		fi; \
		echo "Local: http://$(HOSTED_ADDR)"; \
		exit 0; \
	fi; \
	run_addr=$$(cat "$(ADDR_FILE)" 2>/dev/null || echo "$(ADDR)"); \
	if [ -f "$(PID_FILE)" ] && kill -0 "$$(cat "$(PID_FILE)")" 2>/dev/null; then \
		echo "Budget runs with pid $$(cat "$(PID_FILE)")"; \
		echo "Open http://$$run_addr"; \
	else \
		echo "Budget is not running"; \
	fi

logs:
	@if [ ! -f "$(LOG_FILE)" ]; then \
		echo "No log file at $(LOG_FILE)"; \
		exit 1; \
	fi
	tail -n 50 -f "$(LOG_FILE)"

open:
	@if [ -f "$(SERVICE_FILE)" ] && $(SYSTEMCTL) is-active --quiet $(SERVICE); then \
		url="http://$(HOSTED_ADDR)"; \
	else \
		url="http://$$(cat "$(ADDR_FILE)" 2>/dev/null || echo "$(ADDR)")"; \
	fi; \
	xdg-open "$$url" >/dev/null 2>&1 || echo "Open $$url"

account: build
	./$(BIN) --data-dir $(DATA_DIR) account add \
		--user "$(OWNER)" --name "$(ACCOUNT)" --type "$(TYPE)" \
		--currency "$(CURRENCY)" --format "$(FORMAT)"

import: build
	@if [ ! -f "$(FILE)" ]; then \
		echo "File not found: $(FILE)"; \
		exit 1; \
	fi
	./$(BIN) --data-dir $(DATA_DIR) import \
		--user "$(OWNER)" --file "$(FILE)" --account "$(ACCOUNT)" \
		$(if $(strip $(PERIOD_START)),--period-start "$(PERIOD_START)") \
		$(if $(strip $(PERIOD_END)),--period-end "$(PERIOD_END)")

import-list: build
	./$(BIN) --data-dir $(DATA_DIR) import list

export: build
	./$(BIN) --data-dir $(DATA_DIR) export --out "$(OUT)"
	@echo "Wrote $(OUT)"

backup: build
	./$(BIN) --data-dir $(DATA_DIR) backup $(if $(strip $(BACKUP_OUT)),--out "$(BACKUP_OUT)")

clean:
	rm -f $(BIN)
