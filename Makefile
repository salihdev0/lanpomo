SHELL := /bin/bash
GO ?= go
NPM ?= npm

.PHONY: help generate assets build test check run dev macos-app

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "}; /^[a-zA-Z0-9_.-]+:.*## / {printf "\033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

generate: ## Regenerate templ output
	templ generate

assets: ## Build browser assets with Vite
	$(NPM) run build

build: generate assets ## Build the Go app
	$(GO) build ./cmd/lanpomo

test: ## Run Go tests
	$(GO) test ./...

check: generate assets test build ## Run local verification

run: generate assets ## Run the LAN Pomodoro server
	$(GO) run ./cmd/lanpomo

dev: generate ## Run the server in dev mode with Vite asset URLs
	LANPOMO_DEV=1 $(GO) run ./cmd/lanpomo

macos-app: generate assets ## Build a local macOS .app bundle in dist/
	mkdir -p dist/Lanpomo.app/Contents/MacOS dist/Lanpomo.app/Contents/Resources
	$(GO) build -o dist/Lanpomo.app/Contents/MacOS/Lanpomo ./cmd/lanpomo-macos
	install -m 0644 deployments/macos/Info.plist dist/Lanpomo.app/Contents/Info.plist
