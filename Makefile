GO_BUILD_PACKAGES := ./cmd/...
GO_BUILD_BINDIR :=./bin
API_COMPATIBILITY_REPO ?= .
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_TAG ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo "v0.0.0")
GIT_TREE_STATE ?= $(shell test -n "`git status --porcelain 2>/dev/null`" && echo "dirty" || echo "clean")
BUILD_DATE ?= $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')

GO_LD_EXTRAFLAGS := -X github.com/complytime/complyctl/internal/version.version="$(GIT_TAG)" \
                    -X github.com/complytime/complyctl/internal/version.gitTreeState=$(GIT_TREE_STATE) \
                    -X github.com/complytime/complyctl/internal/version.commit="$(GIT_COMMIT)" \
                    -X github.com/complytime/complyctl/internal/version.buildDate="$(BUILD_DATE)"

MAN_COMPLYCTL = docs/man/complyctl.md
MAN_COMPLYCTL_OUTPUT = docs/man/complyctl.1

COMPOSE ?= $(shell command -v podman-compose 2>/dev/null || echo "docker compose")

# Derive CONTAINER_ENGINE from COMPOSE to avoid cross-engine mismatches
# (e.g. docker compose creates containers, but podman ps cannot see them).
ifeq ($(findstring docker,$(COMPOSE)),docker)
CONTAINER_ENGINE ?= docker
else
CONTAINER_ENGINE ?= $(shell command -v podman 2>/dev/null || echo docker)
endif

.DEFAULT_GOAL := help

##@ Proto

proto: ## generate protobuf code (requires buf)
	@command -v buf >/dev/null 2>&1 && buf generate || \
		echo "Install buf: https://buf.build/docs/installation"

lint-proto: ## lint protobuf files with buf
	@command -v buf >/dev/null 2>&1 && buf lint || \
		echo "Install buf: https://buf.build/docs/installation"
.PHONY: lint-proto

##@ Mock Servers (for testing)

mock-registry: ## start mock OCI registry on port 8765
	go run ./cmd/mock-oci-registry

mock-registry-background: ## start mock OCI registry in background
	@go run ./cmd/mock-oci-registry & \
	echo "Mock registry PID: $$!"; \
	echo "Stop with: kill $$!"

test-e2e: build build-test-provider ## run full E2E tests (in-process mock registry + test provider)
	go test -tags=e2e -mod=vendor ./tests/e2e/... -v -count=1 -timeout 120s

test-behavioral: build build-test-provider build-behavioral-report ## run behavioral assessment and generate EvaluationLog + SARIF
	$(GO_BUILD_BINDIR)/behavioral-report \
		-binary $(GO_BUILD_BINDIR)/complyctl \
		-test-provider $(GO_BUILD_BINDIR)/complyctl-provider-test \
		-catalog governance/controls/complytime-controls.yaml \
		-artifact-uri governance/controls/complytime-controls.yaml \
		-out governance/reports
.PHONY: test-behavioral

test-integration: build build-test-provider ## run integration test (mock registry + test provider, shell-based)
	./tests/integration_test.sh
.PHONY: test-integration

test-cross-repo: build ## run cross-repo integration test (requires PROVIDERS_BIN_DIR and GITHUB_TOKEN)
ifndef PROVIDERS_BIN_DIR
	$(error PROVIDERS_BIN_DIR is not set. Set it to the directory containing complyctl-provider-ampel)
endif
	timeout 120 ./tests/cross-repo/cross_repo_integration_test.sh
.PHONY: test-cross-repo

test-cross-repo-evidence-mappings: ## run evidence-only fixtures (requires bash, jq, GNU coreutils)
	bash ./tests/cross-repo/evidence_test.sh
.PHONY: test-cross-repo-evidence-mappings

test-cross-repo-evidence: test-cross-repo-evidence-mappings ## run offline evidence/host regressions (requires bash, jq, GNU coreutils, cmp)
	bash ./tests/cross-repo/harness_test.sh
	COMPLYCTL_CROSS_REPO_INDEX_FIXTURE_TEST=1 bash ./tests/cross-repo/cross_repo_integration_test.sh
.PHONY: test-cross-repo-evidence

test-post-create-registration: ## run offline devcontainer bundle-registration regressions (requires bash, awk, grep, sed, GNU coreutils/findutils)
	bash ./tests/post_create_registration_test.sh
.PHONY: test-post-create-registration

test-schema-validation: ## validate EvaluationLog JSON/YAML against Gemara CUE schema (requires cue + scan output)
	./tests/schema-validation/validate.sh $(or $(SCAN_OUTPUT_DIR),.complytime/scan)
.PHONY: test-schema-validation

test-schema-validation-regression: ## test JSON/YAML schema discovery and failures (requires cue + jq)
	bash ./tests/schema-validation/validate_test.sh
.PHONY: test-schema-validation-regression

test-devcontainer: ## verify devcontainer Containerfile builds
	podman build -t complyctl-devcontainer-test .devcontainer/
	@echo "Containerfile builds successfully."
.PHONY: test-devcontainer

TIMEOUT := $(shell command -v timeout 2>/dev/null || command -v gtimeout 2>/dev/null || echo "")

test-homebrew: ## verify Homebrew formula builds and installs from HEAD (requires brew, macOS/Linux)
	@command -v brew >/dev/null 2>&1 || { echo "ERROR: brew not found. Install Homebrew first."; exit 1; }
	$(if $(TIMEOUT),$(TIMEOUT) 300) ./tests/homebrew_test.sh
.PHONY: test-homebrew

test-homebrew-formula-publication: ## verify formula publication credential scoping
	bash ./tests/homebrew_formula_publication_test.sh
.PHONY: test-homebrew-formula-publication

test-homebrew-publish: ## test Homebrew publishing offline (requires bash, python3, git, gh)
	bash ./tests/homebrew_publish_test.sh
.PHONY: test-homebrew-publish

ACCEPTANCE_COMPOSE = $(COMPOSE) -f tests/acceptance/compose.yaml --profile lifecycle

test-acceptance: build build-test-provider build-acceptance-test ## run container-based acceptance tests (requires podman-compose or docker compose)
	@$(ACCEPTANCE_COMPOSE) up --build -d || { $(ACCEPTANCE_COMPOSE) down -v ; exit 1 ; } ; \
	sut=$$($(CONTAINER_ENGINE) ps -aq --filter name=sut | head -1) ; \
	if [ -z "$$sut" ]; then \
		echo "ERROR: SUT container not found" ; \
		$(ACCEPTANCE_COMPOSE) down -v ; \
		exit 1 ; \
	fi ; \
	rc=$$($(CONTAINER_ENGINE) wait $$sut) ; \
	echo "=== seed logs ===" ; \
	$(ACCEPTANCE_COMPOSE) logs seed 2>&1 || true ; \
	echo "=== sut logs ===" ; \
	$(CONTAINER_ENGINE) logs $$sut ; \
	$(ACCEPTANCE_COMPOSE) down -v ; \
	exit $$rc
.PHONY: test-acceptance

test-acceptance-clean: ## tear down acceptance test containers and volumes
	$(ACCEPTANCE_COMPOSE) down -v --remove-orphans
.PHONY: test-acceptance-clean

VERIFICATION_COMPOSE = $(COMPOSE) -f tests/acceptance/compose.yaml --profile verification

# Compose derives volume names as <project>_<volume>. The project name
# defaults to the compose file's directory basename (acceptance) but can be
# overridden via COMPOSE_PROJECT_NAME; honor that so the stale-volume cleanup
# below matches the actual volumes regardless of project name.
COMPOSE_PROJECT ?= $(if $(COMPOSE_PROJECT_NAME),$(COMPOSE_PROJECT_NAME),acceptance)

test-acceptance-verify: build build-test-provider build-acceptance-test ## run verification acceptance tests (keyed cosign signing)
	@$(VERIFICATION_COMPOSE) down -v --remove-orphans 2>/dev/null || true ; \
	$(CONTAINER_ENGINE) volume rm -f $(COMPOSE_PROJECT)_verification-shared $(COMPOSE_PROJECT)_ctfe-config $(COMPOSE_PROJECT)_pki-material 2>/dev/null || true ; \
	$(CONTAINER_ENGINE) volume create $(COMPOSE_PROJECT)_pki-material ; \
	$(CONTAINER_ENGINE) build -q -f tests/acceptance/Dockerfile.generate-pki \
		-t localhost/acceptance-pki-gen:latest tests/acceptance/ ; \
	$(CONTAINER_ENGINE) run --rm -v $(COMPOSE_PROJECT)_pki-material:/pki \
		localhost/acceptance-pki-gen:latest ; \
	$(VERIFICATION_COMPOSE) up --build -d || { \
		echo "=== container status (up failed) ===" ; \
		$(CONTAINER_ENGINE) ps -a 2>&1 || true ; \
		echo "=== all verification service logs ===" ; \
		$(VERIFICATION_COMPOSE) logs 2>&1 || true ; \
		$(VERIFICATION_COMPOSE) down -v ; \
		exit 1 ; \
	} ; \
	sut=$$($(CONTAINER_ENGINE) ps -aq --filter name=verify-sut | head -1) ; \
	if [ -z "$$sut" ]; then \
		echo "ERROR: verify-sut container not found" ; \
		echo "=== container status ===" ; \
		$(CONTAINER_ENGINE) ps -a 2>&1 || true ; \
		echo "=== all verification service logs ===" ; \
		$(VERIFICATION_COMPOSE) logs 2>&1 || true ; \
		$(VERIFICATION_COMPOSE) down -v ; \
		exit 1 ; \
	fi ; \
	rc=$$($(CONTAINER_ENGINE) wait $$sut) ; \
	echo "=== container status ===" ; \
	$(CONTAINER_ENGINE) ps -a 2>&1 || true ; \
	echo "=== all verification service logs ===" ; \
	$(VERIFICATION_COMPOSE) logs 2>&1 || true ; \
	echo "=== verify-sut logs ===" ; \
	$(CONTAINER_ENGINE) logs $$sut ; \
	$(VERIFICATION_COMPOSE) down -v ; \
	exit $$rc
.PHONY: test-acceptance-verify

test-acceptance-verify-clean: ## tear down verification test containers and volumes
	$(VERIFICATION_COMPOSE) down -v --remove-orphans
.PHONY: test-acceptance-verify-clean

test-acceptance-all: ## run all acceptance tests (lifecycle + verification) with guaranteed teardown of both profiles
	@rc=0 ; \
	$(MAKE) test-acceptance || rc=$$? ; \
	$(MAKE) test-acceptance-verify || rc=$$? ; \
	echo "=== ensuring both acceptance profiles are torn down ===" ; \
	$(MAKE) test-acceptance-clean 2>/dev/null || true ; \
	$(MAKE) test-acceptance-verify-clean 2>/dev/null || true ; \
	exit $$rc
.PHONY: test-acceptance-all

##@ Compilation

all: clean vendor test-unit build ## compile from scratch
.PHONY: all

build: prep-build-dir ## compile
	go build -mod=vendor -o $(GO_BUILD_BINDIR)/ -ldflags="$(GO_LD_EXTRAFLAGS)" $(GO_BUILD_PACKAGES)
.PHONY: build

build-test-provider: prep-build-dir ## build test provider for E2E tests
	go build -mod=vendor -o $(GO_BUILD_BINDIR)/complyctl-provider-test ./cmd/test-provider
.PHONY: build-test-provider

build-acceptance-test: prep-build-dir ## compile acceptance test binary
	go test -c -tags=acceptance -mod=vendor -o $(GO_BUILD_BINDIR)/acceptance.test ./tests/acceptance/
.PHONY: build-acceptance-test

build-behavioral-report: prep-build-dir ## build behavioral report tool (go test -json -> EvaluationLog + SARIF)
	go build -mod=vendor -o $(GO_BUILD_BINDIR)/behavioral-report ./cmd/behavioral-report
.PHONY: build-behavioral-report

##@ Packaging

release-notes-preview: ## preview generated release notes for committed HEAD
	@python3 scripts/release-notes-preview.py
.PHONY: release-notes-preview

man: ## generate man pages
	mkdir -p $(dir $(MAN_COMPLYCTL_OUTPUT))
	pandoc -s -t man $(MAN_COMPLYCTL) -o $(MAN_COMPLYCTL_OUTPUT)

##@ Environment

dev-setup: dev-setup-commit-hooks ## prepare workspace for contributing
.PHONY: dev-setup

dev-setup-commit-hooks: ## configure pre-commit
	pre-commit install --hook-type pre-commit --hook-type pre-push
.PHONY: dev-setup-commit-hooks

prep-build-dir: ## create build output directory
	mkdir -p ${GO_BUILD_BINDIR}
.PHONY: prep-build-dir

vendor: ## go mod sync
	go mod tidy
	go mod verify
	go mod vendor
.PHONY: vendor

clean:
	@rm -rf ./$(GO_BUILD_BINDIR)/*
	rm -f $(MAN_COMPLYCTL_OUTPUT)
.PHONY: clean

##@ Testing

test-spdx: ## run offline SPDX hook safety tests (pytest, POSIX)
	@python3 -m pytest tests/spdx_test.py
.PHONY: test-spdx

test-pre-commit-scope: ## test hook scope (requires pytest, pre-commit, Go)
	@python3 -m pytest tests/pre_commit_scope_test.py
.PHONY: test-pre-commit-scope

test-release-notes-preview: ## run offline release notes preview tests
	@python3 -m unittest discover -s tests -p 'release_notes_preview_test.py' -v
.PHONY: test-release-notes-preview

api-compatibility-proto: ## check protobuf compatibility against the latest stable same-major release
	bash ./scripts/api-compatibility-baseline.sh --repo "$(API_COMPATIBILITY_REPO)" -- \
		bash -c './scripts/api-compatibility-proto.sh "$$1" "$$BASELINE_DIR"' -- \
		"$(API_COMPATIBILITY_REPO)"
.PHONY: api-compatibility-proto

api-compatibility-go: ## check Go API compatibility against latest stable same-major release
	bash ./scripts/api-compatibility-baseline.sh --repo "$(API_COMPATIBILITY_REPO)" -- \
		bash -c './scripts/api-compatibility-go.sh "$$1" "$$BASELINE_DIR"' -- \
		"$(API_COMPATIBILITY_REPO)"
.PHONY: api-compatibility-go

test-api-compatibility: ## run API compatibility regression suites
	bash ./tests/api_compatibility_baseline_test.sh
	bash ./tests/api_compatibility_analyzers_test.sh
	bash ./tests/api_compatibility_workflow_test.sh
.PHONY: test-api-compatibility

api-compatibility-analysis: ## run protobuf and Go API compatibility analysis against one release baseline
	./scripts/api-compatibility-check.sh --repo "$(API_COMPATIBILITY_REPO)"
.PHONY: api-compatibility-analysis

api-compatibility: test-api-compatibility api-compatibility-analysis ## run strict API compatibility checks
.PHONY: api-compatibility

test-unit:
	TZ=UTC go test -race -v -coverprofile=coverage.out ./...
.PHONY: test-unit

test-filesystem: ## run real Linux mount tests in both CGO modes; retain execution evidence
	python3 scripts/test-filesystem.py
.PHONY: test-filesystem

test-filesystem-runner: ## run offline filesystem runner regressions (Python stdlib)
	python3 -m unittest discover -s tests -p 'filesystem_runner_test.py' -v
.PHONY: test-filesystem-runner

sanity: vendor format vet ## ensure code is ready for commit
	git diff --exit-code
.PHONY: sanity

format:
	go fmt ./...
.PHONY: format

vet:
	go vet -mod=vendor ./...
.PHONY: vet

lint: ## run linters (golangci-lint + goimports check)
	golangci-lint run ./...
	@command -v goimports >/dev/null 2>&1 && goimports -l ./internal/ ./cmd/ || true
.PHONY: lint

##@ CRAP Load Monitoring

GAZE_VERSION ?= latest
GAZE_BASELINE := .gaze/baseline.json
GAZE_COVERPROFILE := coverage.out
GAZE_NEW_FUNC_THRESHOLD ?= 30

ensure-gaze: ## install gaze if not present
	@command -v gaze >/dev/null 2>&1 || \
		(echo "Installing gaze..." && go install github.com/unbound-force/gaze/cmd/gaze@$(GAZE_VERSION))
.PHONY: ensure-gaze

crapload: ensure-gaze test-unit ## run CRAP and GazeCRAP analysis (human-readable)
	gaze crap --format=text --coverprofile=$(GAZE_COVERPROFILE) ./...
.PHONY: crapload

crapload-baseline: ensure-gaze test-unit ## generate baseline thresholds in .gaze/baseline.json
	@mkdir -p .gaze
	@REPO_ROOT=$$(pwd); \
	gaze crap --format=json --coverprofile=$(GAZE_COVERPROFILE) ./... | \
		jq --arg root "$$REPO_ROOT/" '(.scores[],.summary.worst_crap[]?,.summary.worst_gaze_crap[]?,.summary.recommended_actions[]?) |= (.file |= ltrimstr($$root))' > $(GAZE_BASELINE)
	@echo "Baseline written to $(GAZE_BASELINE)"
.PHONY: crapload-baseline

crapload-check: ensure-gaze test-unit ## check for CRAP regressions against baseline
	@if [ ! -f $(GAZE_BASELINE) ]; then \
		echo "ERROR: Baseline file $(GAZE_BASELINE) not found. Run 'make crapload-baseline' first."; \
		exit 1; \
	fi
	@REPO_ROOT=$$(pwd); \
	gaze crap --format=json --coverprofile=$(GAZE_COVERPROFILE) ./... | \
		jq --arg root "$$REPO_ROOT/" '(.scores[],.summary.worst_crap[]?,.summary.worst_gaze_crap[]?,.summary.recommended_actions[]?) |= (.file |= ltrimstr($$root))' > /tmp/crapload-current.json
	@echo "Comparing against baseline..."
	@jq -r '.scores[] | "\(.file):\(.function) \(.crap) \(.gaze_crap // 0)"' $(GAZE_BASELINE) | sort > /tmp/crapload-baseline.txt
	@jq -r '.scores[] | "\(.file):\(.function) \(.crap) \(.gaze_crap // 0)"' /tmp/crapload-current.json | sort > /tmp/crapload-current.txt
	@REGRESSIONS=0; \
	while IFS=' ' read -r func crap gaze_crap; do \
		baseline_crap=$$(grep -F "$$func " /tmp/crapload-baseline.txt | head -1 | awk '{print $$2}'); \
		baseline_gaze=$$(grep -F "$$func " /tmp/crapload-baseline.txt | head -1 | awk '{print $$3}'); \
		if [ -z "$$baseline_crap" ]; then \
			if [ "$$(echo "$$crap > $(GAZE_NEW_FUNC_THRESHOLD)" | bc -l)" = "1" ]; then \
				echo "NEW FUNCTION VIOLATION: $$func CRAP=$$crap (threshold=$(GAZE_NEW_FUNC_THRESHOLD))"; \
				REGRESSIONS=$$((REGRESSIONS + 1)); \
			fi; \
		else \
			if [ "$$(echo "$$crap > $$baseline_crap" | bc -l)" = "1" ]; then \
				echo "REGRESSION: $$func CRAP $$baseline_crap -> $$crap"; \
				REGRESSIONS=$$((REGRESSIONS + 1)); \
			fi; \
			if [ "$$(echo "$$gaze_crap > $$baseline_gaze" | bc -l)" = "1" ]; then \
				echo "REGRESSION: $$func GazeCRAP $$baseline_gaze -> $$gaze_crap"; \
				REGRESSIONS=$$((REGRESSIONS + 1)); \
			fi; \
		fi; \
	done < /tmp/crapload-current.txt; \
	if [ $$REGRESSIONS -gt 0 ]; then \
		echo "FAIL: $$REGRESSIONS regression(s) detected"; \
		exit 1; \
	else \
		echo "PASS: No regressions detected"; \
	fi
.PHONY: crapload-check

##@ Help

GREEN := \033[0;32m
TEAL := \033[0;36m
CLEAR := \033[0m

help: ## Show this help.
	@printf "Usage: make $(GREEN)<target>$(CLEAR)\n"
	@awk -v "green=${GREEN}" -v "teal=${TEAL}" -v "clear=${CLEAR}" -F ":.*## *" \
			'/^[a-zA-Z0-9_-]+:/{sub(/:.*/,"",$$1);printf "  %s%-12s%s %s\n", green, $$1, clear, $$2} /^##@/{printf "%s%s%s\n", teal, substr($$1,5), clear}' $(MAKEFILE_LIST)
.PHONY: help
