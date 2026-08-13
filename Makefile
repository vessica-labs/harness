VERSION ?= 0.2.0
LDFLAGS := -X github.com/vessica-labs/harness/internal/version.Version=$(VERSION)
HARNESS_DEV_DATA_HOME := $(if $(XDG_DATA_HOME),$(XDG_DATA_HOME),$(HOME)/.local/share)
HARNESS_DEV_INSTALL_ROOT ?= $(HARNESS_DEV_DATA_HOME)/vessica-harness/$(VERSION)
PLUGIN_ROOT := internal/plugin/assets/vessica-harness

.PHONY: build install install-plugin-dev fmt-check test test-race vet plugin-check smoke verify ci clean

build:
	go build -ldflags "$(LDFLAGS)" -o harness ./cmd/harness

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/harness

install-plugin-dev:
	@mkdir -p "$(HARNESS_DEV_INSTALL_ROOT)"
	@go build -ldflags "$(LDFLAGS)" -o "$(HARNESS_DEV_INSTALL_ROOT)/harness.tmp" ./cmd/harness
	@chmod 0755 "$(HARNESS_DEV_INSTALL_ROOT)/harness.tmp"
	@mv "$(HARNESS_DEV_INSTALL_ROOT)/harness.tmp" "$(HARNESS_DEV_INSTALL_ROOT)/harness"
	@python3 scripts/update-plugin-cachebuster.py "$(PLUGIN_ROOT)"
	@codex plugin marketplace list | awk 'NR > 1 {print $$1}' | grep -qx 'vessica-harness-dev' || codex plugin marketplace add .
	@codex plugin add vessica-harness@vessica-harness-dev --json
	@"$(HARNESS_DEV_INSTALL_ROOT)/harness" version --json

fmt-check:
	@test -z "$$(gofmt -l $$(find cmd internal -name '*.go' -type f))" || \
		(printf '%s\n' 'Go files need gofmt:'; gofmt -l $$(find cmd internal -name '*.go' -type f); exit 1)

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

plugin-check:
	python3 scripts/validate-assets.py
	@if command -v claude >/dev/null 2>&1; then claude plugin validate --strict internal/plugin/assets/vessica-harness; fi

smoke: build
	@tmp="$$(mktemp -d)"; \
		trap 'rm -rf "$$tmp"' EXIT; \
		printf 'module example.test/training\n\ngo 1.25\n' > "$$tmp/go.mod"; \
		./harness -C "$$tmp" setup context --json >/dev/null; \
		./harness version --json >/dev/null; \
		./harness run --help >/dev/null; \
		! ./harness init >/dev/null 2>&1; \
		! ./harness plugin install codex >/dev/null 2>&1

verify: fmt-check vet test test-race build plugin-check smoke

ci: fmt-check vet test test-race build smoke

clean:
	rm -f harness
