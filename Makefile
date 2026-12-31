# Link against Ubuntu's GTK / WebKit runtime sonames, no development packages needed.
export CGO_LDFLAGS_ALLOW := -l:lib[a-zA-Z0-9.-]+[.]so[.][0-9]+
# Some isolated build sessions can run the Go toolchain but not the Snap launcher.
GO ?= $(shell if [ "$$(command -v go)" = /snap/bin/go ] && [ -x /snap/go/current/bin/go ] && ! go version >/dev/null 2>&1; then echo /snap/go/current/bin/go; else echo go; fi)
ARCH = $(shell $(GO) env GOARCH)
DOCS = LICENSE NOTICE README.md docs/preview.png
.PHONY: all test run test-desktop package
all:
	$(GO) build -trimpath -ldflags="-s -w" -o shiji .
test:
	$(GO) test -race ./...
	node tests/quick.cjs
	node tests/tasks.cjs
test-desktop: all
	CC="$(CC)" python3 tests/desktop.py
	python3 tests/notifications.py
run: all
	./shiji
package: all
	mkdir -p dist
	tar -czf dist/shiji-linux-$(ARCH).tar.gz --transform='s,^,shiji/,' shiji $(DOCS)
	tar -czf dist/shiji-source.tar.gz --transform='s,^,shiji/,' $(DOCS) .gitignore Makefile go.mod *.go *.c *.h ui/* tests/*.c tests/*.cjs tests/*.py
