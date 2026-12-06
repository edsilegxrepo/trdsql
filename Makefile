# ==================================================
# Build, Quality & Test Orchestration (delegated to build_go.sh)
# ==================================================

BUILD_GO    := ../../private/devops/build_tasks/build_go.sh
BUILD_LIB   := ../../private/devops/build_tasks/lib
BUILD_FLAGS ?=

# Test and build customization overrides (e.g. make test TEST_RUN=TestCSV TEST_FLAGS=-v)
CGO_ENABLED ?= 1
TEST_PKGS   ?= ./...
TEST_RUN    ?=
TEST_FLAGS  ?=
TAGS        ?= sqlite_math_functions

GO_TEST_RUN  = $(if $(TEST_RUN),-run "$(TEST_RUN)",)
GO_TEST_ARGS = -count=1 $(GO_TEST_RUN) $(TEST_FLAGS)

ifeq ($(OS),Windows_NT)
	SHELL := bash
	ZIG_TARGET ?= x86_64-windows-gnu
else
	SHELL := /bin/bash
	ZIG_TARGET ?= x86_64-linux-gnu.2.28
endif

ifeq ($(CGO_ENABLED),1)
	CGO_ENV := CGO_ENABLED=1 CC="zig cc -target $(ZIG_TARGET)" CXX="zig c++ -target $(ZIG_TARGET)"
	WSL_CGO_ENV := CGO_ENABLED=1 CC="zig cc" CXX="zig c++"
else
	CGO_ENV := CGO_ENABLED=0
	WSL_CGO_ENV := CGO_ENABLED=0
endif

.DEFAULT_GOAL := help

.PHONY: all build release pkg verify clean lint update check install \
        test test-unit test-short test-race test-linux test-cover test-coverage test-bench \
        help help-build

all: build

# Compile binary for current platform (reads build.json)
build:
	@bash $(BUILD_GO) --compile-only $(BUILD_FLAGS)

# Full audit, Windows + Linux builds, archives/RPM/DEB, checksums, and package verification
release:
	@bash $(BUILD_GO) --all-platform --all-pkg --verify-pkg $(BUILD_FLAGS)

# Build release archive and checksums for current/target platform
pkg:
	@bash $(BUILD_GO) --archive --verify-pkg $(BUILD_FLAGS)

# Verify built distribution packages and checksums
verify:
	@bash $(BUILD_GO) --verify-pkg $(BUILD_FLAGS)

# Clean module build/package outputs and local test/coverage artifacts
clean:
	@bash $(BUILD_GO) --clean $(BUILD_FLAGS)
	@rm -rf trdsql trdsql.exe dist/ coverage.out coverage.html

# Run go mod tidy, gofumpt, go vet, golangci-lint, govulncheck, and gosec
lint:
	@bash $(BUILD_GO) --lint-only $(BUILD_FLAGS)

# Update Go modules and run full quality audit
update:
	@bash $(BUILD_GO) --lint-only --update-modules $(BUILD_FLAGS)

# Run full lint/security audit and default tests
check: lint test

# Install binary into GOPATH/bin
install:
	@$(CGO_ENV) go install -tags $(TAGS) ./cmd/trdsql

test: test-unit

# Run unit tests (defaults to CGO_ENABLED=1 with zig cc matching build.json)
test-unit:
	@echo "[+] Running Go unit tests (CGO_ENABLED=$(CGO_ENABLED))"
	@$(CGO_ENV) go test -tags $(TAGS) $(GO_TEST_ARGS) $(TEST_PKGS)

# Run fast pure-Go unit tests in short mode
test-short:
	@echo "[+] Running fast Go unit tests (-short)"
	@CGO_ENABLED=0 go test -short $(GO_TEST_ARGS) $(TEST_PKGS)

# Run Go race detector using zig cc (delegates to WSL on Windows; native on Linux)
test-race:
	@echo "[+] Running Go race detector tests with zig cc"
ifeq ($(OS),Windows_NT)
	@source $(BUILD_LIB)/pkg_wsl.sh && run_in_wsl "$$(pwd)" env CGO_ENABLED=1 CC="zig cc" CXX="zig c++" go test -race -tags $(TAGS) $(GO_TEST_ARGS) $(TEST_PKGS)
else
	@CGO_ENABLED=1 CC="zig cc" CXX="zig c++" go test -race -tags $(TAGS) $(GO_TEST_ARGS) $(TEST_PKGS)
endif

# Run Go unit tests on Linux (delegates to WSL on Windows; native on Linux)
test-linux:
	@echo "[+] Running Linux Go unit tests (CGO_ENABLED=$(CGO_ENABLED))"
ifeq ($(OS),Windows_NT)
	@source $(BUILD_LIB)/pkg_wsl.sh && run_in_wsl "$$(pwd)" env $(WSL_CGO_ENV) go test -tags $(TAGS) $(GO_TEST_ARGS) $(TEST_PKGS)
else
	@$(WSL_CGO_ENV) go test -tags $(TAGS) $(GO_TEST_ARGS) $(TEST_PKGS)
endif

# Run Go test suite with coverage via build_go.sh
test-cover:
	@bash $(BUILD_GO) --testsuite $(BUILD_FLAGS)

# Generate coverage.out summary and coverage.html report
test-coverage:
	@echo "[+] Generating Go coverage profile and HTML report"
	@$(CGO_ENV) go test -tags $(TAGS) -coverprofile=coverage.out $(GO_TEST_ARGS) $(TEST_PKGS)
	@go tool cover -func=coverage.out | tail -n 1
	@go tool cover -html=coverage.out -o coverage.html

# Run Go benchmarks with allocation metrics
test-bench:
	@echo "[+] Running Go benchmarks"
	@$(CGO_ENV) go test -run=^$$ -bench=$(if $(TEST_RUN),$(TEST_RUN),.) -benchmem $(TEST_FLAGS) $(TEST_PKGS)

help:
	@printf "Build & Quality Targets (via build_go.sh):\n"
	@printf "  make build          Compile binary for current OS (BUILD_FLAGS= for extras)\n"
	@printf "  make release        Lint, build Windows + Linux, package ZIP/TAR/DEB/RPM, verify\n"
	@printf "  make pkg            Build release archive and checksums via build_go.sh\n"
	@printf "  make verify         Verify built distribution packages and SHA256 checksums\n"
	@printf "  make lint           Run go mod tidy, gofumpt, go vet, golangci-lint, govulncheck, gosec\n"
	@printf "  make update         Update Go modules and run full quality audit\n"
	@printf "  make clean          Clean module build/package outputs and local test artifacts\n"
	@printf "  make check          Run lint + default test suite\n"
	@printf "  make install        Install trdsql binary into GOPATH/bin\n"
	@printf "  make help-build     Show full build_go.sh CLI reference\n\n"
	@printf "Test Targets (overrides: CGO_ENABLED=1 TEST_PKGS=./... TEST_RUN= TEST_FLAGS=):\n"
	@printf "  make test           Alias for test-unit\n"
	@printf "  make test-unit      Run unit tests\n"
	@printf "  make test-short     Run fast unit tests with -short\n"
	@printf "  make test-race      Run Go -race tests with zig cc (via WSL on Windows)\n"
	@printf "  make test-linux     Run Linux Go unit tests (via WSL on Windows)\n"
	@printf "  make test-cover     Run build_go.sh --testsuite (go test -v -cover ./...)\n"
	@printf "  make test-coverage  Generate coverage.out and coverage.html\n"
	@printf "  make test-bench     Run Go benchmarks with -benchmem\n"

help-build:
	@bash $(BUILD_GO) --help
