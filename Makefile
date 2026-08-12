VERSION ?= 0.1.0
LDFLAGS := -X github.com/vessica-labs/vessica-harness/internal/version.Version=$(VERSION)

.PHONY: build install fmt-check test test-race vet plugin-check smoke verify ci clean

build:
	go build -ldflags "$(LDFLAGS)" -o harness ./cmd/harness

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/harness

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
		./harness -C "$$tmp" init >/dev/null; \
		./harness -C "$$tmp" inspect --json >/dev/null; \
		./harness -C "$$tmp" upgrade --dry-run --json >/dev/null; \
		./harness -C "$$tmp" run --dry-run --json "smoke test" >/dev/null

verify: fmt-check vet test test-race build plugin-check smoke

ci: fmt-check vet test test-race build smoke

clean:
	rm -f harness
