# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/cinego ./cmd/cinego

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/cinego /cinego
COPY LICENSE PROVENANCE.md THIRD_PARTY_NOTICES.md /licenses/
COPY imdbpie/LICENSE imdbpie/NOTICE /licenses/imdbpie/
USER 65532:65532
VOLUME ["/data"]
ENV CINEGO_DIR=/data/files CINEGO_DB=sqlite:///data/imdb.db CINEGO_IMDB_CACHE_DIR=/data/imdb-cache
EXPOSE 8080
ENTRYPOINT ["/cinego"]
CMD ["serve", "--addr", "0.0.0.0:8080"]
