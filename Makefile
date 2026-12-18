BINARY := bin/panel
CMD := ./cmd/panel

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

LDFLAGS := -s -w \
	-X github.com/amrylil/dockpilot/internal/version.Version=$(VERSION) \
	-X github.com/amrylil/dockpilot/internal/version.Commit=$(COMMIT) \
	-X github.com/amrylil/dockpilot/internal/version.BuildDate=$(BUILD_DATE)

.PHONY: dev test build build-ui build-go lint clean

dev:
	go run -ldflags="$(LDFLAGS)" $(CMD)

test:
	go test -v -race ./...

build-ui:
	cd web && npm run build

build-go:
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -o $(BINARY) $(CMD)

build: build-ui build-go

lint:
	go vet ./...

clean:
	rm -rf bin/ coverage.out
