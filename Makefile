BUILD_KERNEL = build_kernel
BUILD_KERNEL_CMD = ./src/cmd/build_kernel
BUILD_CONTAINER = build_container
BUILD_CONTAINER_CMD = ./src/cmd/build_container
BINARIES = $(BUILD_KERNEL) $(BUILD_CONTAINER)
SRC = $(shell find src -name '*.go')
RUN_CONTAINER = run_build_container
PREFIX ?= $(HOME)/.local
BINDIR = $(PREFIX)/bin

.PHONY: all clean install uninstall

all: $(BINARIES)

$(BUILD_KERNEL): $(SRC)
	go build -o $(BUILD_KERNEL) $(BUILD_KERNEL_CMD)

$(BUILD_CONTAINER): $(SRC)
	go build -o $(BUILD_CONTAINER) $(BUILD_CONTAINER_CMD)

clean:
	rm -f $(BINARIES)

install: $(BINARIES)
	install -d $(BINDIR)
	install -m 755 $(BUILD_KERNEL) $(BINDIR)/$(BUILD_KERNEL)
	install -m 755 $(BUILD_CONTAINER) $(BINDIR)/$(BUILD_CONTAINER)
	install -m 755 $(RUN_CONTAINER) $(BINDIR)/$(RUN_CONTAINER)

uninstall:
	rm -f $(BINDIR)/$(BUILD_KERNEL)
	rm -f $(BINDIR)/$(BUILD_CONTAINER)
	rm -f $(BINDIR)/$(RUN_CONTAINER)
