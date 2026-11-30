MODELS ?= all
export MODELS

WAILS ?= $(firstword $(shell command -v wails 2>/dev/null) $(wildcard $(shell go env GOBIN)/wails) $(shell go env GOPATH)/bin/wails)
BAKE_MODELS_INTO_BINARY = -X main.modelsChosenAtBuildTime=$(MODELS)

BUNDLE_ID = com.wails.push-to-talk

.PHONY: help dev build test download-models reset-permissions

help:
	@echo "make dev              run the app with live reload"
	@echo "make build            build build/bin/push-to-talk.app"
	@echo "make test             run the Go tests"
	@echo "make download-models  fetch the models into ./models"
	@echo "make reset-permissions  forget Accessibility and Input Monitoring grants from older builds"
	@echo
	@echo "All take MODELS=nemotron,parakeet,whisper (default: all). Now: MODELS=$(MODELS)"

download-models:
	@scripts/download-models.sh

dev: download-models
	PTT_MODELS=$(MODELS) $(WAILS) dev

build: download-models
	$(WAILS) build -ldflags "$(BAKE_MODELS_INTO_BINARY)"

test: download-models
	PTT_MODELS=$(MODELS) go test -count=1 ./...

reset-permissions:
	-tccutil reset Accessibility $(BUNDLE_ID)
	-tccutil reset ListenEvent $(BUNDLE_ID)
