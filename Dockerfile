# syntax=docker/dockerfile:1
# One image: the web is built, embedded in the Go binary with go:embed, and one process serves
# / and /v1. Code is generated here from the contract and the SQL; none of it is committed.

FROM node:26.15 AS web
WORKDIR /src
COPY Makefile ./
COPY api/ api/
COPY web/ web/
RUN make generate-web && cd web && npm run build

FROM golang:1.27.5 AS backend
WORKDIR /src
COPY Makefile ./
COPY api/ api/
COPY backend/ backend/
RUN make generate-backend
COPY --from=web /src/web/dist/ backend/internal/webui/dist/
ARG VERSION=dev
RUN cd backend && CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/crew-system ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /out/crew-system /usr/local/bin/crew-system
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/crew-system"]
