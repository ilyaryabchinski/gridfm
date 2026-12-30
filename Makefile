.PHONY: build lint lint-fix fmt vet test bench check clean install release release-windows release-macos distclean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
ARCH ?= $(shell go env GOARCH)

# Build flags omit source paths and stamp the version from the tag. Linux
# release archives normalize metadata for reproducibility.
BUILD_FLAGS = -trimpath -buildvcs=true -ldflags "-s -w -X main.version=$(VERSION)"
TAR_FLAGS = --sort=name --owner=0 --group=0 --numeric-owner --mtime='UTC 1970-01-01'

build:
	go build $(BUILD_FLAGS) -o bin/gridfm ./cmd/gridfm

lint:
	golangci-lint run

lint-fix:
	golangci-lint run --fix

fmt:
	golangci-lint fmt

vet:
	go vet ./...

test:
	go test ./...

bench:
	go test -run xxx -bench . -benchmem ./...

check: vet lint test

clean:
	rm -rf bin dist

install: build
	mkdir -p ~/.local/bin ~/.local/share/man/man1
	install -m755 bin/gridfm ~/.local/bin/gridfm
	install -m644 docs/gridfm.1 ~/.local/share/man/man1/gridfm.1

# release builds the release matrix into dist/ with checksums. CI runs
# the same recipe on a version tag.
release:
	rm -rf dist
	@mkdir -p dist
	set -e; for arch in amd64 arm64; do \
		mkdir -p dist/gridfm-$(VERSION)-linux-$$arch; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch \
			go build $(BUILD_FLAGS) -o dist/gridfm-$(VERSION)-linux-$$arch/gridfm ./cmd/gridfm; \
		cp README.md docs/gridfm.1 dist/gridfm-$(VERSION)-linux-$$arch/; \
		tar $(TAR_FLAGS) -czf dist/gridfm-$(VERSION)-linux-$$arch.tar.gz -C dist gridfm-$(VERSION)-linux-$$arch; \
	done
	$(MAKE) release-windows
	cd dist && sha256sum *.tar.gz *.zip > checksums.txt
	@echo "release artifacts in dist/"

# release-windows cross-compiles the Windows archives. Fixed timestamps, a
# fixed file order, and no extra fields keep the zip reproducible.
release-windows:
	@mkdir -p dist
	set -e; for arch in amd64 arm64; do \
		dir=gridfm-$(VERSION)-windows-$$arch; \
		mkdir -p dist/$$dir; \
		CGO_ENABLED=0 GOOS=windows GOARCH=$$arch \
			go build $(BUILD_FLAGS) -o dist/$$dir/gridfm.exe ./cmd/gridfm; \
		cp README.md dist/$$dir/; \
		TZ=UTC touch -d '1980-01-01 00:00:00' dist/$$dir/gridfm.exe dist/$$dir/README.md; \
		(cd dist && TZ=UTC zip -X -q $$dir.zip $$dir/README.md $$dir/gridfm.exe); \
	done

release-macos:
	rm -rf dist
	@mkdir -p dist
	mkdir -p dist/gridfm-$(VERSION)-darwin-$(ARCH)
	CGO_ENABLED=1 GOOS=darwin GOARCH=$(ARCH) \
		go build $(BUILD_FLAGS) -o dist/gridfm-$(VERSION)-darwin-$(ARCH)/gridfm ./cmd/gridfm
	cp README.md docs/gridfm.1 dist/gridfm-$(VERSION)-darwin-$(ARCH)/
	COPYFILE_DISABLE=1 tar -czf dist/gridfm-$(VERSION)-darwin-$(ARCH).tar.gz -C dist gridfm-$(VERSION)-darwin-$(ARCH)
	@echo "macOS release artifacts in dist/"

distclean: clean
