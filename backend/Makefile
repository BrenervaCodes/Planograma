SHELL := /bin/bash
.DEFAULT_GOAL := help

# .env e opcional: sem ele os defaults abaixo valem. `export` repassa tudo para
# os recipes, que e como `go run` recebe a configuracao.
-include .env
export

DB_HOST     ?= localhost
DB_PORT     ?= 5432
DB_USER     ?= planograma
DB_PASSWORD ?= dev_password
DB_NAME     ?= planograma_dev
DB_SSL_MODE ?= disable

DSN := postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=$(DB_SSL_MODE)

GOBIN          := $(shell go env GOPATH)/bin
GOOSE          := $(GOBIN)/goose
GOLANGCI_LINT  := $(GOBIN)/golangci-lint
GOVULNCHECK    := $(GOBIN)/govulncheck
MIGRATIONS_DIR := db/migrations
COMPOSE        := docker compose

.PHONY: help tools up down logs psql run run-e2e build migrate migrate-down migrate-status \
        db-reset db-seed totp reset-password test test-dev test-int lint vuln fmt \
        gen-secrets

help: ## Lista os targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

tools: ## Instala goose, golangci-lint, govulncheck e air em $(GOBIN)
	go install github.com/pressly/goose/v3/cmd/goose@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	go install golang.org/x/vuln/cmd/govulncheck@latest
	go install github.com/air-verse/air@latest

up: ## Sobe o Postgres e **espera** ele aceitar conexao
	@# --wait bloqueia até o healthcheck passar. Sem ele, o `up -d` retorna quando o
	@# container *iniciou*, e o `make migrate` na linha seguinte bate no meio do
	@# initdb: o entrypoint do Postgres sobe o servidor e reinicia, e a conexao
	@# morre com "connection reset by peer" — erro que parece de rede e é de corrida.
	$(COMPOSE) up -d --wait postgres

down: ## Derruba o Postgres (mantem o volume)
	$(COMPOSE) down

logs: ## Segue o log do Postgres
	$(COMPOSE) logs -f postgres

psql: ## Abre um psql no banco de desenvolvimento
	$(COMPOSE) exec postgres psql -U $(DB_USER) -d $(DB_NAME)

run: ## Roda a API em modo desenvolvimento
	go run -tags dev ./cmd/api

# Os testes e2e contra a API real usam um banco próprio: cada teste chama
# POST /api/_dev/reset, que apaga tudo. Nunca aponte para o banco de desenvolvimento.
E2E_DB_NAME  ?= planograma_e2e
E2E_API_PORT ?= 8080
E2E_DSN      := postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(E2E_DB_NAME)?sslmode=$(DB_SSL_MODE)

run-e2e: ## API dos testes e2e em banco proprio (E2E_DB_NAME), com DEV_RESET=true
	@$(COMPOSE) exec -T postgres psql -U $(DB_USER) -d postgres -tAc \
		"SELECT 1 FROM pg_database WHERE datname = '$(E2E_DB_NAME)'" | grep -q 1 || \
		$(COMPOSE) exec -T postgres psql -U $(DB_USER) -d postgres -c 'CREATE DATABASE $(E2E_DB_NAME)'
	@$(COMPOSE) exec -T postgres psql -q -U $(DB_USER) -d $(E2E_DB_NAME) -f /docker-entrypoint-initdb.d/01_extensions.sql
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(E2E_DSN)" up
	DB_NAME=$(E2E_DB_NAME) HTTP_PORT=$(E2E_API_PORT) DEV_RESET=true LOG_LEVEL=warn \
		RATE_LIMIT_AUTH=100000/1m RATE_LIMIT_GLOBAL=100000/1m go run -tags dev ./cmd/api

build: ## Compila a API (sem -tags dev, de proposito)
	go build -o bin/api ./cmd/api

migrate: ## Aplica as migrations pendentes
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DSN)" up

migrate-down: ## Reverte a ultima migration
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DSN)" down

migrate-status: ## Mostra o estado das migrations
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DSN)" status

db-reset: ## Recria o banco do zero: drop, create, extensoes, migrations, demonstracao
	$(COMPOSE) exec -T postgres psql -U $(DB_USER) -d postgres \
		-c 'DROP DATABASE IF EXISTS $(DB_NAME) WITH (FORCE)'
	$(COMPOSE) exec -T postgres psql -U $(DB_USER) -d postgres \
		-c 'CREATE DATABASE $(DB_NAME)'
	@# O entrypoint do Postgres roda db/init apenas na criacao do volume, nunca de
	@# novo. Sem reaplicar aqui, o CITEXT da migration 0001 falharia.
	$(COMPOSE) exec -T postgres psql -U $(DB_USER) -d $(DB_NAME) \
		-f /docker-entrypoint-initdb.d/01_extensions.sql
	$(MAKE) migrate
	$(MAKE) db-seed

db-seed: ## Cria os dados de demonstracao (contas, lojas, produtos, planogramas)
	go run ./cmd/cli seed

totp: ## Mostra o codigo MFA atual da conta de demonstracao
	go run ./cmd/cli totp --email $(or $(EMAIL),mfa@demo.prateleira.test)

reset-password: ## Troca a senha e derruba as sessoes: make reset-password EMAIL=x@y.com
	@test -n "$(EMAIL)" || { echo "uso: make reset-password EMAIL=x@y.com [PASSWORD=...]"; exit 1; }
	go run ./cmd/cli reset-password --email $(EMAIL) $(if $(PASSWORD),--password $(PASSWORD),)

test: ## Testes unitarios com detector de corrida
	go test -race ./...

test-dev: ## Testes com -tags dev, que exercitam o bypass do DEV_AUTO_LOGIN
	go test -race -tags dev ./...

test-int: ## Testes de integracao contra o Postgres real (precisa de `make up`)
	@# Dois pacotes: test/integration tem os testes de banco, e cmd/api tem os de
	@# HTTP — que moram lá porque a tabela de rotas mora lá, e varre-la de fora
	@# exigiria reconstruir uma copia dela.
	@#
	@# -count=1 desliga o cache: teste que fala com banco nao pode ser considerado
	@# valido so porque o codigo Go nao mudou.
	@#
	@# -p 1 serializa os pacotes. Sem isso os dois binarios de teste rodam ao mesmo
	@# tempo contra o MESMO banco, e o TRUNCATE de um apaga os dados do outro no
	@# meio do teste — falha intermitente e confusa, que foi o que aconteceu aqui.
	go test -race -count=1 -p 1 -tags=integration ./test/integration/... ./internal/app/...

lint: ## golangci-lint nos tres builds (default, -tags dev e -tags integration)
	$(GOLANGCI_LINT) run
	@# O codigo atras de `-tags dev` nao entra no run default: sem esta segunda
	@# passada, devauth_on.go nunca seria lintado.
	$(GOLANGCI_LINT) run --build-tags dev
	@# Mesmo motivo para os testes de integracao — e a primeira passada com esta
	@# tag ja encontrou um achado real de govet.
	$(GOLANGCI_LINT) run --build-tags integration

vuln: ## Procura vulnerabilidade conhecida nas dependencias
	$(GOVULNCHECK) ./...

fmt: ## Formata e roda go vet
	go fmt ./...
	go vet ./...

gen-secrets: ## Cria .env a partir do .env.example com SESSION_SECRET e PASSWORD_PEPPER reais
	@set -euo pipefail; \
	session=$$(openssl rand -hex 32); \
	pepper=$$(openssl rand -hex 32); \
	if [ -f .env ]; then \
		echo ".env ja existe — nao vou sobrescrever. Cole estes valores:"; \
		echo "SESSION_SECRET=$$session"; \
		echo "PASSWORD_PEPPER=$$pepper"; \
	else \
		sed -e "s|^SESSION_SECRET=.*|SESSION_SECRET=$$session|" \
		    -e "s|^PASSWORD_PEPPER=.*|PASSWORD_PEPPER=$$pepper|" \
		    .env.example > .env; \
		echo ".env criado com segredos novos."; \
	fi
