# Build and install the macOS app from this checkout. Run `make help`.

APP_NAME := Echo Music
BUNDLE   := $(APP_NAME).app

# Build for this Mac unless told otherwise: make mac-build ARCH=amd64
ARCH     ?= $(shell uname -m | sed 's/x86_64/amd64/')
PLATFORM := darwin-$(ARCH)
DIST     := dist
BUILT    := $(DIST)/$(PLATFORM)/$(BUNDLE)

# Always /Applications. INSTALL_DIR exists only so the install can be tried somewhere harmless.
INSTALL_DIR ?= /Applications
DEST        := $(INSTALL_DIR)/$(BUNDLE)

# Ad-hoc signed unless you have a Developer ID: make mac-install SIGN_IDENTITY="Developer ID Application: ..."
SIGN_IDENTITY ?=

# True while the installed copy is running (matched by its exact executable path).
RUNNING = ps -axo comm= | grep -Fxq "$(DEST)/Contents/MacOS/$(APP_NAME)"

.DEFAULT_GOAL := help
.PHONY: help mac-build mac-install

help:
	@echo "make mac-build    build $(BUNDLE) into $(DIST)/ for $(PLATFORM)"
	@echo "make mac-install  build, quit the running app, replace $(DEST), reopen it"
	@echo ""
	@echo "Options: ARCH=arm64|amd64  NO_OPEN=1  SIGN_IDENTITY=..."
	@echo "Settings, cookies and history live in ~/Library/Application Support and are never touched."

# The bundled ffmpeg, yt-dlp and QuickJS are fetched only when this platform's are missing.
resources/$(PLATFORM)/bin/ffmpeg:
	scripts/fetch-tools.sh $(PLATFORM)

mac-build: resources/$(PLATFORM)/bin/ffmpeg
	go tool mygo build -o $(DIST) -platform darwin/$(ARCH) -skip-dmg $(if $(SIGN_IDENTITY),-sign "$(SIGN_IDENTITY)")

mac-install: mac-build
	@test -d "$(BUILT)" || { echo "make: $(BUILT) was not built" >&2; exit 1; }
	@[ -w "$(INSTALL_DIR)" ] || { echo "make: cannot write to $(INSTALL_DIR)" >&2; exit 1; }
	@if $(RUNNING); then \
		echo "Quitting $(APP_NAME)..."; \
		osascript -e 'with timeout of 5 seconds' -e 'tell application "$(DEST)" to quit' -e 'end timeout' >/dev/null 2>&1 || true; \
		for i in $$(seq 1 10); do $(RUNNING) || break; sleep 0.5; done; \
		if $(RUNNING); then \
			echo "Still running; asking it to terminate..."; \
			ps -axo pid=,comm= | grep -F " $(DEST)/Contents/MacOS/$(APP_NAME)" | awk '{print $$1}' | xargs kill -TERM; \
			for i in $$(seq 1 20); do $(RUNNING) || break; sleep 0.5; done; \
		fi; \
		if $(RUNNING); then echo "make: $(APP_NAME) is still running; quit it and run make again" >&2; exit 1; fi; \
	fi
	@echo "Installing $(BUNDLE) to $(INSTALL_DIR)"
	@rm -rf "$(DEST).new" && ditto "$(BUILT)" "$(DEST).new" && rm -rf "$(DEST)" && mv "$(DEST).new" "$(DEST)"
	@[ -n "$(NO_OPEN)" ] || { echo "Opening $(APP_NAME)"; open "$(DEST)"; }
	@echo "Installed $(DEST)"
