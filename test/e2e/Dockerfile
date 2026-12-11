FROM golang:1.27-bookworm AS build

WORKDIR /src
ENV GOWORK=off CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go test ./... && go build -trimpath -o /out/lsinst ./cmd/lsinst

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends bash ca-certificates coreutils gzip passwd tar \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/lsinst /usr/local/bin/lsinst
COPY test/e2e/run.sh /usr/local/bin/run-e2e
RUN chmod 0755 /usr/local/bin/run-e2e \
    && useradd -m -s /bin/bash test

ENTRYPOINT ["/usr/local/bin/run-e2e"]
