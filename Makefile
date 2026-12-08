APP     := fengyue
BIN     := bin/$(APP)
MAIN    := ./cmd/$(APP)
WEB     := web
GO      ?= go
PNPM    ?= pnpm

.PHONY: build dev test lint lint-strict fmt docker clean web web-build web-lint

build:
	./scripts/build.sh

dev:
	$(GO) run $(MAIN) -addr :8787

web:
	cd $(WEB) && $(PNPM) dev

web-build:
	cd $(WEB) && $(PNPM) run build

web-lint:
	cd $(WEB) && $(PNPM) run lint

test:
	$(GO) test ./...

lint:
	@test -z "$$($(GO)fmt -l cmd internal)" || { $(GO)fmt -l cmd internal; exit 1; }
	$(GO) vet ./...

lint-strict: lint
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "  （未安装，跳过）"; fi

fmt:
	$(GO)fmt -w cmd internal
	cd $(WEB) && $(PNPM) exec prettier --write .

docker: build
	docker build -t $(APP):dev .

clean:
	rm -f $(BIN)
	rm -rf internal/web/dist/*
	touch internal/web/dist/.gitkeep
