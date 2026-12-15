# SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0

# Create a base layer with linkerd-await from a recent release.
FROM docker.io/curlimages/curl:latest AS linkerd
ARG LINKERD_AWAIT_VERSION=v0.2.9
RUN curl -sSLo /tmp/linkerd-await https://github.com/linkerd/linkerd-await/releases/download/release%2F${LINKERD_AWAIT_VERSION}/linkerd-await-${LINKERD_AWAIT_VERSION}-amd64 && \
    chmod 755 /tmp/linkerd-await

FROM --platform=${BUILDPLATFORM:-linux/amd64} golang:1.27 AS builder

WORKDIR /go/src/github.com/cloudoperators/heureka
# The scanner module requires the parent heureka module via `replace => ../..`
# (it imports github.com/cloudoperators/heureka/pkg/util), so the parent module
# files must be in the build context for `go build` to resolve the replace.
# Build context is the repo root (Makefile / release.yaml use `context: .`).
COPY go.mod go.sum ./
COPY pkg ./pkg
COPY scanner/keppel ./scanner/keppel
WORKDIR /go/src/github.com/cloudoperators/heureka/scanner/keppel
RUN CGO_ENABLED=0 go build -o /go/bin/heureka-scanner-keppel main.go

FROM --platform=${BUILDPLATFORM:-linux/amd64} gcr.io/distroless/static-debian12:nonroot
LABEL source_repository="https://github.com/cloudoperators/heureka"
LABEL source_folder="scanner/keppel"
USER nonroot:nonroot

# Uncomment when scanner is available
COPY --from=builder /go/bin/heureka-scanner-keppel  /heureka-scanner-keppel
COPY --from=linkerd /tmp/linkerd-await /linkerd-await

# Start linkerd
ENTRYPOINT ["/linkerd-await", "--shutdown", "--"]

# Start scanner
CMD ["/heureka-scanner-keppel"]
