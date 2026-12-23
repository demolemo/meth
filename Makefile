# meth - build and install
#
# go-sqlite3 is a cgo package. With CGO_ENABLED=0 it still compiles and then
# fails at runtime with "Binary was compiled with 'CGO_ENABLED=0' ... This is
# a stub", so pin it here rather than inherit a broken value from the shell.
export CGO_ENABLED = 1

METH_BINARY := meth
METHD_BINARY := methd
METH_PKG  := ./cmd/meth
METHD_PKG := ./cmd/methd


# install target, override with: make install PREFIX=/usr/local
PREFIX ?= $(HOME)/.local
BINDIR := $(PREFIX)/bin

.PHONY: all build build-meth build-methd 
.PHONY: install install-meth install-methd 
.PHONY: uninstall uninstall-meth uninstall-methd
.PHONY: test vet fmt clean

all: build

build: build-meth build-methd

build-meth:
	go build -o bin/$(METH_BINARY) $(METH_PKG)

build-methd:
	go build -o bin/$(METHD_BINARY) $(METHD_PKG)

install: install-meth install-methd

install-meth: build-meth
	install -d $(BINDIR)
	install -m 0755 bin/$(METH_BINARY) $(BINDIR)/$(METH_BINARY)
	@echo "installed $(BINDIR)/$(METH_BINARY)"
	@case ":$$PATH:" in \
		*":$(BINDIR):"*) ;; \
		*) echo; \
		   echo "warning: $(BINDIR) is not on your PATH, so '$(BINARY)' will not be found."; \
		   echo "add this to ~/.zshrc:"; \
		   echo "    export PATH=\"$(BINDIR):\$$PATH\"";; \
	esac

install-methd: build-methd
	install -d $(BINDIR)
	install -m 0755 bin/$(METHD_BINARY) $(BINDIR)/$(METHD_BINARY)
	@echo "installed $(BINDIR)/$(METHD_BINARY)"
	@case ":$$PATH:" in \
		*":$(BINDIR):"*) ;; \
		*) echo; \
		   echo "warning: $(BINDIR) is not on your PATH, so '$(BINARY)' will not be found."; \
		   echo "add this to ~/.zshrc:"; \
		   echo "    export PATH=\"$(BINDIR):\$$PATH\"";; \
	esac

uninstall: uninstall-meth uninstall-meth

uninstall-meth:
	rm -f $(BINDIR)/$(METH_BINARY)

uninstall-methd:
	rm -f $(BINDIR)/$(METHD_BINARY)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

clean:
	rm -rf bin
