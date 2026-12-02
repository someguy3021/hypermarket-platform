# syntax=docker/dockerfile:1

# Module-pure build: api and pkg resolve through the service's replace
# directives (go.work is a local-dev overlay and is not shipped to Docker).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY api/go.mod api/go.sum ./api/
COPY pkg/go.mod pkg/go.sum ./pkg/
COPY services/reviews/go.mod services/reviews/go.sum ./services/reviews/
# Prefetch dependencies into a cache mount (module mode, per module).
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download -C api && \
    go mod download -C pkg && \
    go mod download -C services/reviews
COPY api ./api
COPY pkg ./pkg
COPY services/reviews ./services/reviews
WORKDIR /src/services/reviews
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/reviews ./cmd/reviews

# Distroless, non-root: no shell, no package manager, no root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/reviews /reviews
USER nonroot:nonroot
ENTRYPOINT ["/reviews"]
