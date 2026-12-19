## gitinfo Makefile:
## Generate package metadata for disk and embedded filesystems
#:

SHELL          = /bin/sh
PRG           ?= gitinfo
ROOT          ?= .
PACKAGES      ?= cmd/gitinfo

# -----------------------------------------------------------------------------
# Build config

GO            ?= go
VERSION       ?= $(shell git describe --tags --always)
GODOC_REPO    ?= github.com/pgmig/$(PRG)
# -----------------------------------------------------------------------------

.PHONY: all help gen fmt vet lint test cov-html run vrun build-all build clean godoc

# default: show target list
all: help

# ------------------------------------------------------------------------------
## Compile operations
#:

## Run Go generators
gen:
	$(GO) generate ./...

## Format go sources
fmt:
	$(GO) fmt ./...

## Run vet
vet:
	$(GO) vet ./...

## Run linter
lint:
	golint ./...
	golangci-lint run ./...

## Run tests with the race detector and collect coverage without the CLI entry point
test:
	$(GO) test -race -count=1 -tags test -coverprofile=coverage.out -covermode=atomic ./...

## Open coverage report in browser
cov-html: test
	$(GO) tool cover -html=coverage.out

## Preview package metadata
run:
	$(GO) run -ldflags "-X main.version=$(VERSION)" ./cmd/$(PRG)/ --stdout --root="$(ROOT)" $(PACKAGES)

vrun:
	$(GO) run -ldflags "-X main.version=$(VERSION)" ./cmd/$(PRG)/ --debug --stdout --root="$(ROOT)" $(PACKAGES)

## Build app with checks
build-all: vet lint test build

## Build app
build:
	$(GO) build -ldflags "-s -w -X main.version=$(VERSION)" ./cmd/$(PRG)

## Generate CLI options report
config.md: build
	@./$(PRG) --config_gen=md > $@

## Clean coverage report
clean:
	rm -f coverage.out

# ------------------------------------------------------------------------------
## Other
#:

## update docs at pkg.go.dev
godoc:
	vf=$(VERSION) ; v=$${vf%%-*} ; echo "Update for $$v..." ; \
	curl 'https://proxy.golang.org/$(GODOC_REPO)/@v/'$$v'.info'

# This code handles group header and target comment with one or two lines only
## list Makefile targets
## (this is default target)
help:
	@grep -A 1 -h "^## " $(MAKEFILE_LIST) \
  | sed -E 's/^--$$// ; /./{H;$$!d} ; x ; s/^\n## ([^\n]+)\n(## (.+)\n)*(.+):(.*)$$/"    " "\4" "\1" "\3"/' \
  | sed -E 's/^"    " "#" "(.+)" "(.*)"$$/"" "" "" ""\n"\1 \2" "" "" ""/' \
  | xargs printf "%s\033[36m%-15s\033[0m %s %s\n"
