# Budget local commands.
# Run "make" or "make help" to list the targets.

SHELL := /bin/sh

GO ?= $(shell command -v go 2>/dev/null || printf '%s' "$(HOME)/.local/go/bin/go")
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

# Tailscale settings.
TAILSCALE ?= tailscale
TAILNET_PORT ?= 8080
TAILNET_IP ?= $(shell $(TAILSCALE) ip -4 2>/dev/null | head -n 1)
TAILNET_ADDR ?= $(TAILNET_IP):$(TAILNET_PORT)

# Account, import, export, and backup settings.
ACCOUNT ?= Amex
TYPE ?= credit_card
CURRENCY ?= CAD
PROFILE ?= amex_ca
FILE ?= activity.csv
PERIOD_START ?=
PERIOD_END ?=
OUT ?= transactions.csv
BACKUP_OUT ?=

.PHONY: help build run start stop status logs open install-service tailnet migrate account import import-list export backup test vet bench css css-install clean

.DEFAULT_GOAL := help

help:
	@echo "Budget commands:"
	@echo "  make run        Build, migrate, and serve in the foreground"
	@echo "  make start      Start the user service, or a background process"
	@echo "  make install-service  Install and start the user service"
	@echo "  make tailnet    Start the service and show the tailnet address"
	@echo "  make stop       Stop the service or the background process"
	@echo "  make status     Show the server state"
	@echo "  make logs       Follow the background server log"
	@echo "  make open       Open the web client in a browser"
	@echo "  make migrate    Apply database migrations"
	@echo ""
	@echo "Data commands:"
	@echo "  make account    Create an account"
	@echo "  make import     Import one CSV file"
	@echo "  make import-list  List imports"
	@echo "  make export     Export transactions to CSV"
	@echo "  make backup     Write a database backup"
	@echo ""
	@echo "Development:"
	@echo "  make build      Build the binary"
	@echo "  make test       Run all tests"
	@echo "  make vet        Run go vet"
	@echo "  make bench      Run the performance benchmark"
	@echo "  make css        Rebuild CSS from the current templates"
	@echo "  make css-install  Install Node packages, then rebuild CSS"
	@echo "  make clean      Remove the binary"
	@echo ""
	@echo "Settings: DATA_DIR=$(DATA_DIR) ADDR=$(ADDR) GO=$(GO)"
	@echo "Tailnet: TAILNET_ADDR=$(TAILNET_ADDR)"
	@echo "Example: make start ADDR=127.0.0.1:8090"
	@echo "Example: make tailnet TAILNET_PORT=8090"

build:
	$(GO) build -o $(BIN) ./cmd/budget

run: build
	./$(BIN) --data-dir $(DATA_DIR) migrate
	./$(BIN) --data-dir $(DATA_DIR) serve --addr $(ADDR)

migrate: build
	./$(BIN) --data-dir $(DATA_DIR) migrate

start: build
	@if [ -f "$(SERVICE_FILE)" ]; then \
		$(SYSTEMCTL) start $(SERVICE); \
		echo "Budget service started"; \
		echo "Local: http://127.0.0.1:8080"; \
		echo "Tailnet: http://$(TAILNET_ADDR)"; \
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
			echo "Local: http://127.0.0.1:8080"; \
			echo "Tailnet: http://$(TAILNET_ADDR)"; \
		else \
			echo "Budget service is stopped"; \
		fi; \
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
		url="http://127.0.0.1:8080"; \
	else \
		url="http://$$(cat "$(ADDR_FILE)" 2>/dev/null || echo "$(ADDR)")"; \
	fi; \
	xdg-open "$$url" >/dev/null 2>&1 || echo "Open $$url"

install-service: build
	@if [ -z "$(TAILNET_IP)" ]; then \
		echo "Tailscale is not connected. Run: tailscale up"; \
		exit 1; \
	fi
	install -Dm755 $(BIN) $(HOME)/.local/bin/budget
	install -Dm644 deploy/budget.service $(SERVICE_FILE)
	$(SYSTEMCTL) daemon-reload
	$(SYSTEMCTL) enable $(SERVICE)
	$(SYSTEMCTL) restart $(SERVICE)
	rm -f "$(PID_FILE)" "$(ADDR_FILE)"
	@echo "Budget service installed and started."
	@echo "Local: http://127.0.0.1:8080"
	@echo "Tailnet: http://$(TAILNET_ADDR)"

tailnet: install-service
	@echo "Tailnet URL: http://$(TAILNET_ADDR)"
	@echo "Local URL: http://127.0.0.1:8080"
	@$(TAILSCALE) serve status 2>/dev/null || true

account: build
	./$(BIN) --data-dir $(DATA_DIR) account add \
		--name "$(ACCOUNT)" --type "$(TYPE)" --currency "$(CURRENCY)"

import: build
	@if [ ! -f "$(FILE)" ]; then \
		echo "File not found: $(FILE)"; \
		exit 1; \
	fi
	./$(BIN) --data-dir $(DATA_DIR) import \
		--file "$(FILE)" --account "$(ACCOUNT)" --profile "$(PROFILE)" \
		$(if $(strip $(PERIOD_START)),--period-start "$(PERIOD_START)") \
		$(if $(strip $(PERIOD_END)),--period-end "$(PERIOD_END)")

import-list: build
	./$(BIN) --data-dir $(DATA_DIR) import list

export: build
	./$(BIN) --data-dir $(DATA_DIR) export --out "$(OUT)"
	@echo "Wrote $(OUT)"

backup: build
	./$(BIN) --data-dir $(DATA_DIR) backup $(if $(strip $(BACKUP_OUT)),--out "$(BACKUP_OUT)")

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

bench:
	$(GO) test ./internal/integration/ -run '^$$' -bench . -benchtime=3s

css:
	$(NPM) run css

css-install:
	$(NPM) install
	$(NPM) run css

clean:
	rm -f $(BIN)
