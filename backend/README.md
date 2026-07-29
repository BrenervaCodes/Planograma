# Backend do Planograma

API em Go para o Planograma. Postgres 16 local em Docker Compose, sessão opaca em banco,
RBAC em código. Sem cloud, sem fila, sem Redis.

Módulo Go: **`planograma/backend`**. O remote do repositório é
`github.com/BrenervaCodes/Projeto_Planograma`, mas o path canônico foi trocado pelo fallback
do §3 do `PLANEJAMENTO.md` — ver `DECISIONS.md`.

## Estado atual: F9 concluída — planejamento completo

| Fase | O que entrou |
|---|---|
| **F1** | Compose com Postgres, config, logger, conexão de banco, erros de domínio, tradução erro→HTTP, middlewares de request_id/log/recovery, `/api/health`, `/api/ready`, `/api/version`, migration `0001_users_sessions`, Makefile, `.env.example`, `.golangci.yml` |
| **F2** | Argon2id com pepper e rehash transparente, token de sessão opaco, registro/login/logout/`me`/troca de senha, middleware de sessão com deslizamento, rate limit in-memory por IP e por credencial, CORS, security headers, body limit, redação de segredo no log |
| **F3** | Matriz de permissões em código, `RequirePerm`, helper único de escopo por loja, migrations `0002`–`0004`, `GET`/`PATCH /api/users`, carga de `StoreIDs` na sessão, `cmd/cli` com `create-admin`/`promote`/`reset-password`, tabela de rotas com teste que exige `RequirePerm` em toda rota mutante |
| **F3.1** | Migration `0005_users_created_by`, `POST /api/users`, caminho **único** de criação de usuário compartilhado com o auto-registro, rate limit por usuário na rota que roda Argon2, `ALLOW_OPEN_REGISTRATION` funcionando, 404 em JSON para caminho inexistente |
| **F4** | CRUD de `stores`, `equipment` e `products` — listagem com `order`/`limit`/`q`/filtros **no banco**, `PATCH` com `null` explícito apagando o campo, `version`/`updated_by` em toda escrita, `DELETE` com contagem de dependência → 409 ou soft delete, escopo por loja aplicado em `stores` |
| **F5** | Upload de arquivo em disco: content-type por magic bytes, `storage_key` gerada pelo servidor, checksum sha256, limite de corpo por rota, `GET` autenticado com stream, `DELETE` por dono ou admin |
| **F6** | CRUD de `planograms` com `layout_data` em JSONB (aceita objeto e string, devolve **objeto**), `store_id`/`equipment_id` validados contra o escopo do ator, validação mínima de shape do layout, hard delete |
| **F7** | `DEV_AUTO_LOGIN` atrás de build tag, config, ruído e teste; `db/seed/` + `make db-seed`; `Dockerfile` |
| **F8** | Telas de login/registro/usuários no frontend (`src/api/http.js`, `src/auth/`, `src/pages/Login.jsx`, `Register.jsx`, `Users.jsx`), `RequireAuth`, shell com nome/e-mail/Sair; no backend, **`Retry-After` no `Access-Control-Expose-Headers`** |
| **F9** | `internal/testsupport/pgtest` (banco de teste real, migrations pelo goose, isolamento por truncate), `test/integration/` (banco), `cmd/api/app_integration_test.go` (HTTP), os oito testes exigidos, varredura de log, `make test-int`, `make vuln`, `.github/workflows/ci.yml` |

| **F0** | Os 4 bugs de frontend que já existiam antes do backend: B2 (foco perdido a cada tecla nos cadastros), B1 (`Label` sem import derrubando o editor), B4 (classe `group` faltando), B19 (dependências em `"latest"`) |

**Pendente:** nada do `PLANEJAMENTO.md`. O F0 foi feito **por último**, fora de ordem: o plano o
recomendava antes de tudo porque "o B2 é o padrão que você vai copiar na tela de login", e a F8 de
fato já nasceu com o padrão certo (`src/components/FormField.jsx`) — mas as páginas de domínio
ficaram quebradas até aqui, porque da F8 em diante as fases proibiam tocá-las.

Continua fora do escopo deste planejamento: as telas de domínio gravam em `localStorage`
(`src/api/base44Client.js`), não na API.

### O que a F8 mudou no backend

Uma linha só, e por necessidade: `Retry-After` entrou no
`Access-Control-Expose-Headers` (`internal/middleware/cors.go`). O header já era enviado no 429,
mas **não é safelisted de CORS** — sem expor, o `fetch` da outra origem (`:5173` contra `:8080`)
não consegue lê-lo, e a mensagem possível no 429 era um "espere um pouco" sem número. Pego só no
navegador: em `curl` o header sempre apareceu.

`products.photo_file_id` existe no schema mas **não é gravável pela API**: o front põe a URL
devolvida pelo upload em `products.photo`, que é o que `<img src>` consome — ligar os dois campos
não estava no plano.

⚠️ **Ajuste de frontend ainda pendente, e não é da F8.** `PlanogramEditor.jsx` faz
`JSON.parse(planogram.layout_data)`; a API devolve **objeto**, então essa linha vira
`planogram.layout_data` direto. A F8 não podia mexer nisso — ela proíbe tocar nas páginas de
domínio —, então continua pendente para quem migrar essas telas. Junto com ela:
`Equipment.jsx` manda `shelf_heights` como CSV e a API devolve array. Ver `DECISIONS.md`.

**Correção:** eu vinha listando `equipment.status` (`'Ativo'` no default do banco contra
`"Disponivel"` no front) como um terceiro problema. **Não é.** As tabelas de domínio não têm
`CHECK` de status, e o front sempre envia o valor — conferido na API, que devolve
`"status": "Disponivel"` sem reclamar. O default só valeria se o campo fosse omitido.

As telas de domínio continuam **100% em `localStorage`** (`src/api/base44Client.js`), intocadas — a
F8 só acrescentou autenticação em volta delas. A migração dessas telas para a API não está no
escopo deste planejamento.

O frontend fala com a API por `src/api/http.js`, o **único** lugar que faz `fetch` para o backend:
`credentials: "include"` (obrigatório, origens diferentes), `ApiError` com `status`/`error`/
`details`/`request_id`/`retry_after`, `204` → `null`, e um handler global de `401` que zera o estado
de autenticação. `VITE_API_URL` vem de `.env.local` (já no `.gitignore`).

## Testes (F9)

```bash
make test        # unitarios, -race, sem banco e sem -tags dev
make test-dev    # unitarios com -tags dev, exercitando o bypass
make test-int    # integracao contra o Postgres real (precisa de `make up`)
make lint        # golangci-lint nos dois builds
make vuln        # govulncheck
```

### Integração contra Postgres real

`make test-int` roda dois pacotes:

| Pacote | O que prova |
|---|---|
| `test/integration/` | O que fake e `DryRun` não conseguem: migrations aplicam e revertem, `citext` faz o e-mail ignorar caixa, `NUMERIC` volta sem perder casas, `numeric[]` faz round-trip, JSONB volta como estrutura, `version`/`updated_by` incrementam, soft delete sai das leituras, escopo por loja filtra no SQL |
| `cmd/api/` (tag `integration`) | A pilha HTTP inteira: os oito testes exigidos que passam por rota, mais a varredura de log |

A infra está em `internal/testsupport/pgtest`:

- Banco **separado** (`planograma_test`, ou `TEST_DB_NAME`), criado automaticamente. Nunca o de
  desenvolvimento — os testes truncam tabelas.
- Migrations aplicadas pelo **goose como biblioteca**, a mesma ferramenta do `make migrate`. Não há
  parser de SQL escrito à mão: na F7 um splitter caseiro descartou dois `INSERT` em silêncio.
- Isolamento **por truncate**, não por transação externa. O código sob teste abre transação própria
  (o `DELETE` usa `FOR UPDATE` dentro de uma), e envolver tudo numa transação de teste trocaria
  commit real por `SAVEPOINT` — justamente o caminho que queremos exercitar.
- A lista de tabelas a truncar vem do `information_schema`, não de um slice escrito à mão: tabela
  nova numa migration futura entra sozinha.
- Sem Postgres acessível, os testes **falham** — não dão skip. Suite de integração verde sem ter
  executado nada é o pior resultado possível.

`-p 1` no `make test-int` é obrigatório: os dois pacotes compartilham o banco, e em paralelo o
`TRUNCATE` de um apaga os dados do outro no meio do teste.

### Os oito testes que o plano exige

| # | Teste | Onde |
|---|---|---|
| 1 | Toda rota protegida sem cookie → `401`, **gerado da tabela de rotas** (29 rotas) | `cmd/api/app_integration_test.go` · `TestIntegracao_TodaRotaProtegidaSemCookieDa401` |
| 2 | `viewer` em rota de escrita → `403`, também gerado da tabela (16 rotas) | `cmd/api/app_integration_test.go` · `TestIntegracao_ViewerEmRotaDeEscritaDa403` |
| 3 | Recurso de loja fora do escopo → **`404`**, não `403` nem `200` | `cmd/api/app_integration_test.go` · `TestIntegracao_LojaForaDoEscopoDa404` |
| 4 | Login com e-mail inexistente vs. senha errada → resposta e latência indistinguíveis | `internal/handler/auth_handler_test.go` · `TestLogin_RespostasIndistinguiveis` |
| 5 | `order` fora da whitelist → `400`, e **nunca chega ao SQL** | `cmd/api/app_integration_test.go` · `TestIntegracao_OrderForaDaWhitelistDa400ENaoChegaAoSQL` |
| 6 | Upload `.png` com conteúdo de executável → rejeitado | `internal/handler/file_handler_test.go` · `TestUpload_ExtensaoMenteSobreOConteudo400` |
| 7 | `DELETE` de loja em uso → `409` com contagem | `cmd/api/app_integration_test.go` · `TestIntegracao_DeleteDeLojaEmUsoDa409ComContagem` |
| 8 | Build sem `-tags dev` → `401` mesmo com `DEV_AUTO_LOGIN` preenchido | `internal/middleware/devauth_off_test.go` · `TestDevAutoLogin_SemTagNaoAutentica` |

Os testes 1 e 2 são **gerados da tabela de rotas**, não escritos à mão: é o que pega a rota nova
esquecida no grupo público. Eles se complementam — se o `mount` deixar de aplicar `requireSession`
numa rota, o `RequirePerm` responde `401` e a varredura de `401` passa (status certo, motivo errado);
quem pega é a de `403`, porque um `viewer` com cookie válido recebe `401` em vez de `403`. Verificado
por mutação: introduzir o bug faz exatamente esses três subtestes falharem.

### Varredura de log

`TestIntegracao_LogNaoVazaSenhaTokenNemCookie` roda o fluxo que de fato carrega segredo (registro,
login, troca de senha, requisição autenticada, login errado) e depois procura no log os valores
**literais**: as três senhas, o token do cookie, o prefixo `$argon2id$`, o pepper e o secret de
sessão. Depois desce em cada linha JSON e exige `[REDACTED]` em qualquer campo cujo nome contenha
`password`, `token`, `secret`, `pepper`, `cookie`, `authorization` ou `credential`.

Testar o redator isolado (o que os unitários já fazem) não prova que nenhum caminho da aplicação
escreve o valor antes de passar por ele.

### CI

`.github/workflows/ci.yml`, em cinco jobs: `fmt`/`vet`/`lint`/`govulncheck` · `go test -race` ·
integração com Postgres 16 como service container · `docker build` · build do frontend.

**Sem `-tags dev`** em nenhuma etapa de build ou de teste. A única exceção é uma segunda passada de
`golangci-lint --build-tags dev`, que é análise estática e não produz artefato — ela existe porque
`devauth_on.go` não entra no run default, e a primeira vez que foi lintado apareceu um achado real de
`gosec`. Ver `DECISIONS.md`, F9.

## Pré-requisitos

- Go 1.26+ (`go version`)
- Docker + Docker Compose
- `goose`, `golangci-lint` e `govulncheck` — instale com `make tools`

## Subir do zero

```bash
cd backend
make gen-secrets     # cria .env a partir do .env.example, com SESSION_SECRET e PASSWORD_PEPPER reais
make tools           # goose, golangci-lint, govulncheck, air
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

## Endpoints da F2 (autenticação)

| Rota | Acesso | Resposta |
|---|---|---|
| `POST /api/auth/register` | público + `RATE_LIMIT_AUTH` | `201` com `user` e cookie de sessão |
| `POST /api/auth/login` | público + `RATE_LIMIT_AUTH` | `200` com `user` e cookie de sessão |
| `POST /api/auth/logout` | sessão | `204`, apaga a sessão no banco e o cookie no cliente |
| `GET /api/auth/me` | sessão | `200` com `user` |
| `POST /api/auth/change-password` | sessão + `RATE_LIMIT_AUTH` por usuário | `204` |

`user` = `{ id, name, email, role, scope_all_stores, created_date }`. O `password_hash` **nunca**
aparece em resposta nem em log.

```bash
# registra e guarda o cookie
curl -i -c j -X POST localhost:8080/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ana Silva","email":"ana@example.com","password":"senha_com_12_ou_mais"}'

curl -i -b j localhost:8080/api/auth/me          # 200
curl -i    localhost:8080/api/auth/me            # 401

curl -i -b j -X POST localhost:8080/api/auth/change-password \
  -H 'Content-Type: application/json' \
  -d '{"current_password":"senha_com_12_ou_mais","new_password":"nova_senha_bem_longa"}'

curl -i -b j -X POST localhost:8080/api/auth/logout   # 204
```

## `DEV_AUTO_LOGIN` (F7) — atalho de desenvolvimento

Entra na plataforma **sem passar pela tela de login**. É útil no dia a dia e é
perigoso por definição, então está atrás de **quatro travas**:

**1. Build tag: o código não existe no binário de entrega.**
`internal/middleware/devauth_on.go` tem `//go:build dev`; `devauth_off.go` tem `//go:build !dev` e é
um no-op. `make run` usa `-tags dev`; `make build` e o `Dockerfile` **não**. Não é "desligado por
config" — o corpo do bypass não está no binário, então config errada, variável vazada ou deploy
trocado não ligam o que não foi compilado. Um teste lê o `Makefile` e o `Dockerfile` e falha se a
tag aparecer no build de entrega.

**2. A config recusa subir.** Com `DEV_AUTO_LOGIN` preenchido, `HTTP_HOST` tem que ser loopback
(`127.0.0.1`, `::1`, `localhost`) — senão o bypass estaria exposto à rede. E `ENV=production` com a
variável preenchida também recusa. As duas checagens valem **mesmo no build sem a tag**, onde a
variável é inerte: se ela aparece no ambiente de um binário de produção, isso é configuração errada
e o lugar de descobrir é o boot.

**3. Ruído.** `WARN` em toda inicialização (`AUTENTICACAO DESABILITADA: sessão fixa para <email>`) e
header `X-Dev-Auto-Login: <email>` na resposta em que o bypass disparou.

**4. Teste no build default.** `internal/middleware/devauth_off_test.go` roda **sem** tags e verifica
que uma rota protegida sem cookie responde 401 com `DEV_AUTO_LOGIN` preenchido. Se ele falhar, o
binário de produção autentica sem credencial. `make test-dev` roda a suíte com a tag e exercita o
bypass.

### Como se comporta

```bash
make db-seed                 # cria o admin de DEV_SEED_ADMIN_EMAIL, com role admin
# .env: DEV_AUTO_LOGIN=dev@planograma.local
make run                     # go run -tags dev ./cmd/api

curl -i localhost:8080/api/auth/me     # 200, sem cookie prévio
                                       # X-Dev-Auto-Login: dev@planograma.local
```

- **Dispara apenas nas rotas que exigem sessão**, e só quando não há sessão válida. Sessão real
  sempre vence, e um login real **não** carrega o header. Em `/api/auth/login` o bypass não entra:
  ali ele criaria uma sessão a cada tentativa e marcaria um login real como bypass.
- **Cria uma sessão real** (linha em `sessions` + `Set-Cookie`) e injeta o cookie na própria
  requisição, para o middleware de sessão seguir o **mesmo caminho de produção** — não injeta ator
  direto no contexto.
- **Cookie inválido é substituído.** Sessão de dev expirada não trava você em 401 até limpar o
  navegador.
- **`logout` grava `dev_no_auto_login=1` (1 h)** e o bypass respeita. Sem isso o logout recriaria a
  sessão na hora e a tela de login nunca apareceria. No build sem a tag esse cookie não é gravado.
- **E-mail inexistente falha no boot**, com a mensagem apontando `make db-seed`. Não cria usuário em
  silêncio: um admin não pode nascer de uma variável de ambiente.

### `make db-seed`

Cria o admin de `DEV_SEED_ADMIN_EMAIL`/`DEV_SEED_ADMIN_PASSWORD` com role **admin** e escopo total
(o default de registro é `viewer`, que não escreve nada — um seed que criasse viewer daria um
ambiente onde nada funciona e a causa não é óbvia), e aplica `db/seed/01_demo.sql` com duas lojas,
dois equipamentos, quatro produtos e um planograma. É **idempotente**: rodar duas vezes não duplica.

O usuário passa pelo mesmo caminho de criação da API (`Register` + `promote`), e não por SQL —
duplicar o hashing aqui é como o seed e o registro divergem.

O comando **confere a contagem de statements** do arquivo de seed. Parece paranoia, mas a falha que
isso pega é silenciosa: a primeira versão do runner engoliu dois `INSERT` e reportou sucesso.

## Endpoints da F6 (planogramas)

Mesmo contrato das outras entidades (`GET`/`GET {id}`/`POST`/`PATCH`/`DELETE`), com
`planogram:read` nas leituras e `planogram:write` nas escritas.

```bash
# a tela navega loja -> planogramas
curl -b j "localhost:8080/api/planograms?store_id=<store-uuid>"

curl -b j -X POST localhost:8080/api/planograms -H 'Content-Type: application/json' -d '{
  "name": "Bebidas - Padrao",
  "store_id": "<store-uuid>",
  "equipment_id": "<equipment-uuid>",
  "layout_data": { "bays": 2, "shelves": [{ "id": "s1", "height": 45, "products": [] }] }
}'
```

**`layout_data` sai como objeto.** Aceita **objeto** (canônico) e **string com JSON dentro** (o que
o front manda hoje, porque guarda o layout com `JSON.stringify`), normaliza para JSONB ao gravar, e
devolve sempre objeto:

```
entrada: "layout_data": "{\"bays\":1,\"shelves\":[]}"     ← string
saída:   "layout_data": { "bays": 1, "shelves": [] }        ← objeto
```

Isso **quebra** o `JSON.parse(planogram.layout_data)` que `PlanogramEditor.jsx` faz hoje — é
mudança de uma linha, listada como pendência da F8+ acima.

**`layout_data` não é normalizado em tabelas** (§2.1): a forma do layout — coordenada explícita
contra lista ordenada — é decisão de domínio ainda aberta, e normalizar agora seria escolher por
antecipação.

**Validação de shape é mínima:** objeto com `bays` inteiro entre 1 e 6 e `shelves` como array de
`{ id, height, products[] }`. Layout vazio é válido (é o estado de um planograma recém-criado).
Regra **física** — transbordo, peso por prateleira, facing mínimo, empilhamento — continua fora de
escopo (§10).

**`total_products` e `space_utilization` são gravados como o front manda.** O servidor **não**
recalcula nesta fase: um planograma com layout vazio e `total_products: 42` é aceito como veio.

**`store_id` e `equipment_id` são validados contra o escopo do ator**, não só contra a FK. A FK
garante que a loja existe; o que ela não garante é que o ator alcança essa loja — sem a checagem, um
editor com acesso a uma loja criaria planograma em outra só escolhendo o UUID. A resposta é **422**
com o campo apontado e a mesma mensagem para "não existe" e "fora do escopo": diferenciar diria ao
ator que a loja existe, só não é dele.

**`DELETE` é definitivo, não soft.** `planograms` é a única entidade **sem** coluna `deleted_at`
(§6.3), o que está declarado no `Spec` via `HardDelete`.

## Endpoints da F5 (arquivos)

| Rota | Acesso | Resposta |
|---|---|---|
| `POST /api/files` | `file:write` | `201 { "file_url": "<base>/api/files/{id}" }` |
| `GET /api/files/{id}` | sessão | stream do conteúdo |
| `DELETE /api/files/{id}` | `file:write` + ser o dono (ou admin) | `204` |

```bash
curl -b j -F 'file=@foto.png' localhost:8080/api/files
# → {"file_url":"http://localhost:8080/api/files/<id>"}

curl -b j http://localhost:8080/api/files/<id> -o baixado.png   # 200
curl    http://localhost:8080/api/files/<id>                    # 401
```

O retorno `{ "file_url": ... }` é **intencional** — replica o formato do `UploadFile` do
`base44Client`, de modo que `products.photo` continue indo direto para `<img src>`.

**Content-type por magic bytes.** Os primeiros 512 B decidem, via `http.DetectContentType` — nunca
a extensão nem o header `Content-Type`, que o cliente escolhe. Whitelist: `image/png`,
`image/jpeg`, `image/webp`. Um `.png` com conteúdo de executável responde **400**, e a rejeição
acontece **antes** de escrever qualquer byte em disco.

**`storage_key` gerada pelo servidor:** `{yyyy}/{mm}/{uuid}.{ext}`. Nunca derivada do nome do
cliente — senão `../../etc/passwd` seria um nome de arquivo válido. O `FS` ainda **recusa**
(não normaliza) qualquer chave com segmento `..`, caminho absoluto ou que resolva fora da raiz:
normalizar gravaria em silêncio num caminho que ninguém pediu.

**Escrita atômica.** O conteúdo vai para um temporário, é `fsync`ado e só então renomeado para a
chave definitiva. Sem isso, uma falha no meio deixaria um arquivo truncado na chave que o banco
referencia.

**`GET` valida sessão antes de streamar.** O diretório de upload **nunca** é servido como estático
público. `Cache-Control: private` porque a resposta depende da sessão, e o `Content-Type` devolvido
é o que *nós* detectamos, não o que o cliente declarou.

**`DELETE` é do dono ou de um admin**; qualquer outro recebe **404**, não 403 — um 403 confirmaria
que o arquivo existe. O metadado é apagado antes do conteúdo: na ordem inversa, uma falha no banco
deixaria a linha apontando para conteúdo inexistente, que é pior que um blob órfão (inalcançável).

**O limite de corpo é por rota.** O upload usa `MAX_UPLOAD_BYTES` (5 MB) e todo o resto da API usa
`MAX_JSON_BODY_BYTES` (1 MB). Com um limite global de JSON valendo para tudo, um arquivo de 2 MB
seria cortado em 1 MB e o 413 apareceria pelo motivo errado.

**`PUBLIC_BASE_URL`** é a base do `file_url`. Vazia, é derivada do bind — mas `127.0.0.1` e
`0.0.0.0` viram `localhost`, porque o cookie de sessão é **escopado por host**: um `file_url` em
`127.0.0.1` enquanto a página está em `localhost` é outra origem para o navegador, o cookie não
acompanha o `<img src>`, e a imagem volta 401. Atrás de proxy, preencha explicitamente. Em
`ENV=production` a config exige `https`.

## Endpoints da F4 (domínio)

Contrato idêntico para `stores`, `equipment` e `products`:

```
GET    /api/{entity}?order=-created_date&limit=100&status=Ativo&q=texto   → ARRAY PURO
GET    /api/{entity}/{id}     → objeto | 404
POST   /api/{entity}          → 201 + objeto
PATCH  /api/{entity}/{id}     → 200 + objeto
DELETE /api/{entity}/{id}     → 204 | 409
```

Permissões: `GET` exige `{entity}:read`, as mutantes exigem `{entity}:write`.

**Formato dos campos:** `snake_case`, exatamente como as telas já usam (`erp_code`, `min_facing`,
`max_weight_per_shelf`…). Timestamps saem como **`created_date` / `updated_date`**, mapeados de
`created_at`/`updated_at`. Nada de camelCase.

```bash
curl -b j 'localhost:8080/api/products?order=-monthly_sales&limit=10'
curl -b j --get --data-urlencode 'q=cola' localhost:8080/api/products
curl -b j 'localhost:8080/api/products?status=Ativo&category=Bebidas'

curl -b j -X POST localhost:8080/api/stores -H 'Content-Type: application/json' \
  -d '{"name":"Loja Sul","erp_code":"002","city":"Curitiba","sales_area":720.5,"num_aisles":9,"status":"Ativa"}'

curl -b j -X PATCH localhost:8080/api/products/<id> \
  -H 'Content-Type: application/json' -d '{"price": null}'   # apaga o preço

curl -b j -X DELETE localhost:8080/api/stores/<id>           # 204 ou 409 com contagem
```

### Quatro coisas que valem saber sobre este contrato

**1. Campo opcional vazio sai omitido, não como `null`.** As telas fazem
`{...emptyStore, ...store}` — um `null` sobrescreveria a string vazia do form e viraria
`<input value={null}>`. Omitindo a chave, o valor do form sobrevive.

**2. Campo numérico vazio entra como `""` e é gravado como NULL.** Não é conveniência: a conversão
no front é guardada (`if (data[key]) data[key] = Number(data[key])`), então `sales_area: ""` sai
literalmente assim. Recusar isso com 400 quebraria todo save com um opcional em branco.

**3. Dinheiro e dimensão são `NUMERIC` no banco e `decimal.Decimal` no Go — nunca `float`.** Vão
para o JSON como **número** (`8.99`), não string, que é o que as telas leem
(`Number(product.price).toFixed(2)`).

**4. `equipment.shelf_heights` é `NUMERIC[]`.** Aceita as duas formas na entrada — array
(`[45,45]`, a canônica) e CSV em string (`"45,45"`, o que as telas mandam hoje) — e **sempre sai
como array**. A mudança de tipo foi deliberada (§6.3); aceitar CSV evita quebrar as telas atuais.
Quando o frontend for ligado à API, esse campo é o que precisa de atenção.

### `PATCH` é merge de verdade

Chave ausente **não mexe** no campo; `null` explícito **apaga**. É a diferença entre PATCH e "PUT
disfarçado", e um `map[string]json.RawMessage` é a única forma de representá-la — com struct de
ponteiros não se distingue `null` de ausente.

Chave desconhecida ou não gravável (`version`, `created_date`, `id`, um typo) responde **400** com
`details` apontando o campo. Silêncio aqui seria pior: um `descripton` viraria "não mudou nada" e
ninguém descobriria.

### `order`, `q` e filtros acontecem no banco

`order` aceita `campo` e `-campo`, com **whitelist por entidade** mapeando para a coluna real.
Valor fora da whitelist → **400**. Sem a whitelist o parâmetro seria injeção de SQL — não existe
forma de parametrizar `ORDER BY`. Ordenação com o tipo certo: `order=-monthly_sales` ordena
numericamente porque a coluna é `NUMERIC`.

`q` faz `ILIKE` nas colunas de texto definidas por entidade, com os curingas do `LIKE` escapados
(buscar `100%` não vira "qualquer coisa começando com 100"). `status`, `category` e afins são
filtro exato. `limit` tem default 200 e teto 1000 — sem teto, `limit=99999999` é uma requisição que
derruba o processo.

### Escrita e remoção

Toda escrita faz `version = version + 1` e `updated_by = actor` **no mesmo UPDATE**: em dois
comandos, uma falha entre eles deixaria a versão mentindo sobre o conteúdo. `If-Match` não está
implementado (é decisão futura).

`DELETE` conta as dependências antes de apagar. Se houver, **409** com a contagem:

```json
{ "error": "conflict", "message": "1 planograma(s) usam esta loja",
  "details": [{ "field": "planograms", "code": "in_use", "count": 1 }] }
```

Se não houver, **soft delete** (`deleted_at = now()`). Contagem e remoção rodam na **mesma
transação, com `FOR UPDATE`** na linha — sem o lock, uma dependência criada entre a contagem e o
`UPDATE` passaria. O SQLSTATE `23503` do Postgres também é traduzido para 409, como rede de
segurança. Listagens filtram `deleted_at IS NULL`.

### Escopo por loja

`stores` é o recurso escopado: quem tem `scope_all_stores = false` só vê e só altera as lojas do
próprio vínculo, e recurso fora do escopo responde **404** (nunca 403 — um 403 confirmaria que
existe). `equipment` e `products` são **catálogo global**, sem escopo, como o front já trata hoje.

### Validação em duas camadas

O handler valida **formato** → **400**: tipo, tamanho máximo, campo desconhecido, obrigatório
ausente. O service valida **invariante de negócio** → **422**: `min_facing ≤ max_facing`,
dimensão positiva, `shelf_heights` com uma altura por prateleira, nada negativo.

As invariantes são de sanidade de dado. Regra física de planograma (transbordo, peso por
prateleira, facing mínimo, empilhamento) continua **fora de escopo** — são decisões de domínio
ainda abertas.

## Endpoints da F3 (gestão de usuários)

| Rota | Permissão | Resposta |
|---|---|---|
| `GET /api/users` | `user:manage` | `200` com **array puro** de usuários |
| `POST /api/users` | `user:manage` + `RATE_LIMIT_AUTH` por usuário | `201` com o usuário criado |
| `PATCH /api/users/{id}` | `user:manage` | `200` com o usuário atualizado |

`POST` exige `name`, `email`, `password` e `role` — **não há default de role**: ausente ou fora de
`admin|editor|viewer` responde 400. `PATCH` aceita `{ role, scope_all_stores, status, store_ids }`,
todos opcionais — chave ausente não mexe no campo.

```bash
curl -b j localhost:8080/api/users

curl -b j -X POST localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Bia","email":"bia@example.com","password":"senha_com_12_ou_mais",
       "role":"editor","scope_all_stores":true}'

curl -b j -X PATCH localhost:8080/api/users/<id> \
  -H 'Content-Type: application/json' -d '{"role":"editor"}'

# escopo por loja
curl -b j -X PATCH localhost:8080/api/users/<id> \
  -H 'Content-Type: application/json' \
  -d '{"scope_all_stores":false,"store_ids":["<store-uuid>"]}'
```

### Os dois caminhos de criação de usuário

Existe **um** caminho de criação (`service/create_user.go`), usado pelos dois pontos de entrada:

| | quem cria | `role` | `created_by` |
|---|---|---|---|
| `POST /api/auth/register` | o próprio usuário | sempre `viewer` | `NULL` |
| `POST /api/users` | um admin | escolhida | o id do admin |

Validação, normalização de e-mail (trim + lower), checagem de duplicado e hashing acontecem no
mesmo lugar. Duplicar a criação é como o hashing e a normalização divergem entre os dois caminhos,
e o bug aparece meses depois só em um deles.

`store_ids` é validado **antes** de criar: senão um id inexistente deixaria um usuário no banco com
a requisição respondendo erro.

**`ALLOW_OPEN_REGISTRATION=false`** faz a rota de auto-registro **não ser registrada**, em vez de
registrá-la e responder 404 no handler. A resposta fica byte a byte igual à de qualquer caminho
inexistente — um 404 "especial" ainda revelaria que a rota existe, que é justamente o que se quer
evitar ao pedir 404 em vez de 403. A criação por admin segue funcionando, e o boot emite um `WARN`
dizendo que a rota está fora.

Caminho inexistente responde **JSON** (`{"error":"not_found",…}`), não o texto puro que o chi
devolve por padrão.

**Não existe** convite por e-mail (não há SMTP neste plano) nem "trocar senha no primeiro acesso":
quem cria escolhe a senha e comunica por fora. Para senha esquecida, o CLI tem `reset-password`.

### RBAC

Três roles fixas em código, **sem tabela**: não existem `roles`, `permissions` nem
`role_permissions` no banco. Permissão é regra de aplicação, e mantê-la em código faz a revisão
dela ser code review em vez de arqueologia de dados.

| | `store:*` | `equipment:*` | `product:*` | `planogram:*` | `file:write` | `user:manage` |
|---|---|---|---|---|---|---|
| **admin** | read+write | read+write | read+write | read+write | ✅ | ✅ |
| **editor** | read+write | read+write | read+write | read+write | ✅ | ❌ |
| **viewer** | read | read | read | read | ❌ | ❌ |

Role desconhecida **não tem permissão nenhuma** — o default é negar, nunca cair em viewer nem em
admin por acidente.

`RequirePerm(p)` responde **403** quando o ator não tem a permissão, e roda sempre **depois** do
middleware de sessão: sem ator no contexto a resposta é 401, porque "não sei quem você é" é
diferente de "sei quem você é e você não pode".

A role vem do banco **a cada requisição**, não de um token assinado no login. Promover ou
desativar alguém vale na chamada seguinte, sem precisar de re-login e sem esperar token expirar.

**Toda rota mutante declara a sua permissão.** Isso não é promessa de code review: as rotas são uma
tabela de dados em `cmd/api/routes.go`, e `cmd/api/routes_test.go` varre a tabela e falha se alguma
rota mutante não declarar `RequirePerm`. As quatro exceções legítimas (register, login, logout,
change-password) estão em `authExemptMutations`, cada uma com o motivo escrito.

### Escopo por loja

`scope_all_stores = true` (o default) alcança todas as lojas. Com `false`, o alcance é a lista em
`user_stores`, carregada no ator pelo middleware de sessão — e **somente nesse caso**: quem tem
escopo total, o caso comum, não paga essa query.

A filtragem acontece **no banco**, por um helper único (`repository/postgres.ScopeStores`):

- `admin` ou `scope_all_stores` → query sem filtro
- sem escopo total e **sem nenhuma loja** → `1 = 0`, ou seja, lista vazia. Devolver a query sem
  filtro aqui seria dar acesso a tudo justamente a quem não tem acesso a nada.
- caso contrário → `WHERE <coluna> IN (...)`

Filtrar em memória depois de carregar é **proibido**. Recurso fora do escopo responde **404**,
nunca 403 — um 403 confirmaria que o recurso existe.

Ao voltar para `scope_all_stores = true`, os vínculos em `user_stores` são **apagados**. Guardá-los
faria um futuro `false` restaurar em silêncio um acesso que ninguém pediu de novo.

**A única trava de auto-proteção:** um admin não pode rebaixar a própria role nem se desativar
(→ 422). Ela é suficiente para a instalação nunca ficar sem admin, porque quem mexe já é admin e
não consegue remover a si mesmo. Um admin *pode* mexer em outro admin.

### CLI (`cmd/cli`)

O CLI é a saída de emergência: roda com acesso ao shell e à DSN, então **não** aplica as travas de
RBAC da API — quem chega ali já tem privilégio total. É como se recupera uma instalação que ficou
sem admin.

```bash
make create-admin EMAIL=ana@example.com PASSWORD=senha_com_12_ou_mais
make admin EMAIL=ana@example.com               # promove a admin
make reset-password EMAIL=ana@example.com      # gera e imprime uma senha nova
make reset-password EMAIL=ana@example.com PASSWORD=escolhida_por_mim
```

`create-admin` reaproveita o `Register` (que nasce viewer) e promove em seguida, em vez de duplicar
hashing e normalização de e-mail — duplicar é como os dois caminhos divergem meses depois em só um
deles. `reset-password` não exige a senha atual e derruba **todas** as sessões do usuário; não há
reset por token porque não há e-mail neste plano.

### Como a autenticação funciona

**Senha.** Argon2id com `t=3`, `m=64 MiB`, `p=4`, salt de 16 B, chave de 32 B. Um **pepper** global
(`PASSWORD_PEPPER`) é concatenado à senha antes do hash e **nunca** vai para o banco: com o banco
vazado mas o pepper intacto, os hashes não são atacáveis offline. O hash guardado é
auto-descritivo (`$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>`) e o `Verify` recomputa com os
parâmetros **lidos dele** — por isso aumentar o custo no futuro não invalida senha antiga: o login
detecta a diferença e faz **rehash transparente**.

**Sessão.** Token opaco de 32 B aleatórios em base64url, entregue em **um** cookie `session`
(`HttpOnly`, `SameSite=Strict`, `Path=/`, `Secure` = `COOKIE_SECURE`). O banco guarda apenas o
`sha256` em hex. Não há JWT e não há refresh token.

- `expires_at` é **deslizante**: renovado a cada uso, mas o `UPDATE` só vai ao banco depois de 5 min
  do `last_used_at` — senão toda requisição autenticada viraria uma escrita. O cookie é reemitido no
  mesmo momento, porque sem isso o `Max-Age` original mataria o cookie no cliente enquanto a sessão
  segue viva no banco.
- `absolute_expires_at` = criação + `SESSION_ABSOLUTE_TTL` e **nunca** é renovado: é o que garante
  que uma sessão roubada não vive para sempre só por ser usada.
- Trocar a senha apaga **todas as outras** sessões do usuário e mantém a atual.

**Anti-enumeração.** E-mail inexistente, senha errada, usuário desativado e usuário apagado
respondem exatamente o mesmo `401 invalid_credentials`, com a mesma mensagem. No caminho do e-mail
inexistente é executado um hash **dummy** com os mesmos parâmetros, para o tempo de resposta não
entregar quais contas existem. Senha curta no login também responde 401 — um 400 "senha curta"
seria um oráculo da política de senha.

**Rate limit.** Token bucket in-memory (sem Redis, por decisão do §2), com refil proporcional ao
tempo, GC de buckets ociosos e **teto de buckets** — sem teto o limiter é vetor de OOM. Duas
policies: `RATE_LIMIT_AUTH` (default `20/15m`) aplicada por **IP e por e-mail normalizado**, e
`RATE_LIMIT_GLOBAL` (default `600/1m`) por IP. O limite por credencial é o que trava password
spraying, onde o atacante troca de conta a cada tentativa e nunca estoura o limite de uma conta só.
Respostas trazem `X-RateLimit-Limit/Remaining/Reset`, e o 429 traz `Retry-After`.

Consequência de ser in-memory: o limite é **por processo**. Com duas instâncias, o limite efetivo
dobra. `/api/health` e `/api/ready` ficam fora do rate limit — um probe barrado por 429 é lido como
serviço morto.

**IP real.** `X-Forwarded-For` só é considerado quando o peer da conexão está em `TRUSTED_PROXIES`
(vazio em dev → IP do socket). A cadeia é lida da direita para a esquerda até o primeiro endereço
que não é proxy nosso. Sem essa condição, qualquer cliente escolheria o próprio IP e o rate limit
por IP deixaria de existir.

**Log.** Nunca contém senha, token, cookie ou `Authorization`. Além da disciplina de não logar esses
campos, a saída passa por um **redator**: valores de chaves que contenham `password`, `token`,
`secret`, `pepper`, `cookie`, `authorization` ou `credential` saem como `[REDACTED]`, inclusive
aninhados. `session_id` **não** é redigido — é um UUID, não um segredo, e apagá-lo destruiria a
correlação no log.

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
| `PayloadTooLarge` | 413 | `payload_too_large` |
| `TooManyRequests` | 429 | `too_many_requests` |
| qualquer outro | 500 | `server_error` |

Corpo: `{ "error", "message", "request_id", "details" }`. O **500 nunca vaza detalhe interno** —
a causa vai para o log, correlacionada pelo `request_id` que também volta no corpo.

O campo `derr.Error.Code`, quando preenchido, substitui o código padrão do `Kind` (é assim que o
login devolve `invalid_credentials` em vez de `unauthorized`). O **status continua vindo do `Kind`**,
e o override é ignorado em 5xx — um 500 não descreve o que aconteceu.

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
