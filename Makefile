MODELS ?= all
export MODELS

WAILS ?= $(firstword $(shell command -v wails 2>/dev/null) $(wildcard $(shell go env GOBIN)/wails) $(shell go env GOPATH)/bin/wails)
BAKE_MODELS_INTO_BINARY = -X main.modelsChosenAtBuildTime=$(MODELS)

BUNDLE_ID = com.wails.push-to-talk

.PHONY: help dev build test download-models reset-permissions quit-running-app

help:
	@echo "make dev              run the app with live reload"
	@echo "make build            quit the running app, build build/bin/push-to-talk.app, reset its permissions"
	@echo "make test             run the Go tests"
	@echo "make download-models  fetch the models into ./models"
	@echo "make reset-permissions  forget Accessibility and Input Monitoring grants from older builds"
	@echo
	@echo "All take MODELS=nemotron,parakeet,whisper (default: all). Now: MODELS=$(MODELS)"

download-models:
	@scripts/download-models.sh

dev: download-models
	PTT_MODELS=$(MODELS) $(WAILS) dev

build: download-models quit-running-app
	$(WAILS) build -ldflags "$(BAKE_MODELS_INTO_BINARY)"
	@$(MAKE) --no-print-directory reset-permissions
	@echo
	@echo "Permissions reset for the new build. Run: open build/bin/push-to-talk.app"

test: download-models
	PTT_MODELS=$(MODELS) go test -count=1 ./...

reset-permissions:
	-@tccutil reset Accessibility $(BUNDLE_ID)
	-@tccutil reset ListenEvent $(BUNDLE_ID)

quit-running-app:
	@if pgrep -qx push-to-talk; then \
		echo "Quitting the running Push to Talk so it gives Caps Lock back"; \
		osascript -e 'quit app id "$(BUNDLE_ID)"' || pkill -x push-to-talk; \
		for attempt in $$(seq 1 25); do pgrep -qx push-to-talk || break; sleep 0.2; done; \
		pkill -x push-to-talk || true; \
	fi
