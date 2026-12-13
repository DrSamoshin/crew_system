# Code generated from the contract (api/openapi.yaml) and the SQL (backend/migrations,
# backend/queries) is never committed: CI, the Dockerfile and whoever builds by hand run
# `make generate` first.

SQLC         := github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
OAPI_CODEGEN := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
VERSION      ?= dev

.PHONY: generate generate-backend generate-web build

generate: generate-backend generate-web

# sqlc and oapi-codegen into backend/internal/gen/. Generation writes only generated code: it never
# touches go.mod or go.sum, so CI and the image build with exactly the committed go.sum. A task that
# adds a Go dependency runs `go mod tidy` itself, and the pre-commit hook checks it did.
generate-backend:
	cd backend && go run $(SQLC) generate
	mkdir -p backend/internal/gen/api
	cd backend && go run $(OAPI_CODEGEN) -config oapi-codegen.yaml ../api/openapi.yaml

# openapi-typescript into web/src/api/.
generate-web: web/node_modules
	cd web && npm run generate

# Installs exactly what web/package-lock.json records.
web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	touch web/node_modules

# The web is built and embedded in one binary, as the Dockerfile does.
build: generate
	cd web && npm run build
	find backend/internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R web/dist/. backend/internal/webui/dist/
	cd backend && go build -ldflags "-X main.version=$(VERSION)" -o bin/crew-system ./cmd/server
