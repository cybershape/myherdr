MYGO_VERSION = $(shell go list -m -f '{{.Version}}' github.com/egoist/mygo)
MYGO = go run github.com/egoist/mygo/cmd/mygo@$(MYGO_VERSION)
ARCH ?= $(shell go env GOARCH)
APP = build/darwin-$(ARCH)/MyHerdr.app
INSTALL_DIR ?= /Applications

.PHONY: build dev app dmg install

build:
	go build -o myherdr .

dev:
	$(MYGO) dev

app:
	$(MYGO) build -platform darwin/$(ARCH) -skip-dmg

dmg:
	$(MYGO) build -platform darwin/$(ARCH)

install: app
	ditto "$(APP)" "$(INSTALL_DIR)/MyHerdr.app"
