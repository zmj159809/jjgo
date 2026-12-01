.DEFAULT_GOAL := help

BUILD_DIR  := build
BUILD_TAGS := mygo_nowebview

ifeq ($(OS),Windows_NT)
	SHELL       := cmd.exe
	EXE         := .exe
	GUI_LDFLAGS := -H=windowsgui -s -w
else
	EXE         :=
	GUI_LDFLAGS := -s -w
endif

BINARY := $(BUILD_DIR)/jjgo$(EXE)

.PHONY: help build build-gui release package run test test-core test-jj test-ui vet check clean

help:
	@echo Available targets:
	@echo   make build       Build native binary to $(BINARY)
	@echo   make build-gui   Build Windows GUI binary without console window
	@echo   make release     Alias for build-gui
	@echo   make package     Package app via go tool mygo build
	@echo   make run         Run app in development mode
	@echo   make test        Run all Go tests
	@echo   make test-core   Run core unit tests (config/i18n/theme/preview/review/workspace)
	@echo   make test-jj     Run Jujutsu CLI integration tests
	@echo   make test-ui     Run headless UI regression tests
	@echo   make vet         Run MyGo UI lifetime static checks
	@echo   make check       Run vet, test, and build
	@echo   make clean       Remove build artifacts

build:
	go build -tags $(BUILD_TAGS) -o $(BINARY) .

build-gui:
	go build -tags $(BUILD_TAGS) -ldflags "$(GUI_LDFLAGS)" -o $(BINARY) .

release: build-gui

package:
	go tool mygo build

run:
	go run -tags $(BUILD_TAGS) .

test:
	go test -v ./...

test-core:
	go test -v ./internal/config/... ./internal/i18n/... ./internal/theme/... ./internal/preview/... ./internal/review/... ./internal/workspace/...

test-jj:
	go test -v ./internal/jj/...

test-ui:
	go test -v ./internal/uiapp/... .

vet:
	go tool mygo vet .

check: vet test build

clean:
ifeq ($(OS),Windows_NT)
	@if exist "$(BUILD_DIR)" rmdir /s /q "$(BUILD_DIR)"
else
	rm -rf $(BUILD_DIR)
endif
