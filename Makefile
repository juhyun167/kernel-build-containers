BINARY = build_kernel
CMD = ./src/cmd/build_kernel
SRC = $(shell find src -name '*.go')
RUN_CONTAINER = run_build_container
PREFIX ?= /usr/local
BINDIR = $(PREFIX)/bin

.PHONY: all clean install uninstall

all: $(BINARY)

$(BINARY): $(SRC)
	go build -o $(BINARY) $(CMD)

clean:
	rm -f $(BINARY)

install: $(BINARY)
	install -d $(BINDIR)
	install -m 755 $(BINARY) $(BINDIR)/$(BINARY)
	install -m 755 $(RUN_CONTAINER) $(BINDIR)/$(RUN_CONTAINER)

uninstall:
	rm -f $(BINDIR)/$(BINARY)
	rm -f $(BINDIR)/$(RUN_CONTAINER)
