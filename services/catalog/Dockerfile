# syntax=docker/dockerfile:1

# Build inside the monorepo workspace layout: api and pkg resolve through the
# service's replace directives, so the same relative tree is required here.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.work go.work.sum ./
COPY api/go.mod api/go.sum ./api/
COPY pkg/go.mod pkg/go.sum ./pkg/
COPY services/catalog/go.mod services/catalog/go.sum ./services/catalog/
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download all
COPY api ./api
COPY pkg ./pkg
COPY services/catalog ./services/catalog
WORKDIR /src/services/catalog
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/catalog ./cmd/catalog

# Distroless, non-root: no shell, no package manager, no root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/catalog /catalog
USER nonroot:nonroot
ENTRYPOINT ["/catalog"]
