GOHOSTOS   := $(shell go env GOHOSTOS)
GOHOSTARCH := $(shell go env GOHOSTARCH)
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS    := -s -w -X main.version=$(VERSION)

BIN     := build/bin
DIST    := dist
WAILS   ?= $(shell command -v wails 2>/dev/null || echo $(HOME)/go/bin/wails)

.PHONY: all dev test lint cli gui package clean

all: test cli gui

## test: run the unit tests
test:
	go test ./...

## lint: vet and gofmt check
lint:
	go vet ./...
	@out=$$(gofmt -l cmd internal *.go); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

## cli: build the static CLI for the host OS into build/bin
cli:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)/nettools-cli ./cmd/nettools-cli

## gui: build the desktop app for the host OS (needs the wails CLI)
gui:
	$(WAILS) build -clean -ldflags "$(LDFLAGS)"

## package: build the release artifacts for the host OS into dist/
## (the GUI build runs first: `wails build -clean` wipes build/bin)
package:
	mkdir -p $(DIST)
	$(WAILS) build -clean -platform $(GOHOSTOS)/$(GOHOSTARCH) -ldflags "$(LDFLAGS)"
	$(MAKE) cli
	./scripts/package.sh $(VERSION)

## dev: run the desktop app with live reload of frontend/dist
dev:
	$(WAILS) dev

## clean: remove build output
clean:
	rm -rf $(BIN) $(DIST) frontend/dist/wailsjs