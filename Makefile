GO ?= go
GOLANGCI_LINT ?= golangci-lint
BIN ?= bee
TAGS ?=

.PHONY: build fmt test test-browser lint vuln check clean

build:
	$(GO) build -mod=readonly -trimpath $(if $(strip $(TAGS)),-tags $(TAGS),) -o $(BIN) ./cmd/bee

fmt:
	$(GOLANGCI_LINT) fmt

test:
	$(GO) test -race -mod=readonly -count=1 -shuffle=on ./...

test-browser:
	$(GO) test -tags browser -mod=readonly -count=1 ./internal/tools/browser/...

lint:
	$(GO) vet ./...
	$(GOLANGCI_LINT) run

vuln:
	$(GO) tool govulncheck ./...

check:
	$(GO) build -mod=readonly ./...
	$(GO) build -tags browser -mod=readonly ./...
	$(GO) vet ./...
	$(GO) test -race -mod=readonly -count=1 -shuffle=on ./...
	$(GO) test -tags browser -mod=readonly -count=1 ./internal/tools/browser/...
	$(GOLANGCI_LINT) run
	$(GO) mod tidy -diff
	$(GO) tool govulncheck ./...

clean:
	rm -f $(BIN)
