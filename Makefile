### SIMPLE MAKEFILE TEMPLATE FOR GO PROJECTS ###

## Set your project-specific stuff here
NAME := goradio
BIN_DIR := ./build
MAIN_DIR := ./cmd
FRONTEND_DIR := ./public
FRONTEND_DIST_DIR := $(FRONTEND_DIR)/dist

## ----
## DO NOT EDIT BELOW THIS LINE ##
## ----

GO := go

# Automatically append .exe if on Windows and pick the correct commands
ifeq ($(OS),Windows_NT)
	EXE := .exe
	RM := rmdir /S /Q
	MKDIR := if not exist $(BIN_DIR) mkdir $(BIN_DIR)
else
	EXE :=
	RM := rm -rf
	MKDIR := mkdir -p $(BIN_DIR)
endif

# Builds both the frontend and Go project. The binary embeds the frontend as a
# fallback; a running server also reads public/dist/ from disk when present.
.PHONY: build
build: build-frontend build-backend

# Builds the frontend assets embedded by the Go server.
.PHONY: build-frontend
build-frontend:
	cd $(FRONTEND_DIR) && bun run build

# Builds the Go backend.
.PHONY: build-backend
build-backend:
	@$(MKDIR)
	$(GO) build -o $(BIN_DIR)/$(NAME)$(EXE) $(MAIN_DIR)/main.go

# Cleans up Go and frontend build directories.
.PHONY: clean
clean:
	@$(RM) $(BIN_DIR) $(FRONTEND_DIST_DIR)

# Generates enums based on `//go:generate go-enum ...` directives.
.PHONY: enum
enum:
	$(GO) generate ./pkg/...

# Runs the project
.PHONY: run
run:
	$(GO) run $(MAIN_DIR)/main.go
