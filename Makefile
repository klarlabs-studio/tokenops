SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c

GO ?= go
GOLANGCI_LINT ?= golangci-lint
BIN_DIR := bin
BINARIES := tokenops tokenopsd
PKG := ./...

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
  -X go.klarlabs.de/tokenops/internal/version.Version=$(VERSION) \
  -X go.klarlabs.de/tokenops/internal/version.Commit=$(COMMIT) \
  -X go.klarlabs.de/tokenops/internal/version.Date=$(DATE)

.PHONY: FORCE menubar menubar-test all build test fmt vet lint verify clean tools tidy ci run-daemon bench bench-gate sec sec-gate sec-review sec-remediate policy-guard install-hooks cover-debt cover-debt-gate config-matrix upgrade-check tidy-check fmt-check integrations integrations-vscode integrations-python

all: build

build: $(addprefix $(BIN_DIR)/,$(BINARIES))

# FORCE: the binaries have no file prerequisites make could compare, so
# without it an existing bin/tokenops was never rebuilt and every target
# built on it (config-matrix, the release's pre-publish check) ran a stale
# binary. go build's own cache keeps the rebuild cheap.
$(BIN_DIR)/%: FORCE
	@mkdir -p $(BIN_DIR)
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $@ ./cmd/$*

test:
	$(GO) test -race -count=1 -coverprofile=coverage.out $(PKG)

# bench runs the proxy overhead microbenchmarks. Useful locally; numbers
# vary with hardware so this is informational, not a CI gate.
bench:
	$(GO) test -run=^$$ -bench='BenchmarkProxy' -benchtime=2s -benchmem ./internal/proxy/

# bench-gate runs the proxy p99-overhead gate (TestProxyP99OverheadGate).
# This is the CI regression gate for proxy-bench: it asserts proxy p99
# overhead stays below 50ms (override via TOKENOPS_BENCH_P99_MS), and the
# boundary pause point under its 5ms per-call budget (ADR 0014).
bench-gate:
	$(GO) test -run TestProxyP99OverheadGate -count=1 ./internal/proxy/
	$(GO) test -run TestGuardIsWithinItsBudget -count=1 ./internal/capability/boundaries/

fmt:
	$(GO) fmt $(PKG)

vet:
	$(GO) vet $(PKG)

lint:
	$(GOLANGCI_LINT) run

tidy:
	$(GO) mod tidy

# cover-debt prints the per-domain coverage report using coverctl.
# Non-zero exit when a domain drops below its threshold.
# Install coverctl: go install github.com/coverctl/coverctl@latest
COVERCTL ?= coverctl
COVERCTL_CONFIG ?= .coverctl.yaml

cover-debt:
	-$(COVERCTL) check -config $(COVERCTL_CONFIG)

# config-matrix runs the built daemon under every supported config profile
# against a local fake upstream; add ARGS=--long for the retention pass.
config-matrix: $(BIN_DIR)/tokenops
	python3 scripts/config-matrix.py --bin $(BIN_DIR)/tokenops $(ARGS)

# upgrade-check runs the upgrade gate's launchd variant on this Mac, isolated
# from the real daemon (its own test job, HOME, XDG dirs, port and log). Until a
# published release honours TOKENOPS_SUPERVISOR_LABEL, pass the old binary:
#   make upgrade-check OLD_BINARY=/path/to/tokenops OLD_VERSION=0.126.0
upgrade-check:
	OLD_BINARY="$(OLD_BINARY)" OLD_VERSION="$(OLD_VERSION)" scripts/upgrade-gate.sh launchd

# verify runs what CI runs, so a green verify means a green CI: it checks
# formatting and go.mod rather than rewriting them, and covers the menu
# bar module and the integrations. (fmt still rewrites, for local use.)
verify: tidy-check fmt-check vet lint test menubar-test bench-gate integrations sec-gate proto-verify

tidy-check:
	$(GO) mod tidy
	git diff --exit-code -- go.mod go.sum

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt issues:"; echo "$$out"; exit 1; fi

# integrations type-checks the VS Code extension and installs and tests the
# Python adapters in a virtualenv (CI's Integrations job).
integrations: integrations-vscode integrations-python

integrations-vscode:
	cd integrations/vscode && npm ci --ignore-scripts --no-audit --no-fund && npm run lint

PY_VENV ?= $(CURDIR)/.venv-integrations

integrations-python:
	python3 -m venv $(PY_VENV)
	$(PY_VENV)/bin/pip install --quiet "./integrations/python/tokenops_langchain[test]" ./integrations/python/tokenops_openai_agents
	$(PY_VENV)/bin/python -m pytest -q integrations/python/tokenops_langchain/tests
	$(PY_VENV)/bin/python -c "import tokenops_openai_agents"

# proto-verify runs proto-check only when protoc is on PATH; CI without
# protoc skips the gate (the targets exist for local devs who modify
# .proto files).
proto-verify:
	@if command -v protoc >/dev/null; then \
		$(MAKE) proto-check; \
	else \
		echo "proto-verify: protoc not installed; skipping"; \
	fi

# policy-guard enforces local contribution policy checks.
policy-guard:
	@bash scripts/require-pr-branch.sh

# sec runs the full nox scan and writes findings.json to the working
# tree. Use this for triaging; the result file is gitignored.
sec:
	nox scan .

# sec-gate runs the same gate the security workflow runs in CI. Fails on
# any finding, of any severity, that .nox/baseline.json does not cover.
# Needs the nox release the workflow pins. nox scan exits non-zero
# whenever findings exist; we ignore that and use scripts/sec-gate.py to
# apply the baseline explicitly.
# sec-review reports suppressions due for review and waivers that waive
# nothing. Advisory: it never fails. `make sec-gate` first, so findings.json
# is fresh enough for the dead-waiver half to mean anything.
sec-review:
	@python3 scripts/suppression-review-due.py

sec-gate:
	-nox scan . > /dev/null
	@python3 scripts/sec-gate.py

# sec-remediate applies nox's OSV-driven dep upgrades, then refreshes
# the language manifests so the change is consistent end-to-end. Set
# INCLUDE_MAJOR=1 to allow major-version bumps.
sec-remediate:
	nox scan .
	@if [ "$(INCLUDE_MAJOR)" = "1" ]; then \
		nox fix -include-major -input findings.json; \
	else \
		nox fix -input findings.json; \
	fi
	$(GO) mod tidy

ci: verify build

clean:
	rm -rf $(BIN_DIR) coverage.out

tools:
	$(GO) install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	$(GO) install google.golang.org/protobuf/cmd/protoc-gen-go@latest

# proto regenerates Go bindings from pkg/eventschema/proto/v1/*.proto.
# Requires protoc + protoc-gen-go (run `make tools`).
proto:
	@command -v protoc >/dev/null || { echo "protoc not installed; install from https://grpc.io/docs/protoc-installation/"; exit 1; }
	protoc \
		--go_out=. \
		--go_opt=module=go.klarlabs.de/tokenops \
		pkg/eventschema/proto/v1/*.proto

# proto-check fails CI when generated bindings drift from the .proto
# source. Add to make verify when bindings land in the repo.
proto-check: proto
	@if ! git diff --quiet -- pkg/eventschema/proto/; then \
		echo "::error::proto bindings out of sync; run 'make proto'"; \
		git --no-pager diff -- pkg/eventschema/proto/; \
		exit 1; \
	fi

run-daemon: $(BIN_DIR)/tokenopsd
	./$(BIN_DIR)/tokenopsd start

# install-hooks arms the local gate. Run once per clone: git hooks live in
# .git/hooks, which is not cloned, so a fresh checkout has none of this even
# though .warden.yaml reads as though the gate were on.
#
# warden owns .git/hooks/pre-push and runs the protected-branch guard as its
# first step. git allows exactly one file at that path, so the old behaviour
# here -- copying scripts/git-hooks/pre-push over it -- silently disarmed
# whichever gate was installed second. Without warden on PATH we still install
# that script directly, so the branch guard never depends on warden being
# present.
#
# `warden init` is safe to run on an already-adopted clone as of warden
# 0.33.0: it re-arms the hooks and keeps the existing provenance adoption
# point. Earlier versions re-recorded it at HEAD on every run, which
# quietly dropped every commit before HEAD out of `warden doctor`'s audit
# range -- so this target used to branch on initialization state to avoid
# calling it twice.
install-hooks:
	@if ! command -v warden >/dev/null 2>&1; then \
		mkdir -p .git/hooks; \
		cp scripts/git-hooks/pre-push .git/hooks/pre-push; \
		chmod +x .git/hooks/pre-push; \
		echo "warden not on PATH - installed the protected-branch guard only."; \
		echo "For the full pre-push gate: https://github.com/klarlabs-studio/warden"; \
	else \
		warden init >/dev/null; \
		echo "Armed the warden gate (pre-commit, pre-push), protected-branch guard included."; \
	fi

# The menu bar app is its own module (Vitra needs cgo). Run it against the
# local daemon; `make menubar-test` runs its tests without a window.
menubar:
	cd apps/menubar && CGO_ENABLED=1 go run -tags vitra_native .

menubar-test:
	cd apps/menubar && go vet ./... && go test -count=1 ./...

FORCE:
