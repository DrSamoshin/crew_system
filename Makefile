# Code generated from the contract (api/openapi.yaml) and the SQL (backend/migrations,
# backend/queries) is never committed: CI, the Dockerfile and whoever builds by hand run
# `make generate` first.

SQLC         := github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
OAPI_CODEGEN := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
VERSION      ?= dev

.PHONY: generate generate-backend generate-web build

generate: generate-backend generate-web

# sqlc and oapi-codegen into backend/internal/gen/, then the module's requirements and sums
# for what the generated code imports.
generate-backend:
	cd backend && go run $(SQLC) generate
	mkdir -p backend/internal/gen/api
	cd backend && go run $(OAPI_CODEGEN) -config oapi-codegen.yaml ../api/openapi.yaml
	cd backend && go mod tidy

# openapi-typescript into web/src/api/.
generate-web: web/node_modules
	cd web && npm run generate

web/node_modules: web/package.json
	cd web && npm install
	touch web/node_modules

# The web is built and embedded in one binary, as the Dockerfile does.
build: generate
	cd web && npm run build
	find backend/internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R web/dist/. backend/internal/webui/dist/
	cd backend && go build -ldflags "-X main.version=$(VERSION)" -o bin/crew-system ./cmd/server
