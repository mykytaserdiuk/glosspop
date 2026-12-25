# GlossPop – Entwicklungsbefehle. `make help` zeigt alle Ziele.

GO  ?= go
BIN := bin

# Minimum macOS version for cgo builds (Wails); avoids linker warnings.
MACOS_MIN := 12.0
MACOS_ENV := MACOSX_DEPLOYMENT_TARGET=$(MACOS_MIN) CGO_CFLAGS=-mmacosx-version-min=$(MACOS_MIN) CGO_LDFLAGS=-mmacosx-version-min=$(MACOS_MIN)

.PHONY: help build cli test test-race vet fmt fmt-check lint check spike spike-test release-mac release-win release clean

help:
	@echo "make build       alles kompilieren"
	@echo "make cli         bin/glosspop-cli bauen"
	@echo "make test        alle Tests"
	@echo "make test-race   alle Tests mit Race-Detector"
	@echo "make vet         go vet"
	@echo "make fmt         Code formatieren"
	@echo "make fmt-check   prüfen, ob alles formatiert ist"
	@echo "make lint        golangci-lint (muss installiert sein)"
	@echo "make check       fmt-check + vet + test"
	@echo "make spike       Wails-Prototyp bauen (spike/wails-card/build/wailscard)"
	@echo "make spike-test  Tests des Wails-Prototyps"
	@echo "make release-mac VERSION=0.1.0   GlossPop.app (Universal) + DMG nach dist/"
	@echo "make release-win VERSION=0.1.0   GlossPop.exe (Windows x64) nach dist/, nach release-mac"
	@echo "make release VERSION=0.1.0       macOS + Windows bauen, Tag pushen, GitHub-Release veröffentlichen"
	@echo "make clean       Build-Ausgaben löschen"

build:
	$(GO) build ./...

cli:
	$(GO) build -o $(BIN)/glosspop-cli ./cmd/glosspop-cli

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "Nicht formatiert:"; echo "$$out"; exit 1; fi

lint:
	golangci-lint run

check: fmt-check vet test

spike:
	cd spike/wails-card && $(MACOS_ENV) $(GO) build -o build/wailscard .

spike-test:
	cd spike/wails-card && $(MACOS_ENV) $(GO) test ./...

# Build only, no publish (result in dist/). `make release` builds and publishes.
release-mac:
	@test -n "$(VERSION)" || { echo "VERSION fehlt, z. B.: make release-mac VERSION=0.1.0"; exit 1; }
	scripts/build-macos-app.sh "$(VERSION)"

# Cross-compiled (no cgo on Windows). Adds its entry to the update.json of release-mac.
release-win:
	@test -n "$(VERSION)" || { echo "VERSION fehlt, z. B.: make release-win VERSION=0.1.0"; exit 1; }
	scripts/build-windows-exe.sh "$(VERSION)"

# Local release: make check + spike-test, build macOS and Windows, tag vVERSION, push,
# GitHub release via curl (token from keychain).
release:
	@test -n "$(VERSION)" || { echo "VERSION fehlt, z. B.: make release VERSION=0.1.0"; exit 1; }
	scripts/release.sh "$(VERSION)"

clean:
	rm -rf $(BIN) spike/wails-card/build dist
