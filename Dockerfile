# syntax=docker/dockerfile:1
# GFPV Link server: one static Go binary with the web app embedded, SQLite in /data.
#   docker compose up -d --build        run it (see compose.yaml)
#   docker build --target test .        run the server and web app tests

# --- web app (Svelte + Vite) ------------------------------------------------
FROM node:22-alpine AS web-deps
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-fund --no-audit

FROM web-deps AS web
COPY web/ ./
RUN npm run build

FROM web-deps AS web-test
COPY web/ ./
COPY server/testdata/ /src/server/testdata/
RUN npm test && touch /web-tests-passed

# --- server -------------------------------------------------------------------
FROM golang:1.26-alpine AS go-deps
WORKDIR /src/server
ENV CGO_ENABLED=0
COPY server/go.mod server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

FROM go-deps AS test
COPY server/ ./
COPY --from=web-test /web-tests-passed /tmp/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    test -z "$(gofmt -l .)" && go vet ./... && go test ./...

FROM go-deps AS build
COPY server/ ./
COPY --from=web /src/server/internal/site/dist/app/ ./internal/site/dist/app/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/gfpvlink . && mkdir -p /out/data

# --- runtime ------------------------------------------------------------------
FROM scratch
COPY --from=build /out/gfpvlink /usr/local/bin/gfpvlink
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
ENV GFPV_LISTEN=:8080 GFPV_DB=/data/gfpvlink.sqlite
EXPOSE 8080
VOLUME /data
HEALTHCHECK --interval=30s --timeout=5s CMD ["gfpvlink", "healthcheck"]
ENTRYPOINT ["gfpvlink"]
CMD ["serve"]
