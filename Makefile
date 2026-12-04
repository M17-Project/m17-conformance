GO      ?= go
BIN     := bin
TMPGEN  := $(shell mktemp -d 2>/dev/null || echo /tmp/m17gen-check)

.PHONY: all vectors check test vet regen-check harness adapters run-go clean

all: check harness

## vectors: regenerate the whole vector set in vectors/
vectors:
	$(GO) run ./cmd/m17gen -out vectors

## check: vet, unit tests, schema validation, and the regeneration check
check: vet test regen-check

vet:
	$(GO) vet ./...
	cd adapters/go-m17 && $(GO) vet ./...

test:
	$(GO) test ./...

## regen-check: fail if the committed vectors differ from a fresh generation
regen-check:
	$(GO) run ./cmd/m17gen -out $(TMPGEN) >/dev/null
	diff -r -x LICENSE vectors $(TMPGEN)
	rm -rf $(TMPGEN)
	@echo "vectors/ matches a fresh generation"

## harness: build the harness and the reference adapters into bin/
harness:
	$(GO) build -o $(BIN)/m17harness ./cmd/m17harness
	cd adapters/go-m17 && $(GO) build -o ../../$(BIN)/adapter-go-m17 .

## run-go: run every vector against the go-m17 reference adapter
run-go: harness
	$(BIN)/m17harness run -adapter $(BIN)/adapter-go-m17

clean:
	rm -rf $(BIN)
