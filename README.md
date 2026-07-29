# Projeto Planograma

Cadastro de lojas, equipamentos e produtos, com edição visual de planogramas.

- **Frontend:** React 19 + Vite + Tailwind 4
- **Backend:** Go 1.26, Postgres 16, sessão opaca em banco, RBAC em código

Só o Postgres roda em container. A API roda na máquina.

## Rodar localmente

Precisa de Go 1.26+, Node 22+ e Docker Compose.

```bash
# 1. backend — em um terminal
cd backend
make gen-secrets     # gera .env com SESSION_SECRET e PASSWORD_PEPPER reais
make tools           # goose, golangci-lint, govulncheck, air
make up              # Postgres na 5432 (espera ficar pronto)
make migrate         # aplica db/migrations
make db-seed         # cria o admin de dev e dados de demonstração
make run             # API em http://localhost:8080

# 2. frontend — em outro terminal, na raiz do repo
cp .env.example .env.local
npm ci
npm run dev          # http://localhost:5173
```

`make gen-secrets` é obrigatório antes do primeiro `make run`: a config **recusa subir** com os
valores `CHANGE_ME` do `.env.example`, e recusa segredos com menos de 32 bytes.

O login inicial sai do `make db-seed` — e-mail e senha vêm de `DEV_SEED_ADMIN_EMAIL` e
`DEV_SEED_ADMIN_PASSWORD` no `backend/.env`. Para criar outro admin:

```bash
cd backend && make create-admin EMAIL=voce@empresa.com PASSWORD=senha_com_12_ou_mais
```

## Testes

```bash
cd backend
make test        # unitários, -race
make test-int    # integração contra o Postgres real (precisa de `make up`)
make lint        # golangci-lint nos três builds
make vuln        # govulncheck

npx vite build   # na raiz: build do frontend
```

A CI (`.github/workflows/ci.yml`) roda tudo isso mais `docker build`.

## Estado atual

O backend está completo para o escopo planejado: autenticação por cookie de sessão, RBAC com três
papéis, escopo por loja, CRUD de lojas/equipamentos/produtos/planogramas, upload de arquivo com
detecção de tipo por magic bytes, e telas de login/registro/usuários.

⚠️ **As telas de domínio (Lojas, Equipamentos, Produtos, Planogramas) ainda gravam em
`localStorage`**, não na API — veja `src/api/base44Client.js`. O login é de verdade e passa pelo
backend; os cadastros de domínio, não. Ligar os dois é o próximo passo, e não estava no escopo desta
implementação.

Operação, contrato dos endpoints e decisões de projeto estão em
[`backend/README.md`](backend/README.md) e [`backend/DECISIONS.md`](backend/DECISIONS.md).
