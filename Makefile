GOWORK ?= off
GO ?= go

.PHONY: build test vet fmt check artifacts e2e-docker e2e-distros clean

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

artifacts:
	scripts/build-artifacts.sh

e2e-docker: artifacts
	docker build -f ../lsinst-tests/docker/e2e.Dockerfile -t lsinst-e2e .
	docker run --rm lsinst-e2e

e2e-distros:
	test/e2e/matrix.sh

clean:
	rm -rf bin dist artifacts coverage.out
