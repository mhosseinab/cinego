# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/imdbgo ./cmd/imdbgo

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/imdbgo /imdbgo
USER 65532:65532
VOLUME ["/data"]
ENV IMDBGO_DIR=/data/files IMDBGO_DB=sqlite:///data/imdb.db
EXPOSE 8080
ENTRYPOINT ["/imdbgo"]
CMD ["serve", "--addr", "0.0.0.0:8080"]
