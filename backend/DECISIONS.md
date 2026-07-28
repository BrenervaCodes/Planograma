# Decisões tomadas fora do PLANEJAMENTO.md

Uma linha por decisão, com o motivo. Só entra aqui o que o planejamento não especificava.

## F1

- **Módulo Go `planograma/backend`, não o path derivado do remote.** O §3 manda derivar do remote,
  que daria `github.com/BrenervaCodes/Projeto_Planograma/backend`. Confirmado com o Matheus usar o
  fallback: o backend nunca vai ser importado como biblioteca externa, e o path canônico só traria
  imports longos e sensíveis a maiúsculas.
- **Go 1.26.5**, fixado no `go.mod` (versão estável no momento da F1). O `golang-go` do apt está em
  1.22, fora de suporte de segurança.
- **`.golangci.yml` no formato v2.** O §4.1 mostra `linters-settings:` (formato v1); o
  golangci-lint atual é v2 e usa `linters.settings:`. As regras de `depguard` e a lista de linters
  são as mesmas do planejamento.
- **`make db-reset` reaplica `db/init/01_extensions.sql`.** O entrypoint do Postgres roda `db/init`
  só na criação do volume. Sem reaplicar depois do `CREATE DATABASE`, a `citext` não existe e a
  migration `0001` falha.
- **`make gen-secrets` cria o `.env` a partir do `.env.example`** já com `SESSION_SECRET` e
  `PASSWORD_PEPPER` gerados (`openssl rand -hex 32`). Se o `.env` já existir, não sobrescreve — só
  imprime os valores.
- **O Makefile carrega o `.env` (`-include` + `export`).** O §7 define as variáveis mas não diz
  quem as coloca no ambiente, e o §3 não lista biblioteca de dotenv. Fazer isso no Makefile evita
  adicionar dependência fora da lista de stack.
- **`request_id` não aparece nas linhas de boot.** O §F1 pede o campo "em toda linha"; ele é
  adicionado pelo logger derivado por requisição. Linhas emitidas antes de existir qualquer
  requisição não têm o campo — botar um valor falso ali (`"-"`) só polui a agregação.
- **`X-Request-ID` vindo do cliente é sanitizado** (máx. 64 caracteres, só `[A-Za-z0-9._-]`);
  qualquer outra coisa é descartada e um UUID é gerado. Ecoar o header cru permitiria injeção de
  header na resposta e quebra de linha no log.
- **`GET /api/version` não expõe versão do Go nem do sistema**, só `version`, `commit` e
  `commit_date` (que é a data do commit, vinda de `vcs.time` — não a data do build). A rota é pública (não existe sessão até a F2) e o resto é informação de fingerprint.
  Ambos vêm de `debug.ReadBuildInfo`, que o `go build` preenche sozinho — evita
  precisar de `-ldflags` no Makefile.
- **Ordem dos middlewares: `RequestID` → `Logger` → `Recovery`.** O logger precisa do id, e ficando
  por fora do recovery ele também registra os 500 gerados por panic.
- **Avisos do GORM (query lenta) vão para o zerolog** por um adaptador de 3 linhas, em vez de para
  o stdout cru, para não haver duas formas de log no mesmo processo.
- **`gorm.Config{SkipDefaultTransaction: true}`.** O GORM envolve cada escrita em transação
  implícita; as transações desta aplicação são explícitas (`repository/postgres/tx.go`, F4).
- **Timeouts do `http.Server`:** `ReadHeader` 10 s, `Read` 30 s, `Write` 30 s, `Idle` 120 s,
  shutdown 15 s. O planejamento exige que sejam explícitos mas não dá números.
- **`OpenDB` fecha o pool quando o ping falha.** Sem isso, cada uma das 5 tentativas de retry
  vazaria um pool de conexões.
- **`make db-seed` e `make admin` existem mas só imprimem em qual fase chegam** (F7 e F3), em vez
  de falhar com erro de compilação de um `cmd/cli` que ainda não existe.
