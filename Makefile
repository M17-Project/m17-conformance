GO      ?= go
BIN     := bin
TMPGEN  := $(shell mktemp -d 2>/dev/null || echo /tmp/m17gen-check)

.PHONY: all vectors check test vet regen-check harness adapters run-go libm17 adapter-libm17 run-libm17 clean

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

## libm17: build libm17 from a commit of a local clone (never its working
## tree). The source is unpacked in bin/libm17-src, built, and deleted; only
## libm17.a and the public header m17.h are kept, in bin/libm17/<commit>/.
LIBM17_SRC ?= $(HOME)/projects/libm17
LIBM17_REV ?= HEAD
LIBM17_COMMIT = $(shell git -C $(LIBM17_SRC) rev-parse --short=7 $(LIBM17_REV))
LIBM17_DIR = $(BIN)/libm17/$(LIBM17_COMMIT)
LIBM17_TMP = $(BIN)/libm17-src

libm17:
	@test -n "$(LIBM17_COMMIT)" || (echo "no libm17 clone at $(LIBM17_SRC)"; exit 1)
	mkdir -p $(LIBM17_TMP) $(LIBM17_DIR)/lib $(LIBM17_DIR)/include
	git -C $(LIBM17_SRC) archive $(LIBM17_REV) | tar -x -C $(LIBM17_TMP)
	cmake -S $(LIBM17_TMP) -B $(LIBM17_TMP)/build -DCMAKE_BUILD_TYPE=Release >/dev/null
	cmake --build $(LIBM17_TMP)/build >/dev/null
	cp $(LIBM17_TMP)/build/libm17.a $(LIBM17_DIR)/lib/
	cp $(LIBM17_TMP)/m17.h $(LIBM17_DIR)/include/
	rm -r $(LIBM17_TMP)
	@echo "built libm17 $(LIBM17_COMMIT) into $(LIBM17_DIR)"

## adapter-libm17: build the GPL libm17 adapter (after make libm17)
adapter-libm17:
	cd adapters/libm17 && CGO_CFLAGS="-I$(CURDIR)/$(LIBM17_DIR)/include" \
		CGO_LDFLAGS="-L$(CURDIR)/$(LIBM17_DIR)/lib" \
		$(GO) build -ldflags "-X main.commit=$(LIBM17_COMMIT)" -o ../../$(BIN)/adapter-libm17 .

## run-libm17: run every vector against the libm17 adapter
run-libm17: harness adapter-libm17
	$(BIN)/m17harness run -adapter $(BIN)/adapter-libm17

clean:
	rm -rf $(BIN)
