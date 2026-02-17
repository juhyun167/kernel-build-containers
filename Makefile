BINARY = build_kernel
SRC = build_kernel.go
PREFIX ?= /usr/local
BINDIR = $(PREFIX)/bin

.PHONY: all clean install uninstall

all: $(BINARY)

$(BINARY): $(SRC)
	go build -o $(BINARY) $(SRC)

clean:
	rm -f $(BINARY)

install: $(BINARY)
	install -d $(BINDIR)
	install -m 755 $(BINARY) $(BINDIR)/$(BINARY)

uninstall:
	rm -f $(BINDIR)/$(BINARY)
