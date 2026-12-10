# The recipes (clean's rm -rf too) name paths relative to the working
# folder, so they run only in magpie's own, known by its go.mod: run from
# another one (make -f path/to/Makefile) they would act there. make -C
# works. go.mod is read relative to the working folder, so a path with
# spaces (or a symlinked Makefile) changes nothing.
ifneq ($(shell sed -n 's/^module //p' go.mod 2>/dev/null),github.com/lovephilo/mini-magpie)
  $(error run make in magpie's folder (make -C path/to/magpie), not in $(CURDIR))
endif

# A tag may hold $, ( or `, which the shell lines below would run: the
# version keeps only what a version is spelled with.
VERSION ?= $(or $(shell git describe --tags --always --dirty 2>/dev/null | tr -cd 'A-Za-z0-9._+-'),dev)
# The updater treats the mini- prefix as a source build, including at a version tag.
LDFLAGS  = -s -w -X main.version=mini-$(VERSION)
TAGS     = production
BUILD_OS := $(or $(GOOS),$(shell go env GOOS))
BUILD_ARCH = $(or $(GOARCH),$(shell go env GOARCH))
RELEASE_TARGETS = darwin/arm64 darwin/amd64 linux/amd64 linux/arm64
TARGETS ?= $(RELEASE_TARGETS)

ifneq ($(filter build build-release cli install test app release release-linux dev dev-once,$(MAKECMDGOALS)),)
  ifeq ($(filter darwin linux,$(BUILD_OS)),)
    $(error mini-magpie builds for macOS and Linux, got GOOS=$(BUILD_OS))
  endif
endif
ifneq ($(filter app,$(MAKECMDGOALS)),)
  ifneq ($(BUILD_OS),darwin)
    $(error make app requires GOOS=darwin)
  endif
endif
ifneq ($(filter release-linux,$(MAKECMDGOALS)),)
  ifneq ($(BUILD_OS),linux)
    $(error make release-linux requires GOOS=linux)
  endif
endif
ifneq ($(filter release release-cli,$(MAKECMDGOALS)),)
  ifneq ($(filter-out $(RELEASE_TARGETS),$(TARGETS)),)
    $(error unsupported CLI release target: $(filter-out $(RELEASE_TARGETS),$(TARGETS)))
  endif
endif
ifneq ($(filter docker-push docker-inspect,$(MAKECMDGOALS)),)
  ifeq ($(strip $(DOCKERHUB_NAMESPACE)),)
    $(error set DOCKERHUB_NAMESPACE to your Docker Hub user or organization)
  endif
endif

# The GUI links the platform webview through cgo, so it is built natively.
# `nogui` builds the terminal binary, including the web interface.
# macOS 12 is the oldest Go (1.25 and later) runs on; Info.plist says so too.
ifeq ($(BUILD_OS),darwin)
  export CGO_CFLAGS  = -mmacosx-version-min=12.0
  export CGO_LDFLAGS = -mmacosx-version-min=12.0
endif
# On Linux, GTK 3 and WebKitGTK 4.1: older distributions have them, where
# Wails' default GTK 4 and WebKitGTK 6 would leave them out.
ifeq ($(BUILD_OS),linux)
  TAGS += gtk3
endif

.PHONY: assets-pack build-release build cli install test test-ui app icons release release-cli release-linux docker-build docker-push docker-inspect clean dev dev-once

# Release builds embed a compressed zip of the UI assets. Every release
# target generates it before building (internal/gui/assets_packed.go).
assets-pack:
	@go run ./build/assetpack internal/gui/assets internal/gui/assets.zip

# Every build but the test runs takes Go's runtime with the macOS page
# release of build/darwin/footprint-overlay.sh: with Go's own, heap Go
# gave back stayed in Activity Monitor's Memory on macOS 27. It replaces
# a darwin-only file, so other systems' builds are the same with it.
OVERLAY = F=$$(sh build/darwin/footprint-overlay.sh .overlay) || exit 1;

build:
	$(OVERLAY) go build $$F -tags "$(TAGS)" -trimpath -ldflags="$(LDFLAGS)" -o magpie .

cli:
	$(OVERLAY) CGO_ENABLED=0 go build $$F -tags nogui -trimpath -ldflags="$(LDFLAGS)" -o magpie .

build-release: assets-pack
	$(OVERLAY) go build $$F -tags "$(TAGS) packedassets" -trimpath -ldflags="$(LDFLAGS)" -o magpie .

install:
	go install -tags "$(TAGS)" -trimpath -ldflags="$(LDFLAGS)" .

test:
	go vet -tags "$(TAGS)" ./... && go test -tags "$(TAGS)" ./...

# The browser regressions under internal/gui/tests: the real pages in
# Playwright's Chromium and WebKit; see internal/gui/tests/README.md.
UI_TESTS = $(wildcard internal/gui/tests/*.test.cjs)
# Files are independent and run in parallel; 1 diagnoses a flaky one.
UI_TEST_CONCURRENCY ?= 2

test-ui:
	@test -n "$(UI_TESTS)" || { echo "no GUI tests found under internal/gui/tests" >&2; exit 1; }
	node --test --test-concurrency=$(UI_TEST_CONCURRENCY) $(UI_TESTS)

# macOS bundle: menu bar app with no Dock icon (LSUIElement).
# Use an ad-hoc signature when no signing certificate is configured.
export CODESIGN_IDENTITY ?= -
app: build-release
	@rm -rf magpie.app
	@mkdir -p magpie.app/Contents/MacOS magpie.app/Contents/Resources
	@cp magpie magpie.app/Contents/MacOS/magpie
	@cp build/darwin/magpie.icns magpie.app/Contents/Resources/magpie.icns
	@cp build/darwin/Assets.car magpie.app/Contents/Resources/Assets.car
	@cp THIRD_PARTY_NOTICES magpie.app/Contents/Resources/THIRD_PARTY_NOTICES
	@sed 's/@VERSION@/$(VERSION)/' build/darwin/Info.plist > magpie.app/Contents/Info.plist
	@/usr/bin/codesign --force --sign "$$CODESIGN_IDENTITY" magpie.app
	@echo "  magpie.app"

icons:
	@go run build/icon/gen.go tray internal/gui/tray.png
	@go run build/icon/gen.go tray-flap internal/gui/trayflap
	@go run build/icon/gen.go app 1024 internal/gui/icon-1024.png
	@go run build/icon/gen.go app 256 internal/gui/icon-256.png
	@rm -rf build/darwin/magpie.iconset && mkdir -p build/darwin/magpie.iconset
	@for s in 16 32 128 256 512; do \
		go run build/icon/gen.go app $$s build/darwin/magpie.iconset/icon_$${s}x$${s}.png; \
		go run build/icon/gen.go app $$((s*2)) build/darwin/magpie.iconset/icon_$${s}x$${s}@2x.png; \
	done
	@iconutil -c icns build/darwin/magpie.iconset -o build/darwin/magpie.icns && rm -rf build/darwin/magpie.iconset
	@# macOS 26 draws the Dock icon from AppIcon.icon (Xcode 26's actool) in every icon
	@# style: light, dark, and clear or tinted, where the bird's luminance takes the tint;
	@# the compiled Assets.car is kept in the tree so a release needn't have it
	@go run build/icon/gen.go glyph 1024 build/darwin/AppIcon.icon/Assets/magpie.png
	@rm -rf build/darwin/actool && mkdir -p build/darwin/actool
	@xcrun actool build/darwin/AppIcon.icon --compile build/darwin/actool --platform macosx \
		--minimum-deployment-target 11.0 --app-icon AppIcon --output-partial-info-plist build/darwin/actool/partial.plist >/dev/null
	@mv build/darwin/actool/Assets.car build/darwin/Assets.car && rm -rf build/darwin/actool

release: clean
	@$(MAKE) --no-print-directory build-release
	@mkdir -p dist
	@cp magpie dist/magpie-$(BUILD_OS)-$(BUILD_ARCH)
	@$(MAKE) --no-print-directory release-cli

release-cli: assets-pack
	@mkdir -p dist
	@$(OVERLAY) for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		echo "  $$os/$$arch (cli)"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build $$F -tags "nogui packedassets" -trimpath -ldflags="$(LDFLAGS)" -o dist/magpie-cli-$$os-$$arch . || exit 1; \
	done

# The desktop app for Linux links GTK 3 and WebKitGTK 4.1 through cgo, so it
# is built natively, one arch per machine.
release-linux: assets-pack
	@mkdir -p dist
	@echo "  linux/$(BUILD_ARCH) (app)"
	@go build -tags "$(TAGS) packedassets" -trimpath -ldflags="$(LDFLAGS)" -o dist/magpie-linux-$(BUILD_ARCH) .

# Build one OCI archive containing both Linux image variants.
# DOCKER_CONTEXT and BUILDX_BUILDER can select the Buildx builder.
DOCKER_IMAGE ?= mini-magpie:latest
DOCKER_ARCHIVE ?= dist/mini-magpie-linux-multi.oci.tar

docker-build:
	@mkdir -p "$$(dirname "$(DOCKER_ARCHIVE)")"
	docker buildx build --platform linux/arm64,linux/amd64 \
		--provenance=false --sbom=false -t "$(DOCKER_IMAGE)" \
		--output "type=oci,dest=$(DOCKER_ARCHIVE)" .

# Install skopeo and run `skopeo login docker.io` before publishing.
# Publish the existing archive with every architecture under one tag.
DOCKERHUB_IMAGE = docker.io/$(DOCKERHUB_NAMESPACE)/$(DOCKER_IMAGE)

docker-push:
	skopeo copy --all "oci-archive:$(DOCKER_ARCHIVE)" "docker://$(DOCKERHUB_IMAGE)"

docker-inspect:
	skopeo inspect --raw "docker://$(DOCKERHUB_IMAGE)"

clean:
	rm -rf magpie magpie.app dist .overlay internal/gui/assets.zip

# Development: the UI is served from internal/gui/assets and the window
# reloads itself when a file there is saved. With fswatch installed, the
# windows stay up and a Go change rebuilds and restarts only the backend
# behind them (build/dev.sh); without it, dev-once runs the app as one
# process. Uses its own ports so a running magpie keeps serving the agents.
DEV_ADDR ?= 127.0.0.1:3426
DEV_UI ?= 127.0.0.1:3427
DEV_BACKEND ?= 127.0.0.1:3428
DEV_CONTROL ?= 127.0.0.1:3429
dev:
	@if command -v fswatch >/dev/null; then \
	  MAGPIE_ADDR=$(DEV_ADDR) MAGPIE_DEV_UI=$(DEV_UI) MAGPIE_DEV_BACKEND=$(DEV_BACKEND) MAGPIE_DEV_CONTROL=$(DEV_CONTROL) build/dev.sh; \
	else $(MAKE) --no-print-directory dev-once; fi

dev-once:
	@go build -tags dev -o magpie-dev . && echo "  magpie-dev · UI from internal/gui/assets, reload on save · gateway $(DEV_ADDR)"
	@MAGPIE_ADDR=$(DEV_ADDR) MAGPIE_DEV_UI=$(DEV_UI) ./magpie-dev app
