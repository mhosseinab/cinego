VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 darwin/arm64

.PHONY: build test lint vuln check dist docker

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/imdbgo ./cmd/imdbgo

test:
	go test -race -count=1 ./...

lint:
	go vet ./...
	golangci-lint run

vuln:
	govulncheck ./...

check: build lint test vuln

dist:
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		echo "building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o dist/imdbgo-$$os-$$arch ./cmd/imdbgo || exit 1; \
	done

docker:
	docker build --build-arg VERSION=$(VERSION) -t imdbgo:$(VERSION) .
