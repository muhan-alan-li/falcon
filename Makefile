BIN ?= budget

.PHONY: build test vet bench css css-install

build:
	go build -o $(BIN) ./cmd/budget

test:
	go test ./...

vet:
	go vet ./...

bench:
	go test ./internal/integration/ -run '^$$' -bench . -benchtime=3s

css:
	npm run css

css-install:
	npm install
	npm run css
