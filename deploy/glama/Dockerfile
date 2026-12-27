# Synthetic stdio demo only. Never publish as the Things Cloud server.
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS builder
WORKDIR /src
COPY go.mod go.sum ./
COPY domain ./domain
COPY server ./server
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=tmpfs,target=/go/pkg/mod \
    --mount=type=tmpfs,target=/root/.cache \
    --mount=type=tmpfs,target=/tmp \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags glama -ldflags="-s -w" -trimpath -buildvcs=false -o /out/things-demo ./server

FROM gcr.io/distroless/static-debian13:nonroot@sha256:e2e927ec666bae08560abb3c55d0659eceabb657f56b6782ab500a9fc7f555e3
COPY --from=builder /out/things-demo /usr/local/bin/things-demo
USER 65532:65532
CMD ["/usr/local/bin/things-demo"]
