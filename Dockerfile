# syntax=docker/dockerfile:1
#
# Conn server image: conn server with Conn Lab embedded, plus conn-migrate.
#
#   docker build -t conn .
#   docker run --rm -p 8080:8080 -e CONN_DATABASE_URL=... conn
#
# The default command serves on 0.0.0.0:8080. Run migrations with the same
# image before a new server revision takes traffic:
#
#   docker run --rm -e CONN_DATABASE_URL=... --entrypoint /conn-migrate conn up
#
# Configuration comes only from the environment (see `conn server --help`).
# A release version never reads a .env file, and .dockerignore keeps one out
# of the build context.

ARG NODE_VERSION=26.13.1
ARG GO_VERSION=1.27.4

# --- Conn Lab ---------------------------------------------------------------
FROM node:${NODE_VERSION}-slim AS web
WORKDIR /src
RUN npm install --global pnpm@12.21.0

# Workspace manifests first, so dependency installs cache across code edits.
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/
COPY packages/contracts/package.json packages/contracts/
COPY packages/typescript-analyzer/package.json packages/typescript-analyzer/
RUN pnpm install --frozen-lockfile --filter @conn/web...

COPY tsconfig.base.json ./
# The Lab imports JSON schemas from contracts/v1.
COPY contracts contracts
COPY apps/web apps/web
COPY internal/webui/site internal/webui/site
RUN pnpm --filter @conn/web build

# --- conn and conn-migrate --------------------------------------------------
FROM golang:${GO_VERSION} AS server
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download

COPY cmd cmd
COPY contracts contracts
COPY internal internal
COPY --from=web /src/internal/webui/site internal/webui/site

# Any value other than "dev" makes this a release build that never reads .env.
ARG CONN_VERSION=container
RUN go build -trimpath -ldflags "-s -w -X main.version=${CONN_VERSION}" -o /out/conn ./cmd/conn \
 && go build -trimpath -ldflags "-s -w" -o /out/conn-migrate ./internal/cmd/conn-migrate

# --- runtime ----------------------------------------------------------------
# Static, CA certificates included (GitHub and PostgreSQL over TLS), non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/conn /conn
COPY --from=server /out/conn-migrate /conn-migrate
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/conn"]
CMD ["server", "--listen", "0.0.0.0:8080"]
