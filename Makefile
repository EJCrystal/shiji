# Link against Ubuntu's GTK / WebKit runtime sonames, no development packages needed.
export CGO_LDFLAGS_ALLOW := -l:lib[a-zA-Z0-9.-]+[.]so[.][0-9]+
# Some isolated build sessions can run the Go toolchain but not the Snap launcher.
GO ?= $(shell if [ "$$(command -v go)" = /snap/bin/go ] && [ -x /snap/go/current/bin/go ] && ! go version >/dev/null 2>&1; then echo /snap/go/current/bin/go; else echo go; fi)
PYTHON ?= python3
VERSION := $(shell cat VERSION)
ARCH = $(shell $(GO) env GOARCH)
DOCS = LICENSE NOTICE README.md docs/preview.png

.PHONY: all test vet run test-desktop deb test-package archives package
all:
	$(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o shiji ./cmd/shiji

run: all
	./shiji

test:
	$(GO) test -race ./...
	node tests/quick.cjs
	node tests/ai.cjs
	node tests/tasks.cjs

vet:
	$(GO) vet ./...
	$(CC) -fsyntax-only -Wall -Wextra -Werror internal/desktop/*.c

test-desktop: all
	CC="$(CC)" $(PYTHON) tests/desktop.py
	$(PYTHON) tests/notifications.py

deb: all
	bash packaging/build-deb.sh "$(VERSION)" "$(ARCH)"

test-package: deb
	bash tests/package.sh "$(VERSION)" "$(ARCH)"

archives: all
	mkdir -p dist
	tar -czf dist/shiji-linux-$(ARCH).tar.gz --transform='s,^,shiji/,' shiji $(DOCS)
	tar -czf dist/shiji-source.tar.gz --transform='s,^,shiji/,' $(DOCS) .gitignore .github/workflows \
		Makefile VERSION go.mod cmd internal ui packaging tests/*.c tests/*.cjs tests/*.py tests/*.sh

package: archives deb
