GOWORK ?= off
GO ?= go

.PHONY: build test vet fmt check e2e-docker e2e-distros gui-smoke clean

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

e2e-docker:
	docker build -f test/e2e/Dockerfile -t lsinst-e2e .
	docker run --rm lsinst-e2e

e2e-distros:
	test/e2e/matrix.sh

gui-smoke:
	test/gui/run.sh x11
	test/gui/run.sh wayland

clean:
	rm -rf bin dist coverage.out
