GOLANGCI_LINT = golangci/golangci-lint:v2.16.0
GORELEASER = goreleaser/goreleaser:v2.20.7
ACTIONLINT = github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
IN_DOCKER = docker run --rm -u $(shell id -u):$(shell id -g) -e HOME=/tmp -v $(CURDIR):/src -w /src

build:
	go build .

test:
	go test -race ./...

docs:
	go test ./internal/provider -run TestDocs -update

lint:
	$(IN_DOCKER) $(GOLANGCI_LINT) golangci-lint run
	go run $(ACTIONLINT)

# Build all release files into dist/ without publishing anything.
snapshot:
	$(IN_DOCKER) $(GORELEASER) release --clean --snapshot

# Same for the tag that is checked out. The release workflow signs and uploads.
dist:
	$(IN_DOCKER) $(GORELEASER) release --clean --skip=publish

setup:
	git config core.hooksPath .githooks

.PHONY: build test docs lint snapshot dist setup
