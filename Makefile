.PHONY: build install test vet staticcheck lint clean test-coverage

BIN := paperless-ngx-mcp-code-mode
PKG := ./cmd/paperless-ngx-mcp-code-mode

# Version from the latest git tag, without the leading "v" (matches GoReleaser's {{.Version}}).
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
# Not GOBIN: tools like mise export GOBIN, which would silently override this default.
INSTALL_DIR ?= $(HOME)/.local/bin

# Build the binary (pure Go: a cgo dependency breaks the build)
build:
	CGO_ENABLED=0 go build -o $(BIN) $(PKG)

# Install into $(INSTALL_DIR) (default ~/.local/bin) with the version stamped in
install:
	CGO_ENABLED=0 GOBIN=$(INSTALL_DIR) go install -ldflags "-X main.version=$(VERSION)" $(PKG)

# Run tests (-race needs cgo, so CGO_ENABLED is left alone here)
test:
	go test -race ./...

# Run tests with coverage
test-coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

# Run go vet
vet:
	go vet ./...

# Run staticcheck
staticcheck:
	staticcheck ./...

# Run vet + staticcheck + test
lint: vet staticcheck test

# Remove build artifacts
clean:
	rm -f $(BIN) coverage.out
	rm -rf dist/
