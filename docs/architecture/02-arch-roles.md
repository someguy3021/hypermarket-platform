<!-- GENERATED из arch.model.json (фича 16, ADR-030). НЕ ПРАВИТЬ РУКАМИ: правь модель, затем devst arch canon -->
# Архитектура: роли и границы

> **Статус:** генерируемая проекция arch.model.json (ручные правки детектятся) · **Обновлено:** 2026-12-21
> **Суть:** карта архитектурных ролей и разрешённых границ — правится через модель, не руками.

> defaultDeny: да (не разрешено явно — запрещено)

## Роли

| Роль | Пути | Флаги | Откуда (why) |
|---|---|---|---|
| services/entities *(унаследовано)* | services/src/entities/** | — | — |
| services/usecases *(унаследовано)* | services/src/usecases/** | — | — |
| services/adapters *(унаследовано)* | services/src/adapters/** | — | — |
| services/frameworks *(унаследовано)* | services/src/frameworks/** | — | — |
| pkg/entities *(унаследовано)* | pkg/src/entities/** | — | — |
| pkg/usecases *(унаследовано)* | pkg/src/usecases/** | — | — |
| pkg/adapters *(унаследовано)* | pkg/src/adapters/** | — | — |
| pkg/frameworks *(унаследовано)* | pkg/src/frameworks/** | — | — |
| api/entities *(унаследовано)* | api/src/entities/** | — | — |
| api/usecases *(унаследовано)* | api/src/usecases/** | — | — |
| api/adapters *(унаследовано)* | api/src/adapters/** | — | — |
| api/frameworks *(унаследовано)* | api/src/frameworks/** | — | — |
| storefront/app *(унаследовано)* | storefront/src/app/** | — | — |
| storefront/processes *(унаследовано)* | storefront/src/processes/** | — | — |
| storefront/pages *(унаследовано)* | storefront/src/pages/** | slices (горизонтали слайсов запрещены); public-api (index.ts) | — |
| storefront/widgets *(унаследовано)* | storefront/src/widgets/** | slices (горизонтали слайсов запрещены); public-api (index.ts) | — |
| storefront/features *(унаследовано)* | storefront/src/features/** | slices (горизонтали слайсов запрещены); public-api (index.ts) | — |
| storefront/entities *(унаследовано)* | storefront/src/entities/** | slices (горизонтали слайсов запрещены); public-api (index.ts) | — |
| storefront/shared *(унаследовано)* | storefront/src/shared/** | — | — |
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
  services_usecases --> services_entities
  services_adapters --> services_usecases
  services_adapters --> services_entities
  services_frameworks --> services_adapters
  services_frameworks --> services_usecases
  services_frameworks --> services_entities
  pkg_usecases --> pkg_entities
  pkg_adapters --> pkg_usecases
  pkg_adapters --> pkg_entities
  pkg_frameworks --> pkg_adapters
  pkg_frameworks --> pkg_usecases
  pkg_frameworks --> pkg_entities
  api_usecases --> api_entities
  api_adapters --> api_usecases
  api_adapters --> api_entities
  api_frameworks --> api_adapters
  api_frameworks --> api_usecases
  api_frameworks --> api_entities
  storefront_app --> storefront_processes
  storefront_app --> storefront_pages
  storefront_app --> storefront_widgets
  storefront_app --> storefront_features
  storefront_app --> storefront_entities
  storefront_app --> storefront_shared
  storefront_processes --> storefront_pages
  storefront_processes --> storefront_widgets
  storefront_processes --> storefront_features
  storefront_processes --> storefront_entities
  storefront_processes --> storefront_shared
  storefront_pages --> storefront_widgets
  storefront_pages --> storefront_features
  storefront_pages --> storefront_entities
  storefront_pages --> storefront_shared
  storefront_widgets --> storefront_features
  storefront_widgets --> storefront_entities
  storefront_widgets --> storefront_shared
  storefront_features --> storefront_entities
  storefront_features --> storefront_shared
  storefront_entities --> storefront_shared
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
| storefront/app | * |
| storefront/processes | * |
| storefront/pages | * |
| storefront/widgets | * |
| storefront/features | * |
| storefront/entities | * |
| storefront/shared | * |
| adapter-primary | context, crypto/hmac, crypto/sha256, crypto/subtle, encoding/hex, encoding/json, errors, fmt, github.com/go-chi/chi/v5, github.com/go-chi/chi/v5/middleware, github.com/go-chi/cors, google.golang.org/grpc/codes, google.golang.org/grpc/status, google.golang.org/protobuf/encoding/protojson, google.golang.org/protobuf/proto, io, log/slog, net/http, net/http/httptest, path, strconv, strings, testing, time, bufio, bytes, os, sync, net/url, github.com/prometheus/client_golang/prometheus, net, google.golang.org/grpc, google.golang.org/grpc/test/bufconn, google.golang.org/grpc/credentials/insecure, mime/multipart, image, image/png, encoding/json |
| adapter-secondary | context, crypto/rand, crypto/sha256, database/sql, embed, encoding/base64, encoding/hex, encoding/json, errors, fmt, github.com/golang-jwt/jwt/v5, github.com/google/uuid, github.com/jackc/pgx/v5, github.com/jackc/pgx/v5/pgconn, github.com/jackc/pgx/v5/pgxpool, github.com/jackc/pgx/v5/stdlib, github.com/pressly/goose/v3, github.com/prometheus/client_golang/prometheus, github.com/prometheus/client_golang/prometheus/promauto, github.com/redis/go-redis/v9, github.com/twmb/franz-go/pkg/kgo, go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc, golang.org/x/crypto/bcrypt, golang.org/x/image/draw, google.golang.org/grpc, google.golang.org/grpc/codes, google.golang.org/grpc/credentials/insecure, google.golang.org/grpc/status, image, image/gif, image/jpeg, image/png, log/slog, math/rand, os, path/filepath, strconv, strings, sync, sync/atomic, testing, time, bytes, net/http, github.com/cloudwego/eino, github.com/cloudwego/eino/components/model, github.com/cloudwego/eino/schema, github.com/cloudwego/eino-ext/components/model/openai, github.com/cloudwego/eino-ext, io, container/list, github.com/alicebob/miniredis/v2, net, encoding/json, net/http |
| app-config | strings, time |
| composition-root | context, github.com/redis/go-redis/v9, go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc, google.golang.org/grpc, google.golang.org/grpc/credentials/insecure, log/slog, os, os/signal, syscall, time, flag, fmt, sort, strings, github.com/modelcontextprotocol/go-sdk/mcp |
| domain | errors, fmt, sort, strings, testing, time, unicode/utf8 |
| pkg-config | github.com/caarlos0/env/v11, time, testing |
| pkg-kafka | context, fmt, github.com/twmb/franz-go/pkg/kgo, time, testing, os, github.com/twmb/franz-go/pkg/kadm, context, time, io, log/slog, github.com/someguy3021/hypermarket-platform/pkg/eventbus, github.com/twmb/franz-go/pkg/kgo |
| pkg-obs | context, go.opentelemetry.io/otel, go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc, go.opentelemetry.io/otel/propagation, go.opentelemetry.io/otel/sdk/resource, go.opentelemetry.io/otel/trace, log/slog, os, strings, sync, github.com/prometheus/client_golang/prometheus, testing, encoding/json |
| pkg-postgres | context, errors, fmt, github.com/jackc/pgx/v5/pgxpool, time, testing, os, github.com/someguy3021/hypermarket-platform/pkg/postgres |
| pkg-server | context, errors, fmt, github.com/go-chi/chi/v5, github.com/go-chi/chi/v5/middleware, github.com/prometheus/client_golang/prometheus, github.com/prometheus/client_golang/prometheus/promhttp, go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc, go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp, google.golang.org/grpc, google.golang.org/grpc/codes, google.golang.org/grpc/health, google.golang.org/grpc/reflection, google.golang.org/grpc/status, log/slog, net, net/http, runtime/debug, sync, time, testing, io |
| usecase | context, crypto/sha256, encoding/hex, encoding/json, errors, fmt, github.com/google/uuid, go.opentelemetry.io/otel, io, log/slog, sort, sync, testing, time, strings, strconv, encoding/base64, os, path/filepath, golang.org/x/sync/singleflight |
| pkg-eventbus | context, time |
| pkg-nats | context, fmt, sync, time, github.com/nats-io/nats.go, errors, testing, github.com/nats-io/nats-server/v2/server |

## Контракты узлов

| Роль | Контракт |
|---|---|
| storefront/pages | public-api (index.ts); slices: горизонтали между слайсами запрещены |
| storefront/widgets | public-api (index.ts); slices: горизонтали между слайсами запрещены |
| storefront/features | public-api (index.ts); slices: горизонтали между слайсами запрещены |
| storefront/entities | public-api (index.ts); slices: горизонтали между слайсами запрещены |
