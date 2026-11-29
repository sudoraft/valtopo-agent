# Development shortcuts for the Valtopo agent. Run "make" to list them.
#
# Everything local lives in .data/ (git-ignored): the database, the generated admin password and dev binaries.
# Only "make ui" and "make ui-dev" need Bun; every other target needs Go alone.

SERVER  ?= http://localhost:8080
# Address of the local UI for this run (e.g. make run LISTEN=127.0.0.1:7879 when another agent already uses 7878).
LISTEN  ?= 127.0.0.1:7878
VERSION ?= 1.0.0-dev
TOKEN_ID     ?=
TOKEN_SECRET ?=

# The data directory is fixed on purpose: "make reset" deletes it, so it must never be overridable to another path.
DATA    := ./.data
PKG     := github.com/sudoraft/valtopo-agent/internal/buildinfo
BINARY  := $(DATA)/valtopo-agent
UI_URL  := http://$(LISTEN)

.DEFAULT_GOAL := help
.PHONY: help run run-local build build-local test vet fmt check preview status ui ui-dev reset clean

help: ## List the targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  \033[36mmake %-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo
	@echo "  Variables: SERVER=$(SERVER)  TOKEN_ID=vt_id_…  TOKEN_SECRET=vt_sec_…  VERSION=$(VERSION)"

run: ## Run the agent locally with its UI on 127.0.0.1:7878 (no server, nothing is sent; LISTEN=… for another port)
	@mkdir -p $(DATA)
	@echo "→ UI: $(UI_URL)  (the admin password is printed once on the first run; 'make reset' starts over)"
	VALTOPO_DATA_DIR=$(DATA) VALTOPO_UI_LISTEN=$(LISTEN) go run ./cmd/valtopo-agent run

# The command is not echoed: it holds the Token Secret. TOKEN_ID and TOKEN_SECRET can also be exported instead of
# typed after "make", which keeps the secret out of the shell history too.
run-local: build-local ## Run against a local backend: make run-local TOKEN_ID=vt_id_… TOKEN_SECRET=vt_sec_… [SERVER=…]
	@echo "→ server: $(SERVER)  UI: $(UI_URL)"
	@VALTOPO_DATA_DIR=$(DATA) VALTOPO_UI_LISTEN=$(LISTEN) VALTOPO_TOKEN_ID=$(TOKEN_ID) VALTOPO_TOKEN_SECRET=$(TOKEN_SECRET) $(BINARY) run

build: ## Build ./valtopo-agent for this machine (talks to the production server)
	go build -trimpath -ldflags "-s -w -X $(PKG).Version=$(VERSION)" -o valtopo-agent ./cmd/valtopo-agent

build-local: ## Build .data/valtopo-agent pointed at SERVER (a local backend)
	@mkdir -p $(DATA)
	go build -ldflags "-X $(PKG).ServerURL=$(SERVER) -X $(PKG).Version=$(VERSION)" -o $(BINARY) ./cmd/valtopo-agent

test: ## Run the Go tests
	go test ./...

vet: ## gofmt check and go vet for macOS, Linux and Windows
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run: make fmt" && exit 1)
	go vet ./...
	GOOS=linux go vet ./...
	GOOS=windows go vet ./...

fmt: ## Format the Go code
	gofmt -w .

check: ## Show what this machine lets the collectors read (sends nothing)
	@mkdir -p $(DATA)
	VALTOPO_DATA_DIR=$(DATA) go run ./cmd/valtopo-agent check

preview: ## Print the JSON of the next delivery
	@mkdir -p $(DATA)
	VALTOPO_DATA_DIR=$(DATA) go run ./cmd/valtopo-agent preview

status: ## Show enrollment, connection and queue status
	@mkdir -p $(DATA)
	VALTOPO_DATA_DIR=$(DATA) go run ./cmd/valtopo-agent status

ui: ## Rebuild the web UI into internal/localui/dist (needs Bun); commit the result
	cd ui && bun install --frozen-lockfile && bun run build

ui-dev: ## Web UI dev server with hot reload on :5178 (needs Bun and a running "make run")
	cd ui && bun install && bun run dev

reset: ## Delete the local database (new admin password, not enrolled)
	rm -rf ./.data

clean: ## Remove build output and the local database
	rm -rf ./.data ./dist ./valtopo-agent ./valtopo-agent.exe
