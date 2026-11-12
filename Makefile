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

.PHONY: help build run start stop status logs open migrate account import import-list export backup test vet bench css css-install clean

.DEFAULT_GOAL := help

help:
	@echo "Budget commands:"
	@echo "  make run        Build, migrate, and serve in the foreground"
	@echo "  make start      Build, migrate, and serve in the background"
	@echo "  make stop       Stop the background server"
	@echo "  make status     Show the background server state"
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
	@echo "Example: make start ADDR=127.0.0.1:8090"

build:
	$(GO) build -o $(BIN) ./cmd/budget

run: build
	./$(BIN) --data-dir $(DATA_DIR) migrate
	./$(BIN) --data-dir $(DATA_DIR) serve --addr $(ADDR)

migrate: build
	./$(BIN) --data-dir $(DATA_DIR) migrate

start: build
	@mkdir -p "$(DATA_DIR)"; \
	if [ -f "$(PID_FILE)" ] && kill -0 "$$(cat "$(PID_FILE)")" 2>/dev/null; then \
		echo "Budget already runs with pid $$(cat "$(PID_FILE)")"; \
		echo "Open http://$(ADDR)"; \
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
			echo "Budget runs at http://$(ADDR)"; \
			echo "Log: $(LOG_FILE)"; \
			exit 0; \
		fi; \
		i=$$((i + 1)); \
		sleep 0.25; \
	done; \
	rm -f "$(PID_FILE)"; \
	echo "The server did not start. Read $(LOG_FILE)."; \
	exit 1

stop:
	@if [ ! -f "$(PID_FILE)" ]; then \
		echo "Budget is not running"; \
		exit 0; \
	fi; \
	pid=$$(cat "$(PID_FILE)"); \
	if kill -0 "$$pid" 2>/dev/null; then \
		kill "$$pid"; \
		echo "Stopped pid $$pid"; \
	else \
		echo "Removed a stale pid file"; \
	fi; \
	rm -f "$(PID_FILE)"

status:
	@if [ -f "$(PID_FILE)" ] && kill -0 "$$(cat "$(PID_FILE)")" 2>/dev/null; then \
		echo "Budget runs with pid $$(cat "$(PID_FILE)") at http://$(ADDR)"; \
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
	@xdg-open "http://$(ADDR)" >/dev/null 2>&1 || echo "Open http://$(ADDR)"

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
