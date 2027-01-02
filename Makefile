# What CI runs (.github/workflows), and more. Plain `make` only builds. `make check` runs all that CI does but what needs a
# container or Mokka's library, and `make help` lists all targets.

SHELL      := bash
GO         ?= go
GOLANGCI   ?= github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
NFPM       ?= github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2
FUZZTIME   ?= 30s
CROSS_ARCH ?= amd64 arm64
# COUNT=1 runs every test again; without it a test whose package and inputs are unchanged keeps Go's cached result.
COUNT      ?=
TESTFLAGS   = $(if $(COUNT),-count=$(COUNT))
# Empty if neither git nor the archive knows the version. The program then reports what Go knows.
STAMP      = $(shell scripts/version.sh 2>/dev/null)
# JSONDIR=<dir> also keeps each run's events as go test -json in that directory, for their times. Call keep ends the
# command of go test: $(call keep,NAME) writes <dir>/NAME.json and shows the text.
JSONDIR    ?=
asjson     = $(if $(JSONDIR),-json)
keep       = $(if $(JSONDIR),| $(GO) run github.com/sineferro/libhootl/cmd/timings record $(JSONDIR)/$(1).json)
# What make profile runs, and where it puts the CPU profiles. PROFILE_BENCH=<packages> also profiles the benchmarks of those.
PROFILE       ?= ./...
PROFILE_BENCH ?=
PROFILEDIR    ?= local/profile

.PHONY: all build test race fuzz fmt lint cross spdx reference check mokka test-mokka dist packages test-packages test-modes \
	verdict clean help

all: build

## build: build every package, and the program as ./owlet, without cgo, so that it runs on every distribution
build:
	CGO_ENABLED=0 $(GO) build ./...
	CGO_ENABLED=0 $(GO) build -ldflags '-X main.stamped=$(STAMP)' -o ./owlet .

# go test takes the profile of one package at a time. Each is named after its package, with __ for each slash.
## profile: a CPU profile of the tests of each package, and of the benchmarks of PROFILE_BENCH, into local/profile
.PHONY: profile
profile:
	@mkdir -p $(PROFILEDIR)/tests $(PROFILEDIR)/benchmarks; \
	module=$$($(GO) list -m) || exit 1; failed=""; \
	take() { kind=$$1; pkg=$$2; shift 2; name=$${pkg#"$$module"}; name=$${name#/}; name=$${name:-$${module##*/}}; \
		$(GO) test -count=1 "$$@" -cpuprofile $(PROFILEDIR)/$$kind/$${name//\//__}.pb.gz -o $(PROFILEDIR)/test.bin $$pkg || \
			failed="$$failed $$pkg"; }; \
	tested=$$($(GO) list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' $(PROFILE)) || exit 1; \
	for pkg in $$tested; do take tests $$pkg; done; \
	if [ -n "$(PROFILE_BENCH)" ]; then \
		measured=$$($(GO) list $(PROFILE_BENCH)) || exit 1; \
		for pkg in $$measured; do take benchmarks $$pkg -run '^$$' -bench .; done; \
	fi; \
	if [ -n "$$failed" ]; then echo "profile: failed:$$failed"; exit 1; fi

## test: run every test
test:
	set -o pipefail; $(GO) test $(asjson) $(TESTFLAGS) ./... $(call keep,test)

## race: run every test under the race detector
race:
	set -o pipefail; $(GO) test -race $(asjson) $(TESTFLAGS) ./... $(call keep,race)

## fuzz: run each fuzz target for FUZZTIME (default 30s); test runs only their seeds
fuzz:
	@failed=""; pkgs=$$($(GO) list ./...) || exit 1; for pkg in $$pkgs; do \
		list=$$($(GO) test -list '^Fuzz' $$pkg) || { echo "fuzz: cannot list $$pkg"; exit 1; }; \
		for target in $$(grep '^Fuzz' <<<"$$list" || true); do \
			echo "$$pkg $$target"; \
			$(GO) test -run '^$$' -fuzz "^$$target$$" -fuzztime $(FUZZTIME) $$pkg || failed="$$failed $$pkg.$$target"; \
		done; \
	done; \
	if [ -n "$$failed" ]; then echo "fuzz failures:$$failed"; exit 1; fi

## fmt: rewrite files with the configured formatters (gofmt)
fmt:
	$(GO) run $(GOLANGCI) fmt

## lint: gofmt, go vet and golangci-lint (.golangci.yml)
lint:
	test -z "$$(gofmt -l .)"
	$(GO) vet ./...
	$(GO) run $(GOLANGCI) run

## cross: build every package for Linux on each of CROSS_ARCH, but not the tests, because the NVML client needs cgo
cross:
	@set -e; for arch in $(CROSS_ARCH); do echo "cross: linux/$$arch"; GOOS=linux GOARCH=$$arch CGO_ENABLED=0 $(GO) build ./...; done

## spdx: check that every source file names its license
spdx:
	$(GO) test -count=1 -run '^TestEveryFileNamesItsLicense$$' .

## reference: generate docs/reference from the code. The tests fail if it is out of date
reference:
	$(GO) test -count=1 -run '^TestReference$$' ./internal/command ./internal/mokka ./internal/state -update

## check: run all that CI does but what needs a container or the library, with no test result from the cache
check: COUNT := 1
check: build lint cross test race dist test-modes
	@echo 'check: passed. CI also runs, and this did not:'
	@echo '  make test-mokka     builds the library of Mokka'
	@echo '  make test-packages  needs docker or nerdctl'
	@echo '  make profile        measures where the CPU time of the tests goes, and judges nothing'
	@echo '  integration.yml     needs checkouts of roost and tyto, and a virtual machine:'
	@echo '                      scripts/check-roost.sh, scripts/check-tyto.sh'

## mokka: build Mokka's library into local/mokka
mokka:
	scripts/build-mokka.sh local/mokka

# The GPU file to check. It can be your own.
GPUS = internal/mokka/testdata/gpus.yaml

## test-mokka: check what programs see through that library. For your own GPU file: make test-mokka GPUS=FILE
test-mokka:
	scripts/build-mokka.sh local/mokka test
	set -o pipefail; OWLET_MOKKA_LIBRARY=$(CURDIR)/local/mokka/libnvidia-ml.so.1 OWLET_GPUS=$(abspath $(GPUS)) \
		$(GO) test $(asjson) -count=1 -run '^Test(Library|GPUs)' -v ./internal/mokka $(call keep,mokka)

## dist: build the program for each architecture of a release into local/dist, with the licenses
dist:
	scripts/build-release.sh local/dist

packages test-packages test-modes: export NFPM := $(NFPM)
## packages: build deb, rpm and tar.gz into local/packages. It needs docker or nerdctl with BuildKit
packages:
	scripts/build-packages.sh local/packages

## test-packages: test them in containers of the distributions. For one only: make test-packages IMAGES=debian:13
test-packages: packages
	scripts/test-packages.sh local/packages $(IMAGES)

## test-modes: check that the modes of a package's files do not depend on the builder's umask
test-modes:
	scripts/test-modes.sh

## verdict: fail unless each word of RESULTS is success. The job "ci" judges the other jobs so
verdict:
	@[ -n "$$RESULTS" ] || { echo 'verdict: RESULTS is empty'; exit 1; }
	@for r in $$RESULTS; do [ "$$r" = success ] || { echo "a run ended $$r"; exit 1; }; done

## clean: remove the built program and the test cache
clean:
	rm -f ./owlet
	$(GO) clean -testcache

## help: list targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## //'
