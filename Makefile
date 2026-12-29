.DEFAULT_GOAL := help

BUILD_DIR   := build
RELEASE_DIR := $(BUILD_DIR)/release
BUILD_TAGS  := mygo_nowebview
RELEASE_ENV_FILE ?= .env.release.local
MACOS_RELEASE_DIR ?=
VERSION     ?=
PLATFORM    ?=

ifeq ($(OS),Windows_NT)
	SHELL            := cmd.exe
	EXE              := .exe
	GUI_LDFLAGS      := -H=windowsgui -s -w
	BUILD_OS         := windows
	NATIVE_BUILD_DIR := build-win
else
	EXE              :=
	GUI_LDFLAGS      := -s -w
	UNAME_S          := $(shell uname -s)
	ifeq ($(UNAME_S),Darwin)
		BUILD_OS := darwin
	else
		BUILD_OS := linux
	endif
	NATIVE_BUILD_DIR := build-$(BUILD_OS)
endif

BINARY      := $(NATIVE_BUILD_DIR)/jjgo$(EXE)
DIST_BINARY := $(BUILD_DIR)/jjgo$(EXE)

.PHONY: help build build-gui release release-signed release-all release-portable package run test test-fast test-slow test-slow-core test-slow-jj test-slow-ui test-core test-jj test-ui docs-assets vet check clean

define HELP_TEXT_EN
Available targets:
  make build             Build native binary to $(BINARY)$(if $(filter Windows_NT,$(OS)), and copy to $(DIST_BINARY))
  make build-gui         Build Windows GUI binary without console window$(if $(filter Windows_NT,$(OS)), (copy to $(DIST_BINARY)))
  make release           Build GitHub Release artifacts in $(RELEASE_DIR) (installer + portable archive + SHA256SUMS)
  make release-signed    Build signed GitHub Release artifacts using $(RELEASE_ENV_FILE) or env key (fails if unsigned)
                         MACOS_RELEASE_DIR= imports native macOS artifacts for selected darwin targets
  make release-all       Build and sign all desktop releases on Linux or Windows via SSH (MACOS_SSH=user@mac or alias mac)
                         Mac Go caches are reused by default. Set MACOS_KEEP_CACHE=0 to use temporary caches.
  make release-portable  Build GitHub Release portable archive + SHA256SUMS without Windows NSIS installer
  make package           Package raw platform outputs via go tool mygo build (supports VERSION= / PLATFORM=)
  make run               Run app in development mode
  make test              Run all Go tests (fast + slow)
  make test-fast         Run fast unit and headless UI tests (skips _Slow integration tests)
  make test-slow         Run only marked _Slow integration tests
  make test-slow-core    Run marked _Slow tests in review/workspace packages
  make test-slow-jj      Run marked _Slow tests in internal/jj
  make test-slow-ui      Run marked _Slow tests in internal/uiapp
  make test-core         Run core unit tests (config/i18n/theme/preview/review/workspace/github/updater/release)
  make test-jj           Run Jujutsu CLI integration tests
  make test-ui           Run headless UI regression tests
  make docs-assets       Regenerate docs screenshots and GIF demos from ui.Tester
  make vet               Run MyGo UI lifetime static checks
  make check             Run vet, test, and build
  make clean             Remove build artifacts
endef

define HELP_TEXT_ZH
可用目标：
  make build             构建本机二进制到 $(BINARY)$(if $(filter Windows_NT,$(OS)), 并复制到 $(DIST_BINARY))
  make build-gui         构建无控制台窗口的 Windows GUI 二进制$(if $(filter Windows_NT,$(OS)),（并复制到 $(DIST_BINARY)）)
  make release           在 $(RELEASE_DIR) 生成 GitHub Release 产物（安装包 + 便携压缩包 + SHA256SUMS）
  make release-signed    使用 $(RELEASE_ENV_FILE) 或环境变量私钥生成带签名更新清单的 Release 产物（未签名时报错）
                         MACOS_RELEASE_DIR= 指定要合并签名的 macOS 原生产物目录（需在 PLATFORM 中选择 darwin 目标）
  make release-all       在 Linux 或 Windows 上通过 SSH 构建并签名三端发布包（MACOS_SSH=用户@Mac 或默认别名 mac）
                         默认复用 Mac 上的 Go 编译和模块缓存。设置 MACOS_KEEP_CACHE=0 使用临时缓存。
  make release-portable  生成不含 Windows NSIS 安装包的便携压缩包与 SHA256SUMS
  make package           通过 go tool mygo build 打包各平台原始产物（支持 VERSION= / PLATFORM=）
  make run               以开发模式运行应用
  make test              运行全部 Go 测试（快速 + 慢速）
  make test-fast         运行快速单元测试与无头 UI 测试（跳过 _Slow 集成测试）
  make test-slow         仅运行标记为 _Slow 的集成测试
  make test-slow-core    运行 review/workspace 包中的 _Slow 测试
  make test-slow-jj      运行 internal/jj 中的 _Slow 测试
  make test-slow-ui      运行 internal/uiapp 中的 _Slow 测试
  make test-core         运行核心单元测试（config/i18n/theme/preview/review/workspace/github/updater/release）
  make test-jj           运行 Jujutsu CLI 集成测试
  make test-ui           运行无头 UI 回归测试
  make docs-assets       用 ui.Tester 重新生成文档截图与 GIF 演示
  make vet               运行 MyGo UI 生命周期静态检查
  make check             依次运行 vet、test 与 build
  make clean             删除构建产物
endef

# 语言检测（仅 help 时延迟求值）：Windows 读取首选界面语言注册表（避免 PowerShell 5.1 在 chcp 65001 下误报 en-US），其他平台读取 LC_ALL/LC_MESSAGES/LANG。
ifeq ($(OS),Windows_NT)
HELP_LANG = $(lastword $(shell reg query "HKCU\Control Panel\Desktop" /v PreferredUILanguages))
else
HELP_LANG = $(firstword $(LC_ALL) $(LC_MESSAGES) $(LANG))
endif
IS_ZH = $(filter zh%,$(HELP_LANG))

help:
	$(info $(if $(IS_ZH),$(HELP_TEXT_ZH),$(HELP_TEXT_EN)))
	@:
build:
	go build -tags "$(BUILD_TAGS)" -o "$(BINARY)" .
ifeq ($(OS),Windows_NT)
	if not exist "$(subst /,\,$(BUILD_DIR))" mkdir "$(subst /,\,$(BUILD_DIR))"
	copy /Y "$(subst /,\,$(BINARY))" "$(subst /,\,$(DIST_BINARY))" >nul
endif

build-gui:
	go build -tags "$(BUILD_TAGS)" -ldflags "$(GUI_LDFLAGS)" -o "$(BINARY)" .
ifeq ($(OS),Windows_NT)
	if not exist "$(subst /,\,$(BUILD_DIR))" mkdir "$(subst /,\,$(BUILD_DIR))"
	copy /Y "$(subst /,\,$(BINARY))" "$(subst /,\,$(DIST_BINARY))" >nul
endif

release:
	go run ./scripts/release -build-dir "$(BUILD_DIR)" -out "$(RELEASE_DIR)" -tags "$(BUILD_TAGS)" $(if $(VERSION),-version "$(VERSION)") $(if $(PLATFORM),-platform "$(PLATFORM)")

release-signed:
	go run ./scripts/release -env-file "$(RELEASE_ENV_FILE)" -require-signing $(if $(MACOS_RELEASE_DIR),-macos-release-dir "$(MACOS_RELEASE_DIR)") -build-dir "$(BUILD_DIR)" -out "$(RELEASE_DIR)" -tags "$(BUILD_TAGS)" $(if $(VERSION),-version "$(VERSION)") $(if $(PLATFORM),-platform "$(PLATFORM)")

release-all:
	go run ./scripts/release -macos-ssh -env-file "$(RELEASE_ENV_FILE)" -require-signing -build-dir "$(BUILD_DIR)" -out "$(RELEASE_DIR)" -tags "$(BUILD_TAGS)" -platform linux/amd64,windows/amd64,darwin/arm64

release-portable:
	go run ./scripts/release -skip-installer -build-dir "$(BUILD_DIR)" -out "$(RELEASE_DIR)" -tags "$(BUILD_TAGS)" $(if $(VERSION),-version "$(VERSION)") $(if $(PLATFORM),-platform "$(PLATFORM)")

package:
	go run ./scripts/release -package-only -build-dir "$(BUILD_DIR)" -tags "$(BUILD_TAGS)" $(if $(VERSION),-version "$(VERSION)") $(if $(PLATFORM),-platform "$(PLATFORM)")

run:
	go run -tags "$(BUILD_TAGS)" .

test:
	go test -v ./...

test-fast:
	go test -short ./...

test-slow:
	go test -v -parallel 8 -timeout 5m -run _Slow ./...

test-slow-core:
	go test -v -parallel 8 -timeout 3m -run _Slow ./internal/review/... ./internal/workspace/...

test-slow-jj:
	go test -v -parallel 8 -timeout 3m -run _Slow ./internal/jj/...

test-slow-ui:
	go test -v -parallel 8 -timeout 5m -run _Slow ./internal/uiapp/...

test-core:
	go test -v ./internal/config/... ./internal/i18n/... ./internal/theme/... ./internal/preview/... ./internal/review/... ./internal/workspace/... ./internal/github/... ./internal/updater/... ./scripts/release/...

test-jj:
	go test -v ./internal/jj/...

test-ui:
	go test -v ./internal/uiapp/... .

docs-assets:
ifeq ($(OS),Windows_NT)
	set "JJGO_CAPTURE_DOCS=1" && go test ./internal/uiapp -run "^TestGenerateDocsAssets$$" -count=1 -v
else
	JJGO_CAPTURE_DOCS=1 go test ./internal/uiapp -run "^TestGenerateDocsAssets$$" -count=1 -v
endif

vet:
	go tool mygo vet .

check: vet test build

clean:
ifeq ($(OS),Windows_NT)
	@if exist "$(BUILD_DIR)" rmdir /s /q "$(BUILD_DIR)"
	@if exist "$(NATIVE_BUILD_DIR)" rmdir /s /q "$(NATIVE_BUILD_DIR)"
else
	rm -rf -- "$(BUILD_DIR)" "$(NATIVE_BUILD_DIR)"
endif
