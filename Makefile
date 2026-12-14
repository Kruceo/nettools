GOHOSTOS   := $(shell go env GOHOSTOS)
GOHOSTARCH := $(shell go env GOHOSTARCH)
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# Build args live in scripts/ldflags.sh: VERSION, UPDATES_API, NEW_VERSION_URL,
# APP_NAME and UPDATE_CHECK_MINUTES override the defaults in version.go.
LDFLAGS    := $(shell VERSION=$(VERSION) ./scripts/ldflags.sh)

BIN     := build/bin
DIST    := dist
WAILS   ?= $(shell command -v wails 2>/dev/null || echo $(HOME)/go/bin/wails)

.PHONY: all dev test lint gui package clean

all: test gui

## test: run the unit tests
test:
	go test ./...

## lint: vet and gofmt check
lint:
	go vet ./...
	@out=$$(gofmt -l internal *.go); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

## gui: build the desktop app for the host OS (needs the wails CLI)
gui:
	$(WAILS) build -clean -ldflags "$(LDFLAGS)"

## package: build the release artifact for the host OS into dist/
package:
	mkdir -p $(DIST)
	$(WAILS) build -clean -platform $(GOHOSTOS)/$(GOHOSTARCH) -ldflags "$(LDFLAGS)"
	./scripts/package.sh $(VERSION)

## dev: run the desktop app with live reload of frontend/dist
dev:
	$(WAILS) dev

## clean: remove build output
clean:
	rm -rf $(BIN) $(DIST) frontend/dist/wailsjs
