GO ?= go
GOLANGCI_LINT ?= golangci-lint
BIN ?= bee

.PHONY: build fmt test lint vuln check clean

build:
	$(GO) build -mod=readonly -trimpath -o $(BIN) ./cmd/bee

fmt:
	$(GOLANGCI_LINT) fmt

test:
	$(GO) test -race -mod=readonly -count=1 -shuffle=on ./...

lint:
	$(GO) vet ./...
	$(GOLANGCI_LINT) run

vuln:
	$(GO) tool govulncheck ./...

check:
	$(GO) build -mod=readonly ./...
	$(GO) vet ./...
	$(GO) test -race -mod=readonly -count=1 -shuffle=on ./...
	$(GOLANGCI_LINT) run
	$(GO) mod tidy -diff
	$(GO) tool govulncheck ./...

clean:
	rm -f $(BIN)
