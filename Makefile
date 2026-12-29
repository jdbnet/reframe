.DEFAULT_GOAL := help
VERSION ?= dev
LDFLAGS := -s -w -X github.com/jdbnet/reframe/internal/version.Version=$(VERSION)

.PHONY: help setup dev dev-api dev-ui ui build desktop test
help: ## Show targets
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z0-9_-]+:.*##/ {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

setup: ## Install UI packages and create .env
	cd ui && npm ci
	@test -f .env || cp .env.example .env

dev: ## Run the API and the UI dev server (http://localhost:4200)
	$(MAKE) -j2 dev-api dev-ui

dev-api:
	go run ./cmd/reframe

dev-ui:
	cd ui && npm start

ui: ## Build the web UI into ui/dist
	cd ui && npm run build

build: ui ## Build the server binary (cgo, for WebP)
	CGO_ENABLED=1 go build -trimpath -ldflags "$(LDFLAGS)" -o reframe ./cmd/reframe

desktop: ui ## Build the desktop binary (needs GTK 3 and WebKitGTK 4.1)
	CGO_ENABLED=1 go build -trimpath -tags desktop,gtk3,production -ldflags "$(LDFLAGS)" -o cmd/reframe/build/bin/reframe ./cmd/reframe

test: ## Run every check the release workflow runs
	cd ui && npm test && npm run build
	test -z "$$(gofmt -l cmd internal ui/ui.go)"
	go vet ./...
	go test ./...
	go vet -tags desktop,gtk3 ./...
.PHONY: docker
docker: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t reframe:$(VERSION) .
.PHONY: package
package: desktop ## Build the .deb and Arch packages (needs nfpm)
	mkdir -p dist
	ARCH=amd64 VERSION=$(VERSION:dev=0.0.0) nfpm package --packager deb --config nfpm.yaml --target dist/
	ARCH=amd64 VERSION=$(VERSION:dev=0.0.0) nfpm package --packager archlinux --config nfpm.yaml --target dist/
