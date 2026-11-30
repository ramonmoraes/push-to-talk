MODELS ?= all
export MODELS

WAILS ?= $(firstword $(shell command -v wails 2>/dev/null) $(wildcard $(shell go env GOBIN)/wails) $(shell go env GOPATH)/bin/wails)
BAKE_MODELS_INTO_BINARY = -X main.modelsChosenAtBuildTime=$(MODELS)

BUNDLE_ID = com.wails.push-to-talk
INSTALLED_APP = /Applications/push-to-talk.app
APP_SUPPORT_DIR = $(HOME)/Library/Application Support/Push to Talk
SHARED_MODELS_LINK = $(APP_SUPPORT_DIR)/models

.PHONY: help dev build install link-models-for-installed-app test download-models reset-permissions quit-running-app

help:
	@echo "make dev              run the app with live reload"
	@echo "make build            quit the running app, build build/bin/push-to-talk.app, reset its permissions"
	@echo "make install          build, copy the app to /Applications, point it at ./models (no second download)"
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

install: build link-models-for-installed-app
	rm -rf "$(INSTALLED_APP)"
	ditto build/bin/push-to-talk.app "$(INSTALLED_APP)"
	@echo
	@echo "Installed. Run: open $(INSTALLED_APP)"

link-models-for-installed-app:
	@mkdir -p "$(APP_SUPPORT_DIR)"
	@if [ -e "$(SHARED_MODELS_LINK)" ] && [ ! -L "$(SHARED_MODELS_LINK)" ]; then \
		echo "Leaving $(SHARED_MODELS_LINK) alone: it is a real folder, not a link"; \
	else \
		ln -sfn "$(CURDIR)/models" "$(SHARED_MODELS_LINK)"; \
		echo "Linked $(SHARED_MODELS_LINK) -> $(CURDIR)/models"; \
	fi

test: download-models
	PTT_MODELS=$(MODELS) go test -count=1 ./...

reset-permissions:
	-@tccutil reset Accessibility $(BUNDLE_ID)
	-@tccutil reset ListenEvent $(BUNDLE_ID)

quit-running-app:
	@if pgrep -qx push-to-talk; then \
		echo "Quitting the running Push to Talk so it gives Caps Lock back"; \
		osascript -e 'quit app id "$(BUNDLE_ID)"' >/dev/null 2>&1 || true; \
		for attempt in $$(seq 1 25); do pgrep -qx push-to-talk || break; sleep 0.2; done; \
		pkill -x push-to-talk || true; \
	fi
