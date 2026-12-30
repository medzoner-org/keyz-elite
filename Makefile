TAGS := production,webkit2_41
LDFLAGS = -ldflags "-X keyz-elite-400/internal/buildinfo.version=$$VERSION"
GO_DIRS := cmd frontend internal
GO_FILES := $(shell find $(GO_DIRS) -name node_modules -prune -o -name '*.go' -print)
export VERSION
APPIMAGE_OUTPUT ?= bin
export APPIMAGE_OUTPUT APPIMAGE_RUNTIME APPIMAGE_MKSQUASHFS APPIMAGE_MKSQUASHFS_SHA256

.PHONY: check-version all deps ui build cli cli-macos desktop-macos cli-windows desktop-windows installer-windows windows-shared windows windows-stop windows-keyboard deb appdir appimage test test-evdev-trial-guards e2e lint fmt check
all: check

deps:
	go mod download
	npm --prefix frontend ci --no-audit --no-fund

ui:
	npm --prefix frontend run build

# The version is passed to the linker: refuse anything which could add a flag.
check-version:
	@case "$$VERSION" in *[!0-9A-Za-z.+~-]*) echo "Invalid VERSION" >&2; exit 2 ;; esac

build: check-version ui cli
	go build -mod=readonly -trimpath $(LDFLAGS) -buildmode=pie -tags $(TAGS) -o bin/keyz-desktop ./cmd/desktop

cli: check-version
	go build -mod=readonly -trimpath $(LDFLAGS) -o bin/keyz ./cmd/cli

# Experimental.
cli-windows: check-version
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath $(LDFLAGS) -o bin/keyz.exe ./cmd/cli

# On a Mac only: IOKit needs its SDK. Experimental, reads only.
# Unlike MACOSX_DEPLOYMENT_TARGET, these flags are part of the key of the Go cache.
cli-macos desktop-macos: export CGO_CFLAGS = -mmacosx-version-min=13.0
cli-macos desktop-macos: export CGO_LDFLAGS = -mmacosx-version-min=13.0
desktop-macos: export CGO_LDFLAGS += -framework UniformTypeIdentifiers
cli-macos: check-version
	GOOS=darwin CGO_ENABLED=1 go build -mod=readonly -trimpath $(LDFLAGS) -o bin/keyz-macos ./cmd/cli

desktop-macos: check-version ui
	GOOS=darwin CGO_ENABLED=1 go build -mod=readonly -trimpath $(LDFLAGS) -tags production -o bin/keyz-desktop-macos ./cmd/desktop
	sh packaging/macos/build-app.sh bin/keyz-desktop-macos "$$VERSION"

desktop-windows: check-version ui
	go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/windows/winres.json --out cmd/desktop/rsrc --arch amd64 \
		--product-version "$${VERSION:-0.0.0}" --file-version "$${VERSION:-0.0.0}"
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags "-H windowsgui -X keyz-elite-400/internal/buildinfo.version=$$VERSION" -tags production -o bin/keyz-desktop.exe ./cmd/desktop

installer-windows: cli-windows desktop-windows
	sh packaging/build-windows-installer.sh "$$VERSION"

# Windows in a virtual machine, see docs/windows.md.
windows-shared: cli-windows desktop-windows
	mkdir -p bin/windows
	@flock -n bin/windows.lock true || { echo "A trial is running." >&2; exit 1; }
	rm -rf bin/windows/running
	cp bin/keyz.exe bin/keyz-desktop.exe bin/windows/
	sed "s/$$/\r/" packaging/windows-vm/try.bat > bin/windows/try.bat

windows: windows-shared
	docker compose -f packaging/windows-vm/compose.yaml up -d
	@echo "Windows: http://127.0.0.1:8006"

windows-stop:
	docker compose -f packaging/windows-vm/compose.yaml stop

windows-keyboard: windows-shared
	packaging/windows-vm/try-keyboard.sh

deb: build
	sh packaging/build-deb.sh "$$VERSION"

appdir: build
	sh packaging/build-appimage.sh --stage-only "$$VERSION" bin

appimage:
	sh packaging/build-appimage.sh --build "$$VERSION" "$$APPIMAGE_OUTPUT" \
		"$$APPIMAGE_RUNTIME" "$$APPIMAGE_MKSQUASHFS" "$$APPIMAGE_MKSQUASHFS_SHA256"

test: ui test-evdev-trial-guards
	npm --prefix frontend test
	go test -mod=readonly -race -tags $(TAGS) ./...

test-evdev-trial-guards:
	KEYZ_HID_MODE=off go test -mod=readonly -race -tags keyz_evdev_trial \
		-run '^(TestHardwareTrialGuards|TestInterruptTrialStopsBeforeSecondWrite)$$' ./internal/evdevremap

e2e:
	npm --prefix frontend run test:e2e

lint: ui
	@test -z "$$(gofmt -l $(GO_FILES))" || (gofmt -l $(GO_FILES); exit 1)
	go vet -mod=readonly -tags $(TAGS) ./...
	GOOS=windows CGO_ENABLED=0 go vet -mod=readonly -tags production ./cmd/cli ./cmd/desktop ./internal/engine ./internal/hidraw ./internal/localprofile ./internal/macrolibrary ./internal/privatefile
	npm --prefix frontend run check
	npm --prefix frontend run lint

fmt:
	gofmt -w $(GO_FILES)
	npm --prefix frontend run format

check: lint test build
