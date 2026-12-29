.PHONY: build install test vet staticcheck lint clean test-coverage schema-fixture eval notices notices-check

BIN := paperless-ngx-mcp-code-mode
PKG := ./cmd/paperless-ngx-mcp-code-mode

# Version from the latest git tag, without the leading "v" (matches GoReleaser's {{.Version}}).
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
# Not GOBIN: tools like mise export GOBIN, which would silently override this default.
INSTALL_DIR ?= $(HOME)/.local/bin
# The paperless-ngx API version the fixture is recorded at (the Accept header's version=N).
API_VERSION ?= 10
# The image the fixture is generated from and the integration tests run.
PAPERLESS_IMAGE := $(shell sed -n 's/^const Image = "\(.*\)"$$/\1/p' internal/paperlesstest/paperlesstest.go)
# Docker if it's installed, otherwise Apple's container CLI.
CONTAINER ?= $(shell command -v docker >/dev/null 2>&1 && echo docker || echo container)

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

# Generate testdata/schema.json from the pinned paperless-ngx image (paperlesstest.Image),
# with Docker or Apple's container CLI. spectacular's trailing newline is dropped, so the file is exactly
# what a running container serves. See testdata/README.md.
schema-fixture:
	@$(CONTAINER) run --rm -e PAPERLESS_SECRET_KEY=schema-fixture-only \
		--entrypoint python3 -w /usr/src/paperless/src $(PAPERLESS_IMAGE) \
		manage.py spectacular --format openapi-json --api-version $(API_VERSION) \
		| perl -pe 'chomp if eof' > testdata/schema.json.tmp && \
	grep -q '"openapi"' testdata/schema.json.tmp && \
	grep -q '"version": "[^"]*($(API_VERSION))"' testdata/schema.json.tmp && \
	mv testdata/schema.json.tmp testdata/schema.json || { rm -f testdata/schema.json.tmp; echo "schema-fixture: generation or check failed" >&2; exit 1; }
	@echo "wrote testdata/schema.json from $(PAPERLESS_IMAGE)"

# Regenerate THIRD_PARTY_NOTICES.txt, the licences of what is linked into the release binaries
# (internal/notices). Run it after changing dependencies or the Go version. `make test` checks it too.
notices:
	go run ./internal/notices

notices-check:
	go run ./internal/notices -check

# Run the eval suite against real agents (costs model tokens; see eval/README.md).
# Narrow it with EVAL_ARGS, for example EVAL_ARGS='-agents haiku -tasks count-invoices-2025 -repeat 1'.
eval:
	go run ./eval $(EVAL_ARGS)

# Remove build artifacts
clean:
	rm -f $(BIN) coverage.out
	rm -rf dist/
