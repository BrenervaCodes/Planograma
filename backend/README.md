# Backend da Prateleira

API em Go que atende o frontend React/TypeScript da raiz do repositório. Postgres 16 em Docker
Compose, sessão opaca em cookie, permissões por empresa. Sem cloud, sem fila, sem Redis.

O contrato é o do frontend: [`docs/API_ENDPOINTS.md`](../docs/API_ENDPOINTS.md),
[`docs/API_CONTRACTS.md`](../docs/API_CONTRACTS.md), [`docs/openapi.yaml`](../docs/openapi.yaml) e os
tipos em [`src/contracts/`](../src/contracts). Os handlers MSW em [`src/mocks/`](../src/mocks) são a
referência executável das regras: cada módulo da API reproduz, com persistência, o que o mock
correspondente faz em memória. Os dados de demonstração do banco são os mesmos dos mocks.

## Subir do zero

Pré-requisitos: Go 1.26+, Docker com Compose e Node 22.12+ (frontend).

```bash
cd backend
make gen-secrets     # cria .env com SESSION_SECRET e PASSWORD_PEPPER aleatórios
make tools           # goose, golangci-lint, govulncheck, air
make up              # Postgres (porta DB_PORT do .env, padrão 5432)
make migrate         # aplica db/migrations
make db-seed         # contas, lojas, produtos e planogramas de demonstração
make run             # API em http://127.0.0.1:8080
```

Se a 5432 já estiver em uso na máquina, defina `DB_PORT` no `.env` (ex.: `DB_PORT=5442`) antes do
`make up`.

Depois, na raiz do repositório, crie `.env.local` com `VITE_ENABLE_MOCKS=false` e rode `npm run dev`.
O Vite repassa `/api` para a API (`API_PROXY_TARGET`, padrão `http://127.0.0.1:8080`), então frontend
e API ficam na mesma origem e o cookie de sessão funciona sem CORS.

### Swagger

Com `make run`, o Swagger UI fica em <http://127.0.0.1:8080/api/_dev/docs> e mostra
[`docs/openapi.yaml`](../docs/openapi.yaml), relido a cada recarga da página. Só existe no build de
desenvolvimento (`-tags dev`). Os arquivos do Swagger UI vêm da CDN jsDelivr, com versão fixa e SRI.

No **Try it out**, chame primeiro `POST /auth/login` com uma das contas abaixo. O cookie de sessão vale
para as chamadas seguintes. As rotas de empresa pedem `X-Company-Id` igual à empresa ativa:
`horizonte` logo depois do login da Mariana, ou a escolhida em `POST /auth/company`.

O documento ainda não descreve o painel, o workspace, as notificações, as publicações, o cadastro de
produtos, o sortimento, as execuções e os indicadores da loja, o logout e as ações de conta
(recuperação de senha, MFA etc.). Essas rotas estão em [`docs/API_ENDPOINTS.md`](../docs/API_ENDPOINTS.md).

### Contas de demonstração

Senha de todas: `Prateleira123!`.

| E-mail                               | Situação                                                              |
| ------------------------------------ | --------------------------------------------------------------------- |
| `mariana@demo.prateleira.test`       | gestora na Rede Horizonte e operadora no Mercado Aurora               |
| `lucas@demo.prateleira.test`         | operador no Mercado Aurora                                            |
| `planogramador@demo.prateleira.test` | cria, edita e envia planogramas na Rede Horizonte                     |
| `aprovador@demo.prateleira.test`     | decide solicitações de aprovação na Rede Horizonte                    |
| `bloqueada@demo.prateleira.test`     | conta bloqueada (`423 ACCOUNT_LOCKED`)                                |
| `mfa@demo.prateleira.test`           | exige MFA; o código atual sai de `make totp`                          |
| `verificar@demo.prateleira.test`     | exige verificação de e-mail; o token de demonstração é `demonstracao` |

Não há serviço de e-mail. Fora de produção, os tokens de recuperação de senha e de verificação de
e-mail são registrados no log da API (`purpose`, `email`, `token`).

## Organização

```
cmd/api            servidor HTTP: config, middlewares de infraestrutura, health e a API
cmd/cli            seed, reset-password e totp
db/migrations      goose; 0006 é o esquema da integração com o frontend atual
internal/app       a API do contrato, um arquivo por módulo
internal/platform  config, banco, log, envelope de erro
internal/middleware request id, IP real, log, recovery, CORS, headers, limite de corpo e de taxa
internal/crypto    Argon2id com pepper e tokens opacos
internal/storage   arquivos em disco (imagens do catálogo)
```

Módulos de `internal/app`:

| Arquivo         | Rotas                                                                                                                                      |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `auth.go`       | `/auth/session`, `login`, `logout`, `company`, `mfa`, `forgot-password`, `reset-password`, `verify-email`, `first-access`, `accept-invite` |
| `workspace.go`  | `/workspace`, `/stores`, leitura de `/planograms`, `/publications`, `/notifications`                                                       |
| `dashboard.go`  | `/dashboard`                                                                                                                               |
| `operations.go` | `/clusters`, `/products`, `/fixtures` e geometria, alocações, sortimento, execuções e indicadores da loja                                  |
| `catalog.go`    | `/categories`, `/images`, imagens do produto                                                                                               |
| `imports.go`    | `/imports` e o processamento em segundo plano                                                                                              |
| `queries.go`    | `/queries/options`, `/queries/run`                                                                                                         |
| `planning.go`   | `/projects`, rascunhos e documento do planograma, referências, duplicação, reabertura, exclusão                                            |
| `approvals.go`  | `/approvals` e envio para aprovação                                                                                                        |
| `seed.go`       | dados de demonstração (porta de `src/mocks/data.ts`)                                                                                       |
| `dev_*.go`      | `/_dev/docs` (Swagger UI), `/_dev/openapi.yaml` e `/_dev/reset`; só no build com `-tags dev`                                               |

## Convenções da API

- **Empresa e permissões.** Toda rota operacional exige sessão e o cabeçalho `X-Company-Id` igual à
  empresa ativa da sessão (`POST /auth/company` troca). As permissões ficam gravadas no vínculo
  (`memberships.permissions`) e cada rota declara as que exige; `router_test.go` falha se uma rota
  mutante não declarar nenhuma.
- **Seleção de lojas.** `storeId` repetido na URL restringe as leituras às lojas selecionadas no
  workspace, como `inStores()` dos mocks.
- **Erros.** `{ "error": { "code", "message" } }`, com os códigos e as mensagens dos mocks. `5xx`
  nunca expõe a causa; ela vai para o log com o `requestId`.
- **Listas.** `page` (desde 1) e `pageSize` (padrão 10, máximo 100), resposta
  `{ items, page, pageSize, total }`. A busca (`search`) ignora acentos e caixa (`unaccent` no banco).
  Registros novos aparecem no início, como nos mocks (`seq DESC`).
- **Revisões.** Escritas concorrentes usam a revisão do registro e respondem `409` com o código
  `STALE_*` do mock.
- **Datas.** ISO 8601 com o offset do fuso do processo (o contrato aceita offset ou `Z`).
- **Validação.** Textos seguem o zod do frontend: `trim` do JavaScript e tamanho em code points.
- **Cancelamento.** Requisição cancelada pelo navegador responde `499` e não conta como erro no log.

## Testes

```bash
make test        # unitários (-race)
make test-int    # integração contra o Postgres (banco planograma_test, criado sozinho)
make lint        # golangci-lint nos builds default, dev e integration
```

Os testes de integração de `internal/app` sobem a API inteira sobre o banco de teste com os dados de
demonstração (`helpers_integration_test.go`).

### e2e do frontend contra a API real

Os mesmos testes Playwright do frontend rodam contra a API:

```bash
npx playwright test -c playwright.api.config.ts
```

A configuração sobe `make run-e2e` (API com `DEV_RESET=true` no banco **próprio** `planograma_e2e`) e
o Vite sem mocks. Antes de cada teste, `e2e/support.ts` chama `POST /api/_dev/reset` e entra como a
gestora. Essa rota só existe em build `-tags dev` e com `DEV_RESET=true`; nunca ligue no banco de
desenvolvimento, porque ela apaga tudo. `E2E_API_PORT`, `E2E_WEB_PORT` e `E2E_DB_NAME` permitem rodar
mais de uma suíte ao mesmo tempo.

## Makefile

`make help` lista os targets. Os principais: `up`, `down`, `migrate`, `migrate-down`, `db-reset`
(recria o banco, aplica as migrations e o seed), `db-seed`, `run`, `run-e2e`, `totp`,
`reset-password EMAIL=...`, `test`, `test-int`, `lint`, `vuln`.

## Histórico

As fases F1 a F9 construíram a infraestrutura (config, sessão, Argon2id, limites, CORS, migrations,
testes de integração) para o frontend anterior, em JSX, cujas telas gravavam no navegador. A F10
trocou o domínio pelo contrato do frontend atual e removeu o que só servia ao anterior (CRUD
genérico, arquivos genéricos, papéis globais, `DEV_AUTO_LOGIN`). As decisões estão em
[`DECISIONS.md`](DECISIONS.md); o restante, no histórico do Git.
