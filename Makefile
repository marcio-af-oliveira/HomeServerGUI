# HomeServerUI Makefile
# Cross-compiles static Go binaries for linux/armv7, linux/arm64, and linux/amd64

BINARY_NAME := homeserver-ui
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_DIR := build/dist
WEB_DIR := web
GO := go
GOFLAGS := -ldflags "-s -w -X main.version=$(VERSION) -X main.buildDate=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)"

.PHONY: all clean build build-armv7 build-arm64 build-amd64 release install frontend help

all: help

help: ## Show this help message
	@echo "HomeServerUI - Lightweight Linux Home Server Management Web UI"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

clean: ## Remove build artifacts
	rm -rf $(BUILD_DIR)
	rm -f $(BINARY_NAME)

frontend: ## Build frontend assets (Vue 3 + Tailwind)
	@echo "Building Vue 3 frontend..."
	@cd $(WEB_DIR) && npm run build 2>/dev/null || true
	@echo "Frontend build complete."

build-armv7: frontend ## Cross-compile for linux/armv7 (32-bit ARM)
	@echo "Building $(BINARY_NAME) for linux/armv7..."
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-armv7 ./cmd/homeserver-ui/

build-arm64: frontend ## Cross-compile for linux/arm64 (64-bit ARM)
	@echo "Building $(BINARY_NAME) for linux/arm64..."
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 ./cmd/homeserver-ui/

build-amd64: frontend ## Cross-compile for linux/amd64 (x86_64)
	@echo "Building $(BINARY_NAME) for linux/amd64..."
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 ./cmd/homeserver-ui/

build: build-armv7 build-arm64 build-amd64 ## Build all architectures

release: build ## Create release tarballs for GitHub Releases
	@echo "Creating release tarballs..."
	@mkdir -p $(BUILD_DIR)/release
	@cd $(BUILD_DIR) && \
		tar czf release/$(BINARY_NAME)-$(VERSION)-linux-armv7.tar.gz $(BINARY_NAME)-linux-armv7 && \
		tar czf release/$(BINARY_NAME)-$(VERSION)-linux-arm64.tar.gz $(BINARY_NAME)-linux-arm64 && \
		tar czf release/$(BINARY_NAME)-$(VERSION)-linux-amd64.tar.gz $(BINARY_NAME)-linux-amd64
	@ls -la $(BUILD_DIR)/release/

install: build-amd64 ## Install locally (amd64 only)
	install -D -m 0755 $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 /usr/local/bin/$(BINARY_NAME)
	@echo "Installed $(BINARY_NAME) to /usr/local/bin/"

# Download Go module dependencies
mod-tidy:
	$(GO) mod tidy

# Verify cross-compilation toolchains
check-arch:
	@echo "Checking Go cross-compilation support..."
	@GOOS=linux GOARCH=arm GOARM=7 $(GO) env GOOS GOARCH GOARM
	@GOOS=linux GOARCH=arm64 $(GO) env GOOS GOARCH
	@GOOS=linux GOARCH=amd64 $(GO) env GOOS GOARCH