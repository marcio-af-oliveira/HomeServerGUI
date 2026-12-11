BINARY_NAME := homeserver-ui
VERSION ?= $(shell git describe --tags --always)
BUILD_DIR := build/dist
WEB_DIR := web
CMD_DIR := ./cmd/homeserver-ui

GO := go
LDFLAGS := -s -w -X main.version=$(VERSION)
GO_BUILD_FLAGS := -trimpath -ldflags "$(LDFLAGS)"

all: build

.PHONY: all build frontend clean mod-tidy vet install test release

frontend:
	cd $(WEB_DIR) && (npm ci || npm install) && npm run build

build: frontend
	mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GO_BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 $(CMD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(GO_BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 $(CMD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 $(GO) build $(GO_BUILD_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-armv7 $(CMD_DIR)
	cd $(BUILD_DIR) && sha256sum $(BINARY_NAME)-linux-amd64 $(BINARY_NAME)-linux-arm64 $(BINARY_NAME)-linux-armv7 > checksums.txt

mod-tidy:
	$(GO) mod tidy

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

release: build

clean:
	rm -rf $(BUILD_DIR)

install: build
	install -D -m 0755 $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 /usr/local/bin/$(BINARY_NAME)
