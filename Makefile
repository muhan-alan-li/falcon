BIN ?= budget

.PHONY: build test vet css

build:
	go build -o $(BIN) ./cmd/budget

test:
	go test ./...

vet:
	go vet ./...

css:
	npm run css
