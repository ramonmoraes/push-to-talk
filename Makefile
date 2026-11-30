# Push to Talk — local speech-to-text.
#
# Every target takes MODELS: a comma-separated list of nemotron, parakeet, whisper
# (default: all). Examples:
#   make dev MODELS=nemotron
#   make build MODELS=nemotron,parakeet
#   make test MODELS=whisper
#   make download-models MODELS=parakeet

MODELS ?= all
export MODELS

# Wails CLI: on PATH, or where `go install` put it.
WAILS ?= $(firstword $(shell command -v wails 2>/dev/null) $(wildcard $(shell go env GOBIN)/wails) $(shell go env GOPATH)/bin/wails)

.PHONY: help dev build test download-models

help:
	@echo "make dev              run the app with live reload"
	@echo "make build            build build/bin/push-to-talk.app"
	@echo "make test             run the Go tests"
	@echo "make download-models  fetch the models into ./models"
	@echo
	@echo "All take MODELS=nemotron,parakeet,whisper (default: all). Now: MODELS=$(MODELS)"

download-models:
	@scripts/download-models.sh

# The app reads PTT_MODELS at startup.
dev: download-models
	PTT_MODELS=$(MODELS) $(WAILS) dev

# A built app does not see this environment, so the list is baked into the binary.
build: download-models
	$(WAILS) build -ldflags "-X main.buildModels=$(MODELS)"

test: download-models
	PTT_MODELS=$(MODELS) go test -count=1 ./...
