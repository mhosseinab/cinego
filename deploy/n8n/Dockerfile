# syntax=docker/dockerfile:1
ARG GO_IMAGE=golang:1.26.11-alpine
ARG NODE_IMAGE=node:24.22.3-alpine
ARG N8N_IMAGE=docker.n8n.io/n8nio/n8n:2.50.7

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS cinego-build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/cinego ./cmd/cinego

FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS node-build
WORKDIR /src/n8n
COPY n8n/package.json n8n/package-lock.json ./
RUN npm ci --ignore-scripts
COPY n8n/ ./
RUN npm run build

FROM ${N8N_IMAGE}
ENV N8N_CUSTOM_EXTENSIONS=/opt/n8n-custom \
    NODE_PATH=/usr/local/lib/node_modules/n8n/node_modules \
    CINEGO_BINARY=/usr/local/bin/cinego \
    CINEGO_IMDB_CACHE_DIR=/home/node/.n8n/cinego-imdb-cache
COPY --from=cinego-build --chmod=0755 /out/cinego /usr/local/bin/cinego
COPY --from=node-build --chown=node:node /src/n8n/dist/ /opt/n8n-custom/
COPY LICENSE PROVENANCE.md THIRD_PARTY_NOTICES.md /usr/share/licenses/cinego/
COPY imdbpie/LICENSE imdbpie/NOTICE /usr/share/licenses/cinego/imdbpie/
USER node
