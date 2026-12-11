GOWORK ?= off
GO ?= go

.PHONY: build test vet fmt check clean

build:
	GOWORK=$(GOWORK) $(GO) build -trimpath -o bin/lsinst ./cmd/lsinst

test:
	GOWORK=$(GOWORK) $(GO) test ./...

vet:
	GOWORK=$(GOWORK) $(GO) vet ./...

fmt:
	gofmt -w .

check:
	test -z "$$(gofmt -l .)"
	GOWORK=$(GOWORK) $(GO) vet ./...
	GOWORK=$(GOWORK) $(GO) test ./...

clean:
	rm -rf bin dist coverage.out
