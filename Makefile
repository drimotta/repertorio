# SPDX-License-Identifier: AGPL-3.0-or-later

APP_NAME    := repertorio
CLI_NAME    := repertorio-cli
TIMESTAMP   := $(shell date -u +%Y%m%dT%H%M%SZ)
BUILD_DIR   := target/build
RELEASE_DIR := target/release
ARCHIVE     := $(RELEASE_DIR)/$(TIMESTAMP).tgz

# Files are recorded as owned by root. Unpacking as root would otherwise give
# them to whichever server account has the same ID as the person who built them,
# and that account could replace the program. BSD tar (macOS) and GNU tar name
# the options differently.
TAR_OWNER   := $(if $(findstring bsdtar,$(shell tar --version)),--uid 0 --gid 0 --uname root --gname root,--owner=root:0 --group=root:0)

.PHONY: all generate assets test build-linux-amd64 package clean

all: package

generate:
	go tool templ generate

assets:
	go run ./cmd/assetbuild -in cmd/repertorio/web -out cmd/repertorio/dist

test: generate assets
	go test ./...

build-linux-amd64: generate assets
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(BUILD_DIR)/$(APP_NAME) ./cmd/repertorio
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(BUILD_DIR)/$(CLI_NAME) ./cmd/repertorio-cli

package: build-linux-amd64
	@mkdir -p $(RELEASE_DIR)
	cp LICENSE $(BUILD_DIR)/LICENSE
	cp deploy/repertorio.service $(BUILD_DIR)/repertorio.service
	COPYFILE_DISABLE=1 tar --no-xattrs $(TAR_OWNER) -czf $(ARCHIVE) -C $(BUILD_DIR) $(APP_NAME) $(CLI_NAME) LICENSE repertorio.service
	@echo "Packaged $(ARCHIVE)"

clean:
	rm -rf target/ cmd/repertorio/dist/
