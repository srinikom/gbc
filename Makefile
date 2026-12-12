# Common commands; see README.md §Testing for the underlying go commands.
GO       ?= go
FUZZTIME ?= 60s
RUN      ?= TestRunFixtures
# Sanitizer links need the system linker: a toolchain earlier in PATH
# (Homebrew binutils) fails every ASan link (M35). go keeps its own path.
SANITIZE_PATH ?= /usr/bin:/bin:$(PATH)
# internal/driver's slow tests, left to make check-driver: the run fixtures,
# the std differentials, the line-deletion mutations and the fuzz seeds.
DRIVER_SLOW ?= ^(TestMutations|TestRunFixtures|TestStdDifferential|Fuzz)
GO_ABS    = $(or $(shell command -v $(GO)),$(GO))

.PHONY: help check check-driver check-translator fmt-check vet test roadmap roadmap-check stdcov sanitize tsan fuzz bench gobyexample ecosystem scale

help: ## list targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | sed 's/:.*## /\t/'

check: fmt-check vet roadmap-check test ## gofmt, go vet, roadmap check, make test (must be green; about 15 minutes on 8 cores)

check-driver: ## all of internal/driver: run fixtures, std differentials, mutations, fuzz seeds (about 30-60 minutes; required once before each plan's close-out, otherwise by hand as needed)
	$(GO) test -count=1 -timeout 180m ./internal/driver

check-translator: ## go test ./stdlib/lower ./internal/gotest (per task for translator, checker or stdlib changes when make check is batched)
	$(GO) test -timeout 60m ./stdlib/lower ./internal/gotest

fmt-check: ## fail if any Go file outside testdata/ needs gofmt (fixtures are GBC inputs, kept as written)
	@out=$$(gofmt -l $$(git ls-files -co --exclude-standard '*.go' ':(exclude)testdata')); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet: ## go vet ./...
	$(GO) vet ./...

test: ## go test ./... with internal/driver's slow tests skipped (see check-driver; needs a C compiler)
	$(GO) test -timeout 60m $$($(GO) list ./... | grep -vx 'gbc/internal/driver')
	$(GO) test -timeout 60m ./internal/driver -skip '$(DRIVER_SLOW)'

roadmap: ## regenerate ROADMAP.md from plans/
	$(GO) run ./scripts/genroadmap

roadmap-check: ## fail if ROADMAP.md is stale or a plan/tasks file is malformed
	$(GO) run ./scripts/genroadmap -check

stdcov: ## regenerate docs/stdlib-coverage.md (stdlib vs Go's API; go test checks it)
	$(GO) run ./scripts/stdcov

sanitize: ## run fixtures under ASan/UBSan (RUN=TestRunFixtures/name to narrow; system linker first in PATH)
	PATH='$(SANITIZE_PATH)' GBC_SANITIZE=1 $(GO_ABS) test -timeout 30m ./internal/driver -run '$(value RUN)'

tsan: ## run fixtures under ThreadSanitizer (ASLR disabled; system linker first in PATH; TestSchedExitPark alone takes ~30 min)
	PATH='$(SANITIZE_PATH)' GBC_SANITIZE=thread setarch -R $(GO_ABS) test -timeout 90m ./internal/driver -run '$(value RUN)'

gobyexample: ## compile (as Go source), build and run every Go by Example program against testdata/gobyexample/manifest.txt
	GBC_GOBYEXAMPLE=all $(GO) test ./internal/gosrc -run TestGoByExample -count=1 -timeout 60m

ecosystem: ## download the ecosystem corpus (ecosystem/corpus.txt; network) and check every package's status against ecosystem/manifest.txt
	GBC_ECOSYSTEM=1 $(GO) test ./internal/gosrc -run 'TestEcosystem$$' -count=1 -timeout 60m

scale: ## time Go-source lowering of a generated 200-package module (M49 T9; docs/performance.md)
	GBC_SCALE=1 $(GO) test ./internal/gosrc -run 'TestScale$$' -count=1 -v -timeout 60m

fuzz: ## fuzz the compiler for FUZZTIME (default 60s)
	$(GO) test ./internal/driver -run '^$$' -fuzz FuzzCompile -fuzztime $(FUZZTIME)

bench: ## benchmarks vs Go; record results in docs/performance.md
	bench/run.sh
