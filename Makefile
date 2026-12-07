VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 darwin/arm64

.PHONY: build test lint vuln check dist docker n8n-build n8n-test release-package

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/cinego ./cmd/cinego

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
			-o dist/cinego-$$os-$$arch ./cmd/cinego || exit 1; \
	done

docker:
	docker build --build-arg VERSION=$(VERSION) -t cinego:$(VERSION) .

n8n-build:
	cd n8n && npm ci --ignore-scripts && npm run build

n8n-test: build
	cd n8n && npm ci --ignore-scripts && npm test && npm run check:registry && npm run test:integration

release-package: dist n8n-build
	./scripts/package-release.sh
