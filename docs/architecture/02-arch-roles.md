<!-- GENERATED из arch.model.json (фича 16, ADR-030). НЕ ПРАВИТЬ РУКАМИ: правь модель, затем devst arch canon -->
# Архитектура: роли и границы

> **Статус:** генерируемая проекция arch.model.json (ручные правки детектятся) · **Обновлено:** 2026-12-15
> **Суть:** карта архитектурных ролей и разрешённых границ — правится через модель, не руками.

> defaultDeny: да (не разрешено явно — запрещено)
> **База:** extends clean (вшитый пресет-«фабрика»; отвязать — devst arch detach)

## Роли

| Роль | Пути | Флаги | Откуда (why) |
|---|---|---|---|
| entities *(унаследовано)* | src/entities/** | — | — |
| usecases *(унаследовано)* | src/usecases/** | — | — |
| adapters *(унаследовано)* | src/adapters/** | — | — |
| frameworks *(унаследовано)* | src/frameworks/** | — | — |
| domain | services/*/internal/domain/** | — | — |
| usecase | services/*/internal/usecase/** | — | — |
| adapter-primary | services/*/internal/adapter/primary/** | — | — |
| adapter-secondary | services/*/internal/adapter/secondary/** | — | — |
| composition-root | services/*/cmd/** | — | — |
| app-config | services/*/internal/config/** | — | — |
| pkg-obs | pkg/obs/** | — | — |
| pkg-kafka | pkg/kafka/** | — | — |
| pkg-postgres | pkg/postgres/** | — | — |
| pkg-server | pkg/server/** | — | — |
| pkg-config | pkg/config/** | — | — |
| api-contracts | api/gen/** | — | — |
| pkg-eventbus | pkg/eventbus/** | — | — |
| pkg-nats | pkg/nats/** | — | — |

## Границы (разрешённые импорты)

```mermaid
graph TD
  usecases --> entities
  adapters --> usecases
  adapters --> entities
  frameworks --> adapters
  frameworks --> usecases
  frameworks --> entities
  usecase --> domain
  usecase --> pkg_obs
  usecase --> api_contracts
  adapter_primary --> usecase
  adapter_primary --> domain
  adapter_primary --> api_contracts
  adapter_secondary --> usecase
  adapter_secondary --> domain
  adapter_secondary --> api_contracts
  adapter_secondary --> pkg_kafka
  adapter_secondary --> adapter_secondary
  adapter_secondary --> pkg_eventbus
  composition_root --> domain
  composition_root --> usecase
  composition_root --> adapter_primary
  composition_root --> adapter_secondary
  composition_root --> app_config
  composition_root --> pkg_obs
  composition_root --> pkg_kafka
  composition_root --> pkg_postgres
  composition_root --> pkg_server
  composition_root --> pkg_config
  composition_root --> api_contracts
  composition_root --> pkg_eventbus
  composition_root --> pkg_nats
  app_config --> pkg_config
  pkg_kafka --> pkg_eventbus
  pkg_nats --> pkg_eventbus
```

## Внешние пакеты

| Роль | Разрешено |
|---|---|
| adapter-primary | context, crypto/hmac, crypto/sha256, crypto/subtle, encoding/hex, encoding/json, errors, fmt, github.com/go-chi/chi/v5, github.com/go-chi/chi/v5/middleware, github.com/go-chi/cors, google.golang.org/grpc/codes, google.golang.org/grpc/status, google.golang.org/protobuf/encoding/protojson, google.golang.org/protobuf/proto, io, log/slog, net/http, net/http/httptest, path, strconv, strings, testing, time, bufio, bytes, os, sync, net/url, github.com/prometheus/client_golang/prometheus |
| adapter-secondary | context, crypto/rand, crypto/sha256, database/sql, embed, encoding/base64, encoding/hex, encoding/json, errors, fmt, github.com/golang-jwt/jwt/v5, github.com/google/uuid, github.com/jackc/pgx/v5, github.com/jackc/pgx/v5/pgconn, github.com/jackc/pgx/v5/pgxpool, github.com/jackc/pgx/v5/stdlib, github.com/pressly/goose/v3, github.com/prometheus/client_golang/prometheus, github.com/prometheus/client_golang/prometheus/promauto, github.com/redis/go-redis/v9, github.com/twmb/franz-go/pkg/kgo, go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc, golang.org/x/crypto/bcrypt, golang.org/x/image/draw, google.golang.org/grpc, google.golang.org/grpc/codes, google.golang.org/grpc/credentials/insecure, google.golang.org/grpc/status, image, image/gif, image/jpeg, image/png, log/slog, math/rand, os, path/filepath, strconv, strings, sync, sync/atomic, testing, time, bytes, net/http, github.com/cloudwego/eino, github.com/cloudwego/eino/components/model, github.com/cloudwego/eino/schema, github.com/cloudwego/eino-ext/components/model/openai, github.com/cloudwego/eino-ext, io |
| app-config | strings, time |
| composition-root | context, github.com/redis/go-redis/v9, go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc, google.golang.org/grpc, google.golang.org/grpc/credentials/insecure, log/slog, os, os/signal, syscall, time, flag, fmt, sort, strings, github.com/modelcontextprotocol/go-sdk/mcp |
| domain | errors, fmt, sort, strings, testing, time, unicode/utf8 |
| pkg-config | github.com/caarlos0/env/v11, time |
| pkg-kafka | context, fmt, github.com/twmb/franz-go/pkg/kgo, time |
| pkg-obs | context, go.opentelemetry.io/otel, go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc, go.opentelemetry.io/otel/propagation, go.opentelemetry.io/otel/sdk/resource, go.opentelemetry.io/otel/trace, log/slog, os, strings |
| pkg-postgres | context, errors, fmt, github.com/jackc/pgx/v5/pgxpool, time |
| pkg-server | context, errors, fmt, github.com/go-chi/chi/v5, github.com/go-chi/chi/v5/middleware, github.com/prometheus/client_golang/prometheus, github.com/prometheus/client_golang/prometheus/promhttp, go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc, go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp, google.golang.org/grpc, google.golang.org/grpc/codes, google.golang.org/grpc/health, google.golang.org/grpc/reflection, google.golang.org/grpc/status, log/slog, net, net/http, runtime/debug, sync, time |
| usecase | context, crypto/sha256, encoding/hex, encoding/json, errors, fmt, github.com/google/uuid, go.opentelemetry.io/otel, io, log/slog, sort, sync, testing, time, strings, strconv, encoding/base64, os, path/filepath |
| pkg-eventbus | context, time |
| pkg-nats | context, fmt, sync, time, github.com/nats-io/nats.go, errors, testing, github.com/nats-io/nats-server/v2/server |

