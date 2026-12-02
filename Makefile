# Hypermarket Platform — developer commands.
# Local (Windows) runs may not have make: every target is a plain command
# you can copy-paste into the shell. CI and WSL use make directly.

PROTOC_BIN ?= $(HOME)/go/bin
PATH := $(PROTOC_BIN):$(PATH)

.PHONY: proto lint tidy build vet test compose-up compose-down

## proto — regenerate Go code from proto contracts and lint them
proto:
	cd api && buf lint && buf generate

## tidy — sync go.mod files across the workspace
tidy:
	go work sync
	cd api && go mod tidy
	cd pkg && go mod tidy
	cd services/catalog && go mod tidy
	cd services/gateway && go mod tidy

## build — compile all Go modules (workspace has no root module, so ./... is per module)
build:
	for m in api pkg services/catalog services/gateway services/inventory services/checkout services/notifications services/cart; do (cd $$m && go build ./...); done

## vet — static analysis across the workspace
vet:
	for m in api pkg services/catalog services/gateway services/inventory services/checkout services/notifications services/cart; do (cd $$m && go vet ./...); done

## test — unit tests across the workspace
test:
	for m in api pkg services/catalog services/gateway services/inventory services/checkout services/notifications services/cart; do (cd $$m && go test ./...); done

## compose-up — build and run the local stack (Docker in WSL2)
compose-up:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && docker compose -f deploy/docker-compose.yml --env-file .env up -d --build"

## compose-down — stop the local stack
compose-down:
	wsl.exe -d Ubuntu-24.04 -- bash -lc "cd '/mnt/d/()Store/dev/0_Personal/hypermarket-platform' && docker compose -f deploy/docker-compose.yml --env-file .env down -v"
