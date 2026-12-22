.PHONY: submodules submodule-check fmt fmt-check tidy tidy-check mod-verify test race vet build diff-check ci check

GOFMT_PATHS := cmd apps internal lib/agent lib/experience
GO_MODULES := . lib/agent lib/experience

submodules:
	git submodule update --init --recursive

# Fail when a recursive submodule is missing or differs from the SHA pinned by Git.
submodule-check:
	@set -eu; status="$$(git submodule status --recursive)"; \
	printf '%s\n' "$$status"; \
	if printf '%s\n' "$$status" | grep -Eq '^[-+U]'; then \
		echo "Submodule checkout does not match the repository-pinned revisions."; \
		exit 1; \
	fi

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

# Developer maintenance command; unlike tidy-check, this intentionally edits module files.
tidy:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> go mod tidy: $$module"; \
		(cd "$$module" && go mod tidy); \
	done

# Read-only check: go mod tidy -diff prints a patch and fails without modifying files.
tidy-check:
	@set -eu; for module in $(GO_MODULES); do \
		echo "==> verify module metadata: $$module"; \
		(cd "$$module" && go mod tidy -diff); \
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

# Check the committed patch itself and, on PRs/feature branches, the full diff from main.
# The latter requires Actions checkout to fetch full history.
diff-check:
	@set -eu; \
	git show --check --oneline HEAD; \
	if git show-ref --verify --quiet refs/remotes/origin/main; then \
		base="$$(git merge-base origin/main HEAD)"; \
		git diff --check "$${base}...HEAD"; \
	fi

# The local command and CI invoke exactly the same ordered quality gates.
ci: submodule-check fmt-check tidy-check mod-verify vet test race build diff-check

check: ci
