# Backend do Planograma

API em Go para o Planograma. Postgres 16 local em Docker Compose, sessão opaca em banco,
RBAC em código. Sem cloud, sem fila, sem Redis.

Módulo Go: **`planograma/backend`**. O remote do repositório é
`github.com/BrenervaCodes/Projeto_Planograma`, mas o path canônico foi trocado pelo fallback
do §3 do `PLANEJAMENTO.md` — ver `DECISIONS.md`.

## Estado atual: F1 concluída

| Fase | O que entrou |
|---|---|
| **F1** | Compose com Postgres, config, logger, conexão de banco, erros de domínio, tradução erro→HTTP, middlewares de request_id/log/recovery, `/api/health`, `/api/ready`, `/api/version`, migration `0001_users_sessions`, Makefile, `.env.example`, `.golangci.yml` |

**Pendente (fases seguintes, na ordem):** F2 autenticação · F3 RBAC · F3.1 criação de usuário
pelo admin · F4 CRUD de stores/equipment/products · F5 upload · F6 planograms · F7
`DEV_AUTO_LOGIN` · F8 telas de login/registro · F9 testes de integração e CI.

O frontend continua **100% em `localStorage`** (`src/api/base44Client.js`). A migração das telas
de domínio para a API não está no escopo deste planejamento.

## Pré-requisitos

- Go 1.26+ (`go version`)
- Docker + Docker Compose
- `goose` e `golangci-lint` — instale com `make tools`

## Subir do zero

```bash
cd backend
make gen-secrets     # cria .env a partir do .env.example, com SESSION_SECRET e PASSWORD_PEPPER reais
make tools           # goose, golangci-lint, air
make up              # Postgres na 5432
make migrate         # aplica db/migrations
make run             # API em http://127.0.0.1:8080
```

`make gen-secrets` é obrigatório antes do primeiro `make run`: a config **recusa subir** com os
valores `CHANGE_ME` do `.env.example`, e recusa segredos com menos de 32 bytes.

A API **não** está no compose — roda na máquina, com `make run` (ou `air`). Só o Postgres é
containerizado.

## Endpoints da F1

| Rota | Resposta |
|---|---|
| `GET /api/health` | `200 {"status":"ok"}` — liveness. **Não toca o banco**: se caísse junto com o Postgres, um orquestrador reiniciaria a API por um problema que não está nela. |
| `GET /api/ready` | `200` com o banco no ar, `503` sem ele (`SELECT 1`, timeout de 2 s) — readiness. |
| `GET /api/version` | `200 {"version","commit","commit_date"}`. Commit e data vêm do build info do Go (`vcs.revision`/`vcs.time`). |

```bash
curl -i localhost:8080/api/health
curl -i localhost:8080/api/ready
curl -i -H 'X-Request-ID: meu-trace-1' localhost:8080/api/version
```

## Convenções que valem para as fases seguintes

**Erros.** Só existe um ponto de tradução erro→HTTP: `platform.WriteError`. Handlers devolvem
`derr.*`; o mapeamento é fixo:

| `derr` | HTTP | `error` |
|---|---|---|
| `Validation` | 400 | `validation_error` |
| `Unauthenticated` | 401 | `unauthorized` |
| `Forbidden` | 403 | `forbidden` |
| `NotFound` | 404 | `not_found` |
| `Conflict` | 409 | `conflict` |
| `Unprocessable` | 422 | `unprocessable_entity` |
| qualquer outro | 500 | `server_error` |

Corpo: `{ "error", "message", "request_id", "details" }`. O **500 nunca vaza detalhe interno** —
a causa vai para o log, correlacionada pelo `request_id` que também volta no corpo.

É **proibido** comparar `err.Error()` com string para decidir comportamento. A classificação vive
no campo `Kind` do `derr.Error`, e `errors.Is`/`errors.As` atravessam envelopamento com `%w`.

**Config.** Carregada uma vez no boot, de `platform.LoadConfig`. Nada lê `os.Getenv` fora dela.
Erros de config são **todos** reportados de uma vez — falhar no primeiro obriga a subir o processo
uma vez por variável errada.

**Log.** zerolog. `LOG_FORMAT=console` em dev, `json` fora. Toda linha tem `time`, `level`, `msg`;
linhas de requisição têm também `request_id`, `method`, `route`, `status`, `duration_ms`, `ip` e,
quando houver sessão, `user_id`. O campo `route` é o **padrão** registrado no chi
(`/api/stores/{id}`), não a URL com o id concreto. 4xx sai como `warn`, 5xx como `error`.

**Regra de dependência** (`handler → service → repository`), enforçada pelo `depguard` no
`.golangci.yml`: `domain` e `service` não importam `net/http` nem `gorm`.

**Migrations.** SQL versionado com `goose`, com `-- +goose Up` e `-- +goose Down` em todo arquivo.
Migration aplicada é imutável: correção é migration nova. **Não** existe `gorm.AutoMigrate`.

## Makefile

```
make help          lista os targets
make tools         instala goose, golangci-lint, air
make up/down/logs  Postgres
make psql          abre um psql no banco de dev
make run           go run -tags dev ./cmd/api
make build         go build (sem -tags dev, de propósito)
make migrate       aplica migrations
make migrate-down  reverte a última
make db-reset      drop + create + extensões + migrate + seed
make test          go test -race ./...
make lint          golangci-lint run
make fmt           go fmt + go vet
make gen-secrets   cria .env com segredos reais
```

`make db-seed` e `make admin` existem mas ainda não fazem nada — chegam na F7 e na F3.

## Armadilha conhecida: `citext` e `db-reset`

A extensão `citext` (usada pela coluna `users.email`) é criada por
`db/init/01_extensions.sql`, que o entrypoint do Postgres roda **apenas na criação do volume**.
`make db-reset` dropa e recria o banco, então o entrypoint não roda de novo — por isso o target
reaplica o arquivo manualmente antes de `make migrate`. Ao criar um banco na mão (o
`planograma_test` da F9, por exemplo), rode o `01_extensions.sql` nele também, ou a migration
`0001` falha em `email CITEXT`.
