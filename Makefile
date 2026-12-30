.PHONY: lib fmt fmt-check tidy tidy-check mod-verify test race vet build diff-check ci check

GOFMT_PATHS := cmd apps internal lib/agent lib/analysis lib/capture lib/codexcli lib/content lib/delivery lib/discovery lib/experience lib/rendering lib/solutionpacks lib/solutionpacks/b2b-catalog lib/quality
GO_MODULES := . lib/agent lib/analysis lib/capture lib/codexcli lib/content lib/delivery lib/discovery lib/experience lib/rendering lib/solutionpacks lib/solutionpacks/b2b-catalog lib/quality

# Pull easyadmin and its nested submodules to the latest main, then record HEAD in lib.lock.
lib:
	@set -eu; \
	if [ ! -e lib/easyadmin/.git ]; then \
		echo '==> clone: lib/easyadmin'; \
		git clone https://github.com/iotames/easyadmin.git lib/easyadmin; \
	fi; \
	if git -C lib/easyadmin status --porcelain --untracked-files=no | grep -q .; then \
		echo 'lib/easyadmin has uncommitted changes; refusing to sync'; \
		exit 1; \
	fi; \
	echo '==> pull: lib/easyadmin'; \
	git -C lib/easyadmin pull --ff-only origin main; \
	git -C lib/easyadmin submodule update --init --recursive; \
	printf '%s lib/easyadmin\n' $$(git -C lib/easyadmin rev-parse HEAD) > lib.lock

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

# Windows 下 PowerShell/cmd 只按 .exe 查找可执行文件，构建产物名跟随平台。
EXE_SUFFIX :=
ifeq ($(OS),Windows_NT)
EXE_SUFFIX := .exe
endif

build:
	@mkdir -p bin
	go build -trimpath -o bin/sitecreator$(EXE_SUFFIX) ./cmd/sitecreator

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
ci: fmt-check tidy-check mod-verify vet test race build diff-check

check: ci
