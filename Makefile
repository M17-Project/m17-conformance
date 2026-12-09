GO      ?= go
BIN     := bin
TMPGEN  := $(shell mktemp -d 2>/dev/null || echo /tmp/m17gen-check)

.PHONY: all vectors check test vet regen-check harness adapters run-go libm17 adapter-libm17 run-libm17 openrtx adapter-openrtx run-openrtx adapter-pym17 run-pym17 adapter-m17rt run-m17rt adapter-mmdvmhost run-mmdvmhost clean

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
LIBM17_REV ?= c749bb409c624baf3c189156c1c930630e981db1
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

## openrtx: build OpenRTX's M17 code from a commit of a local clone (never its
## working tree), following the interface survey's minimal host build
## (investigations/survey-baseband-apis.md). The sources are unpacked in
## bin/openrtx/<commit>/src and compiled, unread, into libopenrtx-m17.a; the
## unpacked tree stays because the adapter's shim includes its headers.
OPENRTX_SRC ?= $(HOME)/projects/openrtx/OpenRTX
OPENRTX_REV ?= 571f2d84ded0f916d08976d98deb7c60d70d5fd1
OPENRTX_COMMIT = $(shell git -C $(OPENRTX_SRC) rev-parse --short=8 $(OPENRTX_REV))
OPENRTX_DIR = $(CURDIR)/$(BIN)/openrtx/$(OPENRTX_COMMIT)
OPENRTX_INC = -I$(OPENRTX_DIR)/src/openrtx/include -I$(OPENRTX_DIR)/src/platform \
	-I$(OPENRTX_DIR)/src/platform/targets/linux -I$(OPENRTX_DIR)/src/platform/drivers/audio
OPENRTX_DEFS = -DPLATFORM_LINUX

openrtx:
	@test -n "$(OPENRTX_COMMIT)" || (echo "no OpenRTX clone at $(OPENRTX_SRC)"; exit 1)
	mkdir -p $(OPENRTX_DIR)/src $(OPENRTX_DIR)/obj/m17 $(OPENRTX_DIR)/obj/core
	git -C $(OPENRTX_SRC) archive $(OPENRTX_REV) openrtx platform | tar -x -C $(OPENRTX_DIR)/src
	cd $(OPENRTX_DIR)/obj/m17 && for f in $$(ls $(OPENRTX_DIR)/src/openrtx/src/protocols/M17/*.cpp | grep -v /MessageSource.cpp); do \
		c++ -std=c++14 -O2 $(OPENRTX_DEFS) $(OPENRTX_INC) -c $$f || exit 1; done
	# core/ has its own dsp.cpp: on a case-insensitive disk dsp.o and DSP.o are one file.
	cd $(OPENRTX_DIR)/obj/core && c++ -std=c++14 -O2 $(OPENRTX_DEFS) $(OPENRTX_INC) -c $(OPENRTX_DIR)/src/openrtx/src/core/dsp.cpp
	cd $(OPENRTX_DIR)/obj/core && cc -std=gnu17 -O2 $(OPENRTX_DEFS) $(OPENRTX_INC) -c $(OPENRTX_DIR)/src/openrtx/src/core/crc.c
	ar rcs $(OPENRTX_DIR)/libopenrtx-m17.a.new $(OPENRTX_DIR)/obj/m17/*.o $(OPENRTX_DIR)/obj/core/*.o
	mv -f $(OPENRTX_DIR)/libopenrtx-m17.a.new $(OPENRTX_DIR)/libopenrtx-m17.a
	@echo "built OpenRTX $(OPENRTX_COMMIT) into $(OPENRTX_DIR)"

## adapter-openrtx: build the GPL OpenRTX adapter (after make openrtx)
adapter-openrtx:
	cd adapters/openrtx && CGO_CXXFLAGS="-std=c++14 -O2 $(OPENRTX_DEFS) $(OPENRTX_INC)" \
		CGO_LDFLAGS="$(OPENRTX_DIR)/libopenrtx-m17.a -lc++" \
		$(GO) build -ldflags "-X main.commit=$(OPENRTX_COMMIT)" -o ../../$(BIN)/adapter-openrtx .

## run-openrtx: run every vector against the OpenRTX adapter
run-openrtx: harness adapter-openrtx
	$(BIN)/m17harness run -adapter $(BIN)/adapter-openrtx

## adapter-pym17: install pyM17 from a commit of a local clone (never its
## working tree, which may hold other changes) into a venv, and write
## bin/adapter-pym17, which runs the AGPL adapter with that venv's Python.
PYM17_SRC ?= $(HOME)/projects/pyM17
PYM17_REV ?= d9ac339fbc0d069146f7287b493f682ef7c888a4
PYM17_COMMIT = $(shell git -C $(PYM17_SRC) rev-parse --short=8 $(PYM17_REV))
PYM17_DIR = $(CURDIR)/$(BIN)/pym17/$(PYM17_COMMIT)
PYTHON3 ?= python3

adapter-pym17:
	@test -n "$(PYM17_COMMIT)" || (echo "no pyM17 clone at $(PYM17_SRC)"; exit 1)
	mkdir -p $(PYM17_DIR)/src
	git -C $(PYM17_SRC) archive $(PYM17_REV) | tar -x -C $(PYM17_DIR)/src
	test -x $(PYM17_DIR)/venv/bin/python || $(PYTHON3) -m venv $(PYM17_DIR)/venv
	$(PYM17_DIR)/venv/bin/pip install -q --disable-pip-version-check "$(PYM17_DIR)/src[dsp]"
	printf '#!/bin/sh\nexec "%s" -I "%s" -commit=%s "$$@"\n' \
		"$(PYM17_DIR)/venv/bin/python" "$(CURDIR)/adapters/pym17/adapter.py" "$(PYM17_COMMIT)" > $(BIN)/adapter-pym17
	chmod +x $(BIN)/adapter-pym17

## run-pym17: run every vector against the pyM17 adapter
run-pym17: harness adapter-pym17
	$(BIN)/m17harness run -adapter $(BIN)/adapter-pym17

## adapter-m17rt: build the m17rt adapter (MIT). Cargo fetches m17core at
## the commit pinned in adapters/m17rt/Cargo.toml.
M17RT_REV := $(shell sed -n 's/.*rev = "\([0-9a-f]*\)".*/\1/p' adapters/m17rt/Cargo.toml)

adapter-m17rt:
	cd adapters/m17rt && M17RT_COMMIT=$(shell echo $(M17RT_REV) | cut -c1-8) \
		cargo build -q --release --target-dir $(CURDIR)/$(BIN)/m17rt-target
	cp $(BIN)/m17rt-target/release/adapter-m17rt $(BIN)/adapter-m17rt

## run-m17rt: run every vector against the m17rt adapter
run-m17rt: harness adapter-m17rt
	$(BIN)/m17harness run -adapter $(BIN)/adapter-m17rt

## adapter-mmdvmhost: build the GPL-2.0-only MMDVMHost adapter in the
## bookworm VM (investigations/mmdvmhost-adapter-plan.md). Unpacks a commit
## of the local clone (never its working tree, which holds other work) into
## bin/mmdvmhost/<commit>/src, compiles it there over ssh, and writes
## bin/adapter-mmdvmhost, which runs the VM binary over ssh. ~/projects is
## shared with the VM, so paths under $(HOME) are the same relative to ~.
MMDVMHOST_SRC ?= $(HOME)/projects/m17-MMDVM-workspace/MMDVMHost
MMDVMHOST_REV ?= c6d0a9f7ccbb63abcee9ed9d0d9067cc260863a9
MMDVMHOST_COMMIT = $(shell git -C $(MMDVMHOST_SRC) rev-parse --short=8 $(MMDVMHOST_REV))
VM_NAME ?= bookworm
VM_HOST ?= $(shell utmctl ip-address $(VM_NAME) 2>/dev/null | head -n 1)
VM_ROOT = ~/$(patsubst $(HOME)/%,%,$(CURDIR))
VM_SSH = ssh -o BatchMode=yes -o ControlMaster=auto -o ControlPath=$(HOME)/.ssh/cm-m17-%r@%h:%p -o ControlPersist=120

adapter-mmdvmhost:
	@test -n "$(MMDVMHOST_COMMIT)" || (echo "no MMDVMHost clone at $(MMDVMHOST_SRC)"; exit 1)
	@test -n "$(VM_HOST)" || (echo "VM $(VM_NAME) not running (utmctl ip-address)"; exit 1)
	mkdir -p $(BIN)/mmdvmhost/$(MMDVMHOST_COMMIT)/src
	git -C $(MMDVMHOST_SRC) archive $(MMDVMHOST_REV) | tar -x -C $(BIN)/mmdvmhost/$(MMDVMHOST_COMMIT)/src
	$(VM_SSH) $(VM_HOST) 'sh $(VM_ROOT)/adapters/mmdvmhost/build.sh $(VM_ROOT) $(MMDVMHOST_COMMIT)'
	printf '#!/bin/sh\nexec %s %s "%s/bin/linux-arm64/adapter-mmdvmhost $$*"\n' \
		"$(VM_SSH)" "$(VM_HOST)" "$(VM_ROOT)" > $(BIN)/adapter-mmdvmhost
	chmod +x $(BIN)/adapter-mmdvmhost

## run-mmdvmhost: run every vector against the MMDVMHost adapter
run-mmdvmhost: harness adapter-mmdvmhost
	$(BIN)/m17harness run -adapter $(BIN)/adapter-mmdvmhost

clean:
	rm -rf $(BIN)
