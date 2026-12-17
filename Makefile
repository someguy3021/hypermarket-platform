# Hypermarket Platform — developer commands.
# Local (Windows) runs may not have make: every target is a plain command
# you can copy-paste into the shell. CI and WSL use make directly.

MODULES := api pkg services/catalog services/gateway services/inventory \
	services/checkout services/notifications services/cart services/auth \
	services/payments services/reviews services/admin services/media services/analytics \
	services/inference services/assistant

.PHONY: proto tidy build vet test coverage arch eval py-gen py-test stack-up stack-stop compose-up compose-down smoke load load-rw

## proto — regenerate Go code from proto contracts and lint them
proto:
	cd api && buf lint && buf generate

## tidy — sync go.mod files across the workspace
tidy:
	go work sync
	for m in $(MODULES); do (cd $$m && go mod tidy); done

## build — compile all Go modules (workspace has no root module, so per module)
build:
	for m in $(MODULES); do (cd $$m && go build ./...); done

## vet — static analysis across the workspace
vet:
	for m in $(MODULES); do (cd $$m && go vet ./...); done

## test — unit tests across the workspace
test:
	for m in $(MODULES); do (cd $$m && go test ./...); done

## coverage — merged go test -coverprofile per module (go.work has no root
## module, so profiles are produced per module and concatenated; duplicate
## lines across modules are kept — readers tolerate them) + devst coverage
coverage:
	rm -f coverage.out
	## profile inside each module dir (module depth varies: api/pkg are 1,
	## services/* are 2 levels deep - a shared covtmp path cannot fit both)
	first=1; for m in $(MODULES); do \
	  (cd $$m && go test -coverprofile=_cov.out -coverpkg=./... ./... >/dev/null 2>&1); \
	  if [ -f $$m/_cov.out ]; then \
	    if [ $$first -eq 1 ]; then head -1 $$m/_cov.out > coverage.out; first=0; fi; \
	    grep -v "^mode:" $$m/_cov.out >> coverage.out; rm -f $$m/_cov.out; \
	  fi; \
	done
	D:/()Store/_tools/devst/devst.exe coverage --report coverage.out

## eval — golden-set regression suite against a live assistant (roadmap E6).
## Needs the stack up: make compose-up && make smoke first.
##   make eval                              # judge off
##   make eval EVAL_INFERENCE_URL=http://localhost:8091   # judge on
EVAL_ADDR ?= localhost:50061
EVAL_INFERENCE_URL ?=
eval:
	cd services/assistant && go run ./cmd/eval -set ../../docs/evals/golden-set.jsonl

## py-gen — regenerate the assistant-py gRPC stubs from api/proto (pytest
## needs them; the Docker image generates them at build)
py-gen:
	python -m grpc_tools.protoc -I api/proto 		--python_out=assistant-py/assistant_py/gen 		--grpc_python_out=assistant-py/assistant_py/gen 		api/proto/hm/assistant/v1/assistant.proto 		api/proto/hm/catalog/v1/catalog.proto 		api/proto/hm/inventory/v1/inventory.proto 		api/proto/hm/cart/v1/cart.proto

## py-test — assistant-py pytest suite (auto-generates stubs first)
py-test: py-gen
	cd assistant-py && python -m pytest tests/

## arch — enforce Clean Architecture boundaries (devst graph, [edge] rules)
arch:
	D:/()Store/_tools/devst/devst.exe arch check

## stack-up — robust everyday bring-up, safe on a cold VM (after Windows
## reboot or a WSL idle kill): waits for the docker engine, compose up,
## waits for postgres healthy (crash recovery after an unclean kill),
## then prints container status. Use this instead of bare compose-up.
## Usage: make stack-up [ENV=.env] [BUILD=1]
stack-up:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "bash '/mnt/d/()Store/dev/0_Personal/hypermarket-platform/deploy/stack-up.sh' $(ENV) $(if $(BUILD),--build)"

## stack-stop — graceful stop before Windows shutdown / wsl --shutdown:
## postgres checkpoints cleanly, so the next stack-up skips WAL recovery.
## Volumes and containers are kept.
stack-stop:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && docker compose -f deploy/docker-compose.yml --env-file $(ENV) stop"

## compose-up — build and run the local stack (Docker in WSL2).
## ENV selects the deploy profile env-file (04-deploy-profiles.md):
##   make compose-up ENV=.env.lite   (Redpanda/Tempo/VM)
##   make compose-up ENV=.env.nano   (NATS JetStream)
##   make compose-up ENV=.env.edge   (Nisshi experiment)
ENV ?= .env
compose-up:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && docker compose -f deploy/docker-compose.yml --env-file $(ENV) up -d --build"

## compose-down — stop the local stack and wipe volumes (same ENV as up)
compose-down:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && docker compose -f deploy/docker-compose.yml --env-file $(ENV) down -v"

## smoke — end-to-end checks against the running stack (reads the same ENV)
smoke:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && SMOKE_ENV=$(ENV) bash deploy/smoke.sh"

## load — run a k6 scenario via docker (no host k6 install needed).
## usage: make load SCENARIO=checkout.js
SCENARIO ?= checkout.js
BASE_URL ?= http://localhost:8090
load:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "docker run --rm --add-host=host.docker.internal:host-gateway -e BASE_URL=$(BASE_URL) -v '/mnt/d/()Store/dev/0_Personal/hypermarket-platform/load':/scenarios grafana/k6:0.54.0 run /scenarios/$(SCENARIO)"

## load-rw — k6 with results pushed to the ACTIVE metrics engine
## (K6_RW_URL comes from the profile env-file: prometheus:9090 in full,
## victoriametrics:8428 in lite/nano/edge — Grafana sees them live)
load-rw:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && docker run --rm --network hypermarket_default -e BASE_URL=http://gateway:8080 -e K6_PROMETHEUS_RW_SERVER_URL=$$(grep -E '^K6_RW_URL=' $(ENV) | cut -d= -f2- | tr -d '\"') -v '/mnt/d/()Store/dev/0_Personal/hypermarket-platform/load':/scenarios grafana/k6:0.54.0 run --out experimental-prometheus-rw /scenarios/$(SCENARIO)"
