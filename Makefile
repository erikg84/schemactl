BINARY     := schemactl
INSTALL_DIR := $(HOME)/.local/bin
CMD_DIR    := ./cmd/schemactl
PKG_DIR    := ./pkg/schemactl

.PHONY: build install test clean

build:
	@echo "Building $(BINARY)..."
	cd $(CMD_DIR) && go build -o ../../$(BINARY) .
	@echo "Binary: ./$(BINARY)"

install: build
	@mkdir -p $(INSTALL_DIR)
	@cp $(BINARY) $(INSTALL_DIR)/$(BINARY)
	@echo "Installed to $(INSTALL_DIR)/$(BINARY)"

test:
	@echo "Running pkg tests..."
	cd $(PKG_DIR) && go test ./... -v
	@echo "Running cmd tests..."
	cd $(CMD_DIR) && go test ./... -v

clean:
	@rm -f $(BINARY)
	@echo "Cleaned."
