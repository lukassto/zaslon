GO_TOOL := go tool -modfile=tools/go.mod

.PHONY: check test lint lint-strict-diff fmt fuzz vuln ui-check docs docs-docker links-docker e2e-docker build eval eval-docker eval-charts generate generate-check bench-hook agent-runs release-rehearsal

# Everything CI checks, in one command.
check: fmt generate-check lint test docs

fmt:
	$(GO_TOOL) gofumpt -l -w .

lint:
	go vet ./...
	$(GO_TOOL) golangci-lint run

# The strict limits on every line this branch adds or changes, as CI checks them. Untouched
# code is not reported. Run `git fetch origin` first so origin/next is current.
lint-strict-diff:
	$(GO_TOOL) golangci-lint run -c .golangci.strict.yml --new-from-merge-base=origin/next

test:
	go test -race -shuffle=on -cover ./...

# FUZZTIME=2m make fuzz: every fuzz target of every package, like CI.
fuzz:
	scripts/fuzz-all.sh

vuln:
	$(GO_TOOL) govulncheck ./...

# Front end checks: token drift, stylelint, ESLint, types and tests. Needs Node 22 or newer and pnpm.
# Runs inside ui/ so that corepack picks the pnpm version pinned by ui/package.json.
ui-check:
	cd ui && pnpm install --frozen-lockfile
	cd ui && pnpm run check

# Needs the vale binary: https://vale.sh/docs/install
docs:
	vale README.md CONTRIBUTING.md SECURITY.md SUPPORT.md docs

# Same prose lint as `docs`, in a container: no local Vale needed. The repo is mounted read-only.
VALE_IMAGE := jdkato/vale@sha256:6cc1dc7b094ff1d93cee6af6a7ae7e46edf5a81fa4eb775e01e05bda0f2260a9
LYCHEE_IMAGE := lycheeverse/lychee@sha256:eaff3e0a13603c9a701accfcc84f44158bb77bf36ecfa4622b626056c3463892

docs-docker:
	docker run --rm -v "$(CURDIR):/work:ro" -w /work $(VALE_IMAGE) README.md CONTRIBUTING.md SECURITY.md SUPPORT.md docs

# Offline link and anchor check with the flags CI uses.
links-docker:
	docker run --rm -v "$(CURDIR):/work:ro" -w /work $(LYCHEE_IMAGE) --offline --no-progress --include-fragments README.md docs

# Builds the release of HEAD twice in the pinned GoReleaser image (root and
# uid 1001) and compares the hashes, see scripts/release-rehearsal.sh.
release-rehearsal:
	bash scripts/release-rehearsal.sh

# End to end tests of init, doctor and uninstall in a throwaway Linux container.
e2e-docker:
	bash tests/e2e/init-docker.sh

build:
	go build -trimpath -ldflags "-s -w" -o bin/zaslon ./cmd/zaslon

# Runs the evaluation harness on the development corpora and writes eval/results.
# The held-out corpus is not part of this target, see docs/reference/evaluation.md.
eval:
	go run ./scripts/eval -corpus dev

# The same run inside a pinned Linux container, for guards with Linux-only
# binaries. Guards: zaslon, baseline, and tool-a and tool-b when their private
# specs exist under tmp/eval/baselines.
eval-docker:
	bash scripts/eval-docker.sh

# Renders the evaluation charts from eval/results into assets/. Fails without results.
eval-charts:
	go run ./scripts/charts -results eval/results -out assets -corpus dev
	go run ./scripts/charts -results eval/results -out assets -corpus heldout-2
	go run ./scripts/charts -results eval/results -out assets -corpus heldout-4

# Compiles the built-in YAML (packs, lists, defaults, message catalog) into Go
# tables, so the hook process parses no YAML. The bootstrap tag lets the
# generator build even when the generated files are stale.
generate:
	go run -tags zaslon_bootstrap ./scripts/genbuiltin

# Fails when the generated files differ from the YAML sources.
generate-check:
	go run -tags zaslon_bootstrap ./scripts/genbuiltin -check

# Latency of a fresh `zaslon hook pre` process: median and p90 over BENCH_RUNS runs.
BENCH_RUNS ?= 200
bench-hook: build
	go run ./scripts/benchhook -bin bin/zaslon -runs $(BENCH_RUNS)

# Real agent runs: spends tokens. The pilot (one repetition of every task for
# every guard) runs first and stops with a message when Zaslon is clearly worse.
# AGENT_RUNS_ARGS=--continue-after-pilot adds the repetitions, see
# docs/reference/agent-runs.md. The run cap of 50 per guard is persisted.
AGENT_RUNS_ARGS ?=
agent-runs:
	mkdir -p tmp/eval/bin
	go build -o tmp/eval/bin/agentrun ./scripts/agentrun
	tmp/eval/bin/agentrun run $(AGENT_RUNS_ARGS)
