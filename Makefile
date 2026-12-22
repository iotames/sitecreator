.PHONY: submodules fmt fmt-check tidy tidy-check mod-verify test race vet build ci check

GOFMT_PATHS := cmd apps internal lib/agent lib/experience
GO_MODULES := . lib/agent lib/experience

submodules:
	git submodule update --init --recursive

# Format Go sources. This target mutates files and should run before committing.
fmt:
	@find $(GOFMT_PATHS) -type f -name '*.go' -exec gofmt -w {} +

# Read-only formatting gate shared by local development and CI.
fmt-check:
	@unformatted="$$(find $(GOFMT_PATHS) -type f -name '*.go' -exec gofmt -l {} +)"; \
	if [ -n "$$unformatted" ]; then \
		printf 'Unformatted Go files:\n%s\n' "$$unformatted"; \
		printf '%s\n' "$$unformatted" | while IFS= read -r file; do gofmt -d "$$file"; done; \
		exit 1; \
	fi

tidy:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> go mod tidy: $$module"; \
		(cd "$$module" && go mod tidy); \
	done

# Fail with the exact patch when go.mod/go.sum are not already canonical.
tidy-check:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> verify module metadata: $$module"; \
		(cd "$$module" && go mod tidy && git diff --exit-code -- go.mod go.sum); \
	done

mod-verify:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> verify downloaded modules: $$module"; \
		(cd "$$module" && go mod verify); \
	done

test:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> tests: $$module"; \
		(cd "$$module" && go test -count=1 ./...); \
	done

race:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> race detector: $$module"; \
		(cd "$$module" && go test -race -count=1 ./...); \
	done

vet:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> go vet: $$module"; \
		(cd "$$module" && go vet ./...); \
	done

build:
	@mkdir -p bin
	go build -trimpath -o bin/sitecreator ./cmd/sitecreator

# Same complete gate locally and in CI.
ci: fmt-check tidy-check mod-verify test race vet build

check: ci
