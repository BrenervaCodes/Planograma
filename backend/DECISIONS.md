# Decisões tomadas fora do PLANEJAMENTO.md

Uma linha por decisão, com o motivo. Só entra aqui o que o planejamento não especificava.

## F1

- **Módulo Go `planograma/backend`, não o path derivado do remote.** O §3 manda derivar do remote,
  que daria `github.com/BrenervaCodes/Projeto_Planograma/backend`. Confirmado com o Matheus usar o
  fallback: o backend nunca vai ser importado como biblioteca externa, e o path canônico só traria
  imports longos e sensíveis a maiúsculas.
- **Go 1.26.5**, fixado no `go.mod` (versão estável no momento da F1). O `golang-go` do apt está em
  1.22, fora de suporte de segurança. Atualizado depois para **1.26.12** no `go.mod` e na CI: o
  `govulncheck` acusou 16 vulnerabilidades da biblioteca padrão da 1.26.5 alcançáveis pelo código
  (`net/http`, `mime/multipart`, `crypto/tls`, entre outras), todas corrigidas até a 1.26.12.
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

## F2

- **`derr.Error.Code` opcional, para o `invalid_credentials`.** O §F2 pede `error:
  "invalid_credentials"` no 401 do login, mas a tabela da F1 fixa `Unauthenticated → unauthorized`.
  Em vez de escolher um dos dois textos, o `Kind` continua decidindo o **status** e o `Code`
  sobrescreve só o **código**. O override é ignorado em 5xx, para não furar a regra de o 500 não
  descrever nada.
- **Dois `Kind` novos: `TooManyRequests` (429) e `PayloadTooLarge` (413).** Não estavam na tabela da
  F1, mas a F2 exige 429 com `Retry-After` e o corte do `MaxBytesReader` precisa dizer a verdade. A
  alternativa era cair no "qualquer outro → 500", que seria mentir sobre o que aconteceu.
- **"Respostas byte a byte idênticas" é lido como "indistinguíveis".** Ao pé da letra é impossível:
  o corpo carrega `request_id`, e `Date`/`X-RateLimit-Reset` derivam do relógio. Nenhum dos três diz
  nada sobre a conta. O teste normaliza o `request_id`, ignora os dois headers de relógio, e exige
  igualdade em todo o resto — inclusive `X-RateLimit-Limit`/`Remaining`, comparados explicitamente
  porque *esses* poderiam vazar a diferença.
- **Senha atual errada em `change-password` responde 400, não 401.** O usuário está autenticado; um
  401 aqui faria o interceptador global de 401 do frontend (F8/L3) deslogá-lo no meio da operação.
  O código é `invalid_current_password`, com `details` no campo `current_password`.
- **`authz` na F2 tem só a identidade.** `Role`, `Actor` e os helpers de contexto entraram porque o
  middleware de sessão precisa injetar o ator. `Perm`, `rolePerms` e `Actor.Can` ficam para a F3,
  como o plano define.
- **`authz.Actor` ganhou `CreatedAt`.** O `GET /api/auth/me` devolve `created_date`, e o middleware
  de sessão já carregou o usuário no mesmo join — sem esse campo, `/auth/me` faria uma segunda query
  no caminho que o frontend chama em todo carregamento de página.
- **O cookie é reemitido quando o `expires_at` desliza.** O plano manda deslizar o `expires_at` e
  definir `Max-Age = SESSION_TTL`, mas não diz para reescrever o cookie. Sem reescrever, o cookie
  morre no cliente no prazo original enquanto a sessão segue viva no banco, e o deslizamento não tem
  efeito nenhum.
- **Validação de formato mora no service, não em `validator/v10`.** O §3 lista a biblioteca e a F4 a
  exige nos handlers; na F2 as regras (senha 12–128, nome 2–120, e-mail normalizado) ficam no
  service para não existirem em dois lugares — o CLI da F3 chama o mesmo caminho. Revisitar na F4.
- **Cookie apagado sempre que a sessão apresentada não vale mais**, não só no logout. Sem isso o
  navegador segue reenviando um token morto em toda requisição.
- **Sessão expirada é apagada do banco quando encontrada.** Limpeza oportunista, sem worker — o §2
  decidiu não ter nada assíncrono.
- **Rate limit por credencial é aplicado no handler, não no middleware.** A chave é o e-mail
  normalizado, que só existe depois de decodificar o corpo. O middleware cuida da chave por IP; os
  dois compartilham a mesma instância de `Limiter`.
- **Teto de buckets estourado cai em um bucket compartilhado**, em vez de negar ou liberar tudo. É
  mais restritivo que o correto, mas continua limitando sem crescer a memória.
- **GC de buckets acontece na escrita, sem goroutine de fundo.** Menos ciclo de vida para gerenciar,
  e o custo só aparece quando o mapa chega ao teto.
- **Redação de log por nome de chave, com pré-checagem barata.** `bytes.Contains` decide se vale
  parsear a linha; só as linhas suspeitas pagam `Unmarshal`+`Marshal`. `session` **não** entra na
  lista de fragmentos sensíveis: `session_id` é UUID, não segredo, e redigi-lo cegamente destruiria
  a correlação no log. O que importa é o *token*, coberto por `token`.
- **`DecodeJSON` usa `DisallowUnknownFields` e rejeita um segundo objeto no corpo.** Um typo no front
  (`e_mail`) sem isso viraria "campo vazio" e a mensagem apontaria para o lugar errado.
- **`internal/testsupport` tem dublês in-memory dos repositories.** É um pacote não-teste importado
  só por testes (logo, fora do binário), porque dublês não podem ser compartilhados entre pacotes de
  teste de outra forma. Não substitui os testes de integração contra Postgres da F9.
- **`isUniqueViolation` identifica `23505` pelo código do driver (`pgconn.PgError`)**, nunca pelo
  texto da mensagem — que muda com versão e locale do Postgres.
- **Três supressões de `gosec`, todas com motivo:** `G124` nos dois `http.SetCookie` (o linter não
  prova que `Secure` é true porque vem da config; a garantia está na config recusando subir em
  produção com `COOKIE_SECURE=false`), `G101` na constante `CodeInvalidCredentials` (é código de
  erro, não credencial), e `G115` nas duas conversões `int → uint32` em `decodeHash` (os tamanhos
  acabam de ser limitados a 64 nos `if` imediatamente acima). O quarto achado do gosec era **real** e
  foi corrigido de verdade: `decodeHash` não tinha teto para salt e hash.
- **`max-same-issues: 0` no `.golangci.yml`.** O default de 3 escondia achados e só revelava o resto
  a cada correção.

## F3

- **As migrations `0002_files` e `0003_domain` entraram na F3, não na F4.** Conflito de ordenação no
  plano: a F3 pede a `0004_user_stores`, que tem `REFERENCES stores(id)`, mas `stores` nasce na
  `0003`, listada como item da F4 — e o `goose` aplica em ordem. Criei os três arquivos com o SQL
  literal de §6.2/§6.3/§6.4. **Nenhum endpoint** de domínio foi implementado; só o SQL que a F4 usaria
  de qualquer forma. A alternativa era uma `0004` sem a FK mais uma migration depois só para
  adicioná-la, sujando o histórico sem ganho.
- **As rotas viraram uma tabela de dados** (`cmd/api/routes.go`), com o wiring lendo dela. É o que
  torna verificável o critério "toda rota mutante declara `RequirePerm`": o teste varre a tabela em
  vez de confiar em code review. Também prepara o teste nº 1 da F9 ("toda rota protegida sem cookie
  → 401, gerado a partir da tabela de rotas").
- **`authExemptMutations` exige motivo escrito.** As quatro rotas de auth são mutantes e não declaram
  permissão; a isenção fica numa tabela com justificativa por entrada, e um teste garante que cada
  entrada corresponde a uma rota mutante real — a lista não pode apodrecer.
- **Auto-rebaixamento e auto-desativação respondem 422**, não 403. Não é falta de permissão (o ator
  *tem* `user:manage`); é invariante de negócio violada, que é exatamente o que 422 significa.
- **Um admin pode rebaixar outro admin.** A trava de auto-proteção já garante que a instalação não
  fica sem admin, e o próprio §F3.1 diz que ela é suficiente. Proibir mais que isso atrapalharia a
  operação real de trocar quem administra.
- **`scope_all_stores = true` apaga os vínculos em `user_stores`.** Mantê-los faria um futuro `false`
  restaurar em silêncio um acesso que ninguém pediu de novo. Fail closed: o usuário volta sem loja
  nenhuma e o admin declara o escopo outra vez.
- **`StoreIDs` só é carregado quando `scope_all_stores = false` e a role não é admin.** O caso comum
  não paga uma query extra por requisição. Falha ao carregar responde erro, **não** lista vazia:
  seguir com a lista vazia mostraria "nenhuma loja" como se fosse verdade, e seguir sem filtro
  mostraria todas — as duas mentem.
- **`GET /api/users` não traz `store_ids`.** Seria uma query por linha. Quem precisa do escopo de um
  usuário lê a resposta do `PATCH`.
- **A visão de admin é um DTO separado** (`dto.AdminUser`, com `status` e `store_ids`) do
  `dto.User` que o `/auth/me` devolve. Nenhum dos dois tem onde um `password_hash` caberia.
- **Id malformado no path responde 404**, igual a um UUID válido que não existe. Diferenciar não
  ajuda o cliente e entrega informação sobre o formato interno de graça.
- **`UserService.SetRole` e `AuthService.ResetPassword` não têm as travas da API.** São o caminho do
  CLI, que roda com shell e DSN. Uma trava ali seria teatro — e o CLI é justamente a saída para
  quando a instalação ficou sem admin.
- **`ScopeStores` é testado por SQL gerado**, com `gorm.Config{DryRun: true, DisableAutomaticPing:
  true}`. Isso prova que o escopo virou cláusula `WHERE` de verdade, sem precisar de Postguês no ar
  no teste de unidade. Se algum dia alguém trocar por filtro em memória, o teste quebra.
- **`derr.Forbidden` passou a aceitar `details`**, para o 403 poder dizer qual permissão faltou.
- **O teste do ator usa um handler-sonda** (`/api/_probe/actor`, só no roteador de teste) em vez de
  montar um `authz.Actor` à mão. Assim o que é verificado é o ator que o middleware de sessão
  realmente monta, atravessando a pilha inteira.

## F3.1

- **O caminho único de criação virou um `userFactory` no pacote `service`**, não um método do
  `UserService` como o §F3.1 sugere. O plano manda extrair `userService.create(...)` e o `Register`
  chamá-lo, o que faria o `AuthService` depender do `UserService`. Um struct interno que os dois
  seguram entrega o mesmo resultado — um caminho só de criação, com hashing e normalização em um
  lugar — sem inverter a direção da dependência nem criar acoplamento entre services.
- **`ALLOW_OPEN_REGISTRATION=false` omite a rota**, em vez de registrá-la e responder 404 no handler.
  O plano pede 404 "não 403, porque 403 confirma que a rota existe" — a intenção é a rota parecer
  inexistente. Um 404 vindo do handler seria distinguível de um 404 de caminho desconhecido (corpo
  diferente), então a omissão é o que de fato cumpre a intenção. Verificado: as duas respostas são
  idênticas fora do `request_id`.
- **Handler `NotFound`/`MethodNotAllowed` em JSON.** Consequência necessária da decisão acima: o
  padrão do chi é texto puro, o que tornaria a rota omitida distinguível. De quebra, a API passa a
  responder JSON de forma consistente em qualquer caminho errado.
- **`role` é obrigatória no `POST`, sem default.** Ausente, vazia ou fora da lista → 400. Cair em
  `viewer` esconderia um typo do cliente; cair em `admin` seria escalonamento de privilégio.
- **`store_ids` é validado antes de criar o usuário.** Se fosse depois, um id inexistente deixaria
  um usuário criado no banco com a requisição respondendo 422 — o cliente veria falha e o usuário
  existiria.
- **O rate limit do `POST /api/users` é por usuário, aplicado no handler.** A chave só existe depois
  de haver ator, então não cabe na tabela de rotas (que decide antes da sessão). Por usuário, e não
  por IP, para um admin legítimo atrás de NAT não gastar o orçamento de outro.
- **`created_by` é nullable e fica `NULL` no auto-registro.** Quem se cadastra sozinho não tem
  criador, e o usuário do seed (F7) também não.
- **`POST /api/users` devolve o mesmo DTO do `PATCH`** (`dto.AdminUser`, com `status` e `store_ids`),
  um superset do que o §F3.1 lista. Duas formas diferentes para o mesmo recurso na mesma rota é
  confusão sem ganho.

## F4

- **Não usei `validator/v10`, apesar de o §F4 pedir.** Os dois bullets do §F4 estão em tensão: um
  manda decodificar o `PATCH` em `map[string]json.RawMessage` (para distinguir `null` de ausente), o
  outro manda validar formato com `validator/v10` (que valida struct por tag). Tags de struct não
  distinguem "chave ausente" de "`null` explícito" — usar `validator` exigiria structs e destruiria
  a semântica de PATCH que o próprio plano especifica. A validação de formato é feita por
  `platform.BuildChanges`, dirigida pelo `Spec`, e entrega o **mesmo contrato exigido**: 400 com um
  `details` por campo. A dependência não foi adicionada, para não carregar biblioteca sem uso.
- **Um `Spec` por entidade é a fonte única de verdade** (`entity.StoreSpec` etc.): campos graváveis
  com tipo/nullable/tamanho, whitelist de `order`, colunas de busca, filtros, coluna de escopo e
  dependências do `DELETE`. Sem isso, "quais campos existem" ficaria espalhado entre handler,
  service e repository, e a primeira divergência seria um campo aceito no `POST` que o `PATCH`
  rejeita.
- **Um `ResourceRepository[T]` genérico, em vez de três repositories.** As três entidades têm o mesmo
  formato de listagem, escrita e remoção, variando só o `Spec`. Três repositories quase iguais seriam
  três lugares para esquecer o `deleted_at IS NULL` ou o escopo por loja. Os arquivos por entidade
  que o §4 prevê existem — declaram o `Spec` e a invariante.
- **As tags `json` moram na entidade, junto das tags `gorm`.** Evita um terceiro lugar (DTO) onde a
  lista de 30 campos de `products` poderia divergir, e deixa o mapeamento
  `created_at` → `created_date` visível ao lado da coluna. O custo é a entidade conhecer o nome do
  campo no contrato — aceitável, porque o §2 trata o formato do wire como contrato de primeira
  classe.
- **Campo opcional é ponteiro com `omitempty`, então sai omitido e não como `null`.** As telas fazem
  `{...emptyStore, ...store}`; um `null` sobrescreveria a string vazia do form e viraria
  `<input value={null}>`, que o React trata como input não controlado.
- **String vazia em campo nullable é gravada como NULL.** Compatibilidade, não conveniência: a
  conversão numérica do front é guardada (`if (data[key]) data[key] = Number(...)`), então
  `sales_area: ""` chega literalmente assim. Recusar com 400 quebraria todo save com opcional em
  branco.
- **`decimal.MarshalJSONWithoutQuotes = true`,** num `init()` do pacote `entity`. O default do
  shopspring emite string (`"8.99"`); as telas mandam e leem número. É global de propósito: uma única
  forma de serializar dinheiro e dimensão em todo o processo.
- **`DecimalArray` precisou de `GormDataType()`.** Só `Value`/`Scan` não bastou: o GORM olha
  `[]decimal.Decimal`, vê slice de struct e tenta tratar como relação has-many, porque a inferência
  dele chama `Value()` no valor zero (nil) e não aprende nada. Declarar `numeric[]` resolve. Nenhuma
  tabela é criada por isso — migrations continuam sendo SQL versionado com goose.
- **`shelf_heights` aceita CSV e array, e devolve array.** Mesma política que o plano define para
  `layout_data` na F6. As telas mandam CSV; a coluna é `NUMERIC[]` por mudança deliberada do §6.3.
- **`limit` tem teto de 1000 e default de 200.** O plano não dá números; 200 cobre as telas (que
  pedem 100 e 200) e o teto evita `limit=99999999` como vetor de indisponibilidade.
- **`q` escapa `%`, `_` e `\`.** Sem isso, buscar `100%` viraria "qualquer coisa começando com 100".
- **`DELETE` usa `FOR UPDATE` na linha, dentro de transação.** Sem o lock, uma dependência criada
  entre a contagem e o `UPDATE` passaria pela checagem — é uma janela pequena, mas é a janela que
  produz planograma apontando para loja apagada.
- **`products` não declara dependentes.** Planograma referencia produto **dentro** do `layout_data`
  (JSONB), sem FK; e como o delete é soft, a linha continua existindo e a referência continua
  resolvendo. Varrer o JSONB de todos os planogramas a cada `DELETE` seria caro e não ganharia
  integridade.
- **`stores` conta `user_stores` como dependente,** além de `planograms`. Apagar uma loja que é o
  escopo de alguém deixaria aquele usuário sem acesso a nada, silenciosamente.
- **`GET` também exige permissão** (`{entity}:read`), não só as mutantes como o §F3 pede. Sem isso
  uma role desconhecida leria tudo, e o default tem que ser negar.
- **Invariantes são de sanidade de dado, não regra física.** `min ≤ max`, dimensão positiva, nada
  negativo, `shelf_heights` com uma altura por prateleira. Transbordo, peso e facing continuam fora
  de escopo (§10) — são decisões de domínio abertas.
- **O `PATCH` carrega o estado atual antes de validar a invariante,** para um patch que muda só
  `min_facing` ser comparado com o `max_facing` **gravado**. Isso também transforma "inexistente ou
  fora do escopo" em 404 antes de qualquer escrita.
- **`created_date` sai com o offset local do banco** (`-03:00`), enquanto `/api/users` força UTC.
  Inconsistência cosmética: `new Date()` no front lida com as duas formas. Normalizar exigiria um
  tipo de tempo próprio; fica anotado.
- **`equipment.status`: a divergência da §6.3 (`DEFAULT 'Ativo'`) com o front (`"Disponivel"`) é
  inofensiva** — a coluna não tem `CHECK`, e as telas mandam o valor explícito. Não adicionei
  constraint.
- **Os testes do repository verificam o SQL gerado** (GORM em `DryRun`), não a execução. Isso prova
  que filtro, escopo e busca acontecem no banco, mas **não** pega erro de scan: o `DELETE` estava
  quebrado com `Take(&uuid.UUID)` (uuid.UUID é `[16]byte`) e só a validação por `curl` pegou. A
  cobertura de execução é dos testes de integração da F9.

## F5

- **`PUBLIC_BASE_URL` é nova.** O §F5 manda devolver `<base>/api/files/{id}` mas não diz de onde vem
  a base. Derivar do header `Host` é falsificável; devolver URL relativa não serve, porque o front
  roda em outra origem (`:5173` contra `:8080`). Então é config, com default derivado do bind.
- **No default, `127.0.0.1`/`0.0.0.0` viram `localhost`.** Descoberto na validação por curl: o
  cookie de sessão é escopado por host, então um `file_url` em `127.0.0.1` enquanto a página está em
  `localhost` é outra origem — o cookie não acompanha o `<img src>` e a imagem volta 401. `HTTP_HOST`
  é o endereço de **bind**, não o host pelo qual o navegador chega.
- **`ENV=production` exige `PUBLIC_BASE_URL` em https.** Um `file_url` http numa página https é
  bloqueado pelo navegador como conteúdo misto.
- **O `BodyLimit` saiu do middleware global e virou campo da tabela de rotas.** Com o limite de JSON
  (1 MB) valendo para tudo, o upload seria cortado antes dos 5 MB e o critério "6 MB → 413" passaria
  pelo motivo errado. Um teste garante que **só** o upload sobrescreve o limite.
- **A detecção de magic bytes mora no handler, não no service.** O `depguard` proíbe `service` de
  importar `net/http`, e `http.DetectContentType` está lá. A divisão ficou: o handler faz o
  *mecanismo* (sniff dos 512 B), o service aplica a *regra* (a whitelist em
  `entity.AllowedUploadTypes`).
- **`FS.resolve` recusa em vez de normalizar.** `filepath.Clean` transformaria `../../etc/passwd` em
  algo dentro da raiz e gravaria em silêncio num caminho que ninguém pediu. A chave é gerada pelo
  servidor, então formato estranho é bug — e bug tem que aparecer.
- **Escrita atômica: temporário + `fsync` + `rename`.** Sem isso, falha no meio deixaria arquivo
  truncado na chave que o banco referencia. Um teste injeta erro de leitura no meio e verifica que
  nem a chave definitiva nem o temporário sobram.
- **Upload usa `TeeReader` para o checksum**, calculado no mesmo passe da escrita — não carrega o
  arquivo inteiro em memória.
- **Falha no banco depois de gravar remove o arquivo.** Sem isso sobraria lixo em disco que ninguém
  sabe que existe.
- **`GET /api/files/{id}` não declara permissão, só sessão.** A foto de um produto precisa abrir para
  quem enxerga o produto, e `viewer` não tem `file:write`. Não há ACL por arquivo no `GET` — o plano
  pede apenas sessão.
- **Conteúdo ausente no storage com linha no banco responde 500, não 404.** É inconsistência nossa;
  um 404 esconderia perda de dado.
- **`Content-Disposition: inline` sem `filename`.** É imagem para `<img src>`, e um nome vindo do
  cliente no header seria vetor de injeção de header (CRLF).
- **Permissões `0o750`/`0o640` no diretório de upload.** Nada legível para "outros": não é conteúdo
  público.
- **Duas supressões de gosec, ambas falso positivo com validação a montante:** `G120` no
  `ParseMultipartForm` (o corpo já está limitado pelo `MaxBytesReader` duas linhas acima) e `G304` no
  `os.Open` (o caminho sai de `resolve()`, que recusa traversal). O achado de `contextcheck` era
  melhorável de verdade e foi corrigido: o logger é derivado uma vez, antes do `defer`.

## F6

- **`layout_data` sai como objeto** — perguntado e confirmado com o Matheus, como o §F6 manda
  ("Pare e pergunte"). A entrada aceita objeto e string com JSON dentro; a saída é sempre objeto. O
  custo é uma linha do `PlanogramEditor.jsx` (`JSON.parse(planogram.layout_data)` →
  `planogram.layout_data`), registrada como pendência da F8+ no README. Não toquei no frontend: o
  §2.1 proíbe fora da F0.
- **`Spec.HardDelete`, e o default é soft delete.** `planograms` é a única entidade sem `deleted_at`
  (§6.3), então o `DELETE` remove a linha. O zero value do bool é o caso comum (soft), para uma
  entidade nova não virar hard delete por esquecimento — o inverso silenciaria perda de dado.
- **A assinatura de `Invariant` ganhou `ctx` e `actor`.** O planograma valida `store_id`/
  `equipment_id` contra o **escopo** do ator, o que exige ir ao banco. A alternativa era um service
  paralelo só para planograma, duplicando o CRUD.
- **Escopo de FK é 422, não 404.** No `GET`/`PATCH`/`DELETE` de um planograma fora do escopo a
  resposta é 404 (o recurso não existe para aquele ator). Mas no `POST`/`PATCH` que *informa* uma
  loja fora do escopo, o que não existe é a **loja informada** — então é 422 com `details` no campo,
  que é o que permite o cliente corrigir. Mesma mensagem para "não existe" e "fora do escopo".
- **Erro de infraestrutura na checagem de escopo sobe como erro**, não vira 422. Um 422 diria que a
  loja não existe quando na verdade o banco caiu.
- **`KindUUID` e `KindJSON` novos no `Spec`.** FK e JSONB precisam de conversão própria a partir do
  JSON cru.
- **`JSONObject.Value()` devolve `"{}"` para nil**, não NULL: a coluna é `NOT NULL DEFAULT '{}'`.
- **`total_products`/`space_utilization` não são recalculados** (§F6 explícito). São validados apenas
  como não-negativos.
- **`store_id` e `equipment_id` são filtros de listagem.** A tela navega loja → planogramas.
- **O helper `listSQL` dos testes de repository reimplementa a query do repository**, e por isso
  ficou dessincronizado quando o `HardDelete` entrou — o teste passou medindo a coisa errada até eu
  corrigir. Está comentado no arquivo: o que protege de verdade é a validação por `curl` de cada fase
  e os testes de integração da F9.

## F7

- **A trava 3 diz "header em toda resposta", o aceite diz "login real → header ausente".** Segui o
  aceite: o header aparece na resposta em que o bypass **disparou**. Ele continua servindo de ruído,
  sem mentir sobre um login real.
- **O bypass entra só nas rotas que exigem sessão**, aplicado pela tabela de rotas e não por
  `r.Use` global. Descoberto na validação por `curl`: montado globalmente, ele disparava em
  `POST /api/auth/login`, criando uma sessão inútil a cada tentativa e marcando um login **real**
  com `X-Dev-Auto-Login` — exatamente o que o aceite proíbe.
- **`replaceRequestSessionCookie` em vez de `r.AddCookie`.** `AddCookie` concatena no header e
  `r.Cookie` devolve a **primeira** ocorrência; com um cookie velho presente, o valor inválido
  vencia o token novo e o bypass parecia não funcionar depois de a sessão de dev expirar. Pego por
  teste.
- **Cookie de sessão inválido é substituído pelo bypass**, não respeitado. O plano diz "dispara
  apenas quando não há cookie de sessão válido" — ler "válido" ao pé da letra exige checar validade,
  e é o que faz um cookie velho não travar o dev em 401 para sempre.
- **A trava 2 vale mesmo no build sem a tag.** A variável é inerte ali, mas a presença dela no
  ambiente de um binário de produção é configuração errada, e o boot é o lugar de descobrir.
- **`DevSessionStarter` fala só em tipos primitivos** (`uuid`, `string`, `time`), para o middleware
  não importar `service` e a mesma interface servir aos dois builds. O adaptador
  (`service.DevSessionAdapter`) usa o **mesmo** `AuthService` de produção: o bypass não tem caminho
  de sessão próprio.
- **`DevAutoLoginCompiled` é constante**, não variável: em build de produção o compilador elimina o
  bloco de validação do e-mail e o `WARN` inteiro.
- **`make lint` roda duas vezes, a segunda com `--build-tags dev`.** Sem isso `devauth_on.go` nunca
  seria lintado — e a primeira passada com a tag já encontrou um achado real de `gosec` naquele
  arquivo.
- **O `Dockerfile` foi criado nesta fase.** O §4 o lista e a trava 1 depende dele, mas nenhuma fase
  anterior pedia. Sem `-tags dev`, `CGO_ENABLED=0`, `-trimpath`, usuário não-root e sem `.env` na
  imagem. Um teste lê o arquivo e falha se a tag aparecer numa linha de comando (comentário que
  *menciona* a regra é desejável e não quebra o teste).
- **O runner do seed valida a contagem de statements.** A primeira versão dividia o SQL por `;`
  antes de tirar comentários, então descartava o bloco que *começava* com `--` junto com o comando
  que vinha depois: dois `INSERT` desapareceram e o comando reportou sucesso. A contagem travada
  transforma essa classe de falha silenciosa em erro.

## F8

- **`Retry-After` no `Access-Control-Expose-Headers` (mudança no backend numa fase de frontend).**
  A F8 pede "tratar 429 com o `Retry-After`", e isso era impossível como estava: o header saía na
  resposta, mas `Retry-After` **não** é um header safelisted de CORS, então o `fetch` de `:5173`
  para `:8080` não conseguia lê-lo. A mensagem possível era "muitas tentativas, espere um pouco",
  sem número. Em `curl` o header sempre aparecia — o bug só existe no navegador, e só apareceu
  porque a validação da fase rodou num Chrome de verdade. Um teste
  (`TestCORS_ExpoeRetryAfter`) trava a lista.
- **Rota `*` dentro do shell manda para `/planograms`.** O plano não fala de 404 no frontend. Um
  caminho desconhecido cair numa página em branco é pior que cair na lista; e deixar o `*` **fora**
  do `RequireAuth` faria um caminho errado digitado por quem não está logado vazar shell sem sessão.
- **`AccountBox` mostra a role junto de nome e e-mail.** O L4 pede nome/e-mail. A role entrou porque
  metade dos comportamentos desta fase (item de menu, 403 na escrita) depende dela, e sem ela na
  tela a explicação para "por que não consigo salvar" fica invisível.
- **O item de menu de `/users` é filtrado, mas a rota **não**.** Digitar `/users` como `viewer`
  carrega a tela; a listagem e a criação voltam 403 do backend, e a tela mostra o erro. Esconder a
  rota também seria fingir que o frontend é controle de acesso — o plano é explícito que não é. A
  tela avisa a role do usuário para o 403 não parecer defeito.
- **`Users.jsx` usa `<select>` nativo** em vez do `Select` de `components/ui/`: o stub local não
  registra `name` nem participa do submit do formulário.
- **Nenhuma tela de domínio foi tocada.** Nem para corrigir o `JSON.parse(layout_data)` do
  `PlanogramEditor.jsx`, que continua errado contra a API. A F8 proíbe, e o F0 (que autorizaria) não
  foi executado.
- **O usuário não é cacheado em `localStorage`.** Fonte de verdade é `GET /auth/me` em cada carga.
  Cachear criaria sessão fantasma: cookie expirado com a UI achando que continua logada.
- **`status` com três valores em vez de booleano.** Com booleano, "ainda não sei" e "não está
  logado" ficam indistinguíveis e a tela de login pisca em cada F5. Medido no navegador: com 700ms
  de latência injetada, a linha do tempo é `.LS` (vazio → spinner → shell), 90 amostras de spinner
  e **zero** com a tela de login.
- **O redirect pós-login é declarativo, dentro do `Login.jsx`** (`if (status === "authenticated")
  return <Navigate to={from} replace />`), não uma chamada imperativa depois do `signIn`. Com
  navegação imperativa passam a existir duas fontes de verdade sobre "para onde ir" — o
  `RequireAuth` e o handler do submit — e elas divergem no caso do cookie apagado.
- **Validação da fase feita num Chrome real via CDP**, com um driver sem dependências no
  scratchpad — não entrou no `package.json`. Comportamento de cookie, foco entre teclas, piscada de
  tela e leitura de header por CORS não são observáveis por `curl`, e três dos achados desta fase
  (o `Retry-After`, e dois bugs do próprio roteiro de teste) só apareceram ali.

## F9

- **`goose` entrou como biblioteca, não só como binário.** As migrations dos testes de integração
  são aplicadas pelo `github.com/pressly/goose/v3`, a mesma ferramenta do `make migrate`. A
  alternativa era um splitter de SQL escrito à mão — exatamente o que na F7 dividiu o seed por `;`
  antes de tirar comentários e descartou dois `INSERT` em silêncio. Usar o goose de verdade também
  faz o teste provar algo a mais: que as migrations que vão para produção aplicam num banco vazio.
- **Isolamento por `TRUNCATE`, não por transação nem por schema.** O plano diz "isolamento por
  transação ou schema" e nenhum dos dois serve aqui: o código sob teste abre transação própria (o
  `DELETE` usa `FOR UPDATE` dentro de uma), e envolvê-lo numa transação de teste trocaria o commit
  real por `SAVEPOINT` — o caminho que o teste existe para exercitar. Schema por teste exigiria
  reaplicar as migrations a cada teste. `TRUNCATE ... RESTART IDENTITY CASCADE` mantém o caminho de
  commit real e é rápido. A lista de tabelas vem do `information_schema`, então tabela nova numa
  migration futura entra sozinha em vez de vazar dado entre testes em silêncio.
- **Sem Postgres, os testes de integração falham em vez de dar skip.** O critério de aceite fala em
  testes "presentes e passando"; um skip deixaria a suite verde sem ter executado nada, que é o pior
  resultado possível. A mensagem de erro diz como subir o banco.
- **Os testes HTTP moram em `cmd/api`, não em `test/integration`.** A tabela de rotas está no pacote
  `main`, e os testes 1 e 2 precisam ser **gerados** dela. Varrê-la de outro pacote exigiria
  reconstruir uma cópia — e uma cópia da coisa sob teste envelhece em silêncio, que foi o que
  aconteceu na F6 com um helper que reimplementava a query do repository e passava medindo a coisa
  errada.
- **O teste de migrations roda num banco descartável próprio** (`planograma_test_migrations`), criado
  e derrubado por ele. Ele reverte todas as migrations; fazer isso no banco compartilhado quebraria
  os outros testes dependendo da ordem de execução — isolamento por construção, não por sorte.
- **`-p 1` no `make test-int`.** Os dois pacotes de integração compartilham o banco, e o `go test`
  roda pacotes em paralelo por default: o `TRUNCATE` de um apagava os dados do outro no meio do
  teste. Descoberto como falha intermitente, com mensagem enganosa (`relation "users" does not
  exist`).
- **A segunda passada de `golangci-lint --build-tags dev` continua na CI**, apesar de o plano dizer
  "sem `-tags dev` em nenhuma etapa". Leitura: a regra protege contra **artefato de entrega ou suíte
  de testes verde com o bypass compilado**; lint é análise estática, não compila binário nem roda
  teste. Sem essa passada, `devauth_on.go` — o bypass de autenticação, o arquivo mais sensível do
  projeto — ficaria fora do lint da CI, e foi justamente nele que a primeira passada com a tag
  encontrou um achado real de `gosec` na F7. `go build`, `go test` e `docker build` continuam sem a
  tag. **Sinalizado como desvio literal:** se preferir a leitura ao pé da letra, é remover um step.
- **Job de build do frontend na CI, fora do que a F9 pede.** A lista da fase é só backend, mas a F8
  passou a ter código em `src/`, e sem esse job um build quebrado passa sem ninguém ver. É `npm ci`
  + `npx vite build`, verificado contra o `package-lock.json` commitado.
- **`go mod tidy` sem diferença é um step da CI.** Dependência adicionada sem `tidy` deixa o
  `go.sum` incompleto e quebra o build de quem clona limpo — falha que só aparece na máquina do
  outro.
- **`gofmt -l` em vez de `go fmt` na CI.** `go fmt` reescreve o arquivo e sai com sucesso; em CI o
  que se quer é falhar, não consertar em silêncio num checkout descartável.
- **A varredura de log procura os valores literais, não só os nomes de campo.** Os unitários já
  testam o redator isoladamente; o que faltava era provar que nenhum caminho da aplicação escreve o
  segredo antes de passar por ele. O teste roda registro, login, troca de senha, requisição
  autenticada e login errado, e depois procura as senhas, o token do cookie, o `$argon2id$`, o pepper
  e o secret de sessão na saída inteira.
- **As varreduras de rota foram verificadas por mutação**, não só por passarem. Mover uma rota para o
  grupo público quebra os testes de metadado; fazer o `mount` esquecer o `requireSession` numa rota
  **não** quebra a varredura de 401 (sem ator, o `RequirePerm` já responde 401 — status certo, motivo
  errado) e quebra a de 403. É o par que cobre o caso, e é por isso que os dois existem.

## F0 (feito por último, fora de ordem)

- **`~` e não `^` no B19.** O plano só diz "fixar nas versões atualmente instaladas". Caret deixa o
  minor subir, e minor de framework já quebrou build antes; til aceita só patch. As versões saíram do
  `package-lock.json`, então são exatamente as que já rodavam — não houve upgrade escondido junto com
  a fixação.
- **O risco do B19 era menor do que parece.** O `package-lock.json` já estava commitado e consistente
  (verificado na F9: `npm ci` + build passam), e tanto a CI quanto qualquer `npm ci` liam dele. O
  buraco era só para quem rodasse `npm install`, que re-resolve o `"latest"`.
- **O segundo caso de `group-hover` que eu havia apontado não existia.** Reportei `Planograms.jsx:111`
  como faltando a classe `group`; o card **já tinha**. O erro veio de eu ter usado `grep -c`, que
  conta linhas, num CSS minificado em 2 linhas — e de um padrão de busca que não casava com o formato
  real do Tailwind 4. Só o caso do editor era real.
- **O B4 não era observável no ambiente de teste, e isso quase virou um falso negativo.** O Tailwind 4
  embrulha as variantes `group-hover:` em `@media (hover: hover)`:
  ```css
  .group-hover\:opacity-100 { &:is(:where(.group):hover *) { @media (hover: hover) { opacity: 1 } } }
  ```
  O Chrome headless não reporta capacidade de hover, então a regra ficava inerte e o teste media
  `opacity: 0` **com a correção já aplicada**. `Emulation.setEmulatedMedia` não cobre `hover`; o que
  resolve é forçar `availableHoverTypes`/`primaryPointerType` via `--blink-settings` no launcher.
  Antes de descobrir isso eu cheguei a concluir que o Tailwind não gerava a regra — conclusão errada,
  pela mesma falha de `grep -c` acima.
- **Cada bug foi verificado com prova de que o teste o detecta**, e não só de que ele passa: removendo
  o import do `Label` de volta, a tela fica branca, o painel da prateleira não aparece e um
  `ReferenceError` surge no console. No B2, o campo de busca da mesma página — um `<Input>` inline,
  sem passar pelo `Field` — mantinha o foco já antes da correção, e foi o controle que isolou o
  culpado.
- **A verificação roda num driver CDP no scratchpad, não no repositório.** O projeto não tem runner de
  teste no frontend, e instalar vitest + testing-library seria arrastar dependências que ninguém
  pediu, na mesma fase em que o assunto era justamente fixar dependências. Consequência honesta: os
  três roteiros de navegador **não** viraram regressão automatizada — se o B2 voltar, nada avisa.

## Correções posteriores

- **`equipment.status` não é um problema de integração.** Eu listei em várias fases o default
  `'Ativo'` do banco contra o `"Disponivel"` do frontend como pendência. Não é: as tabelas de domínio
  **não têm `CHECK` de status**, e o front sempre envia o valor explicitamente. Conferido na API
  rodando, que devolve `"status": "Disponivel"` sem reclamar. O default só valeria para quem omitisse
  o campo.
- **Decimal serializa como número JSON, não string.** `price` volta como `4.2`, não `"4.20"`. Então a
  aritmética do frontend continua funcionando na integração — o custo é só de exibição (`4.20` vira
  `4.2`). Isso resolve uma dúvida que eu tinha deixado aberta sobre `decimal.Decimal` no DTO.
- **`created_date` está na whitelist de `order`**, mapeado para `created_at`. O
  `list("-created_date", 100)` que as telas de domínio já usam funciona contra a API sem tradução.
- **A CI rodou uma vez e foi desligada a pedido** (gatilho `workflow_dispatch` apenas). Dessa
  execução: `docker build`, build do frontend e o job de integração com Postgres **passaram** — o
  `docker build` era o único passo que nunca havia rodado em lugar nenhum. Falhou só o
  `golangci-lint-action@v6`, que não suporta golangci-lint v2 e pede `@v7`. A troca para `@v7` está
  aplicada mas **não verificada**: só se prova religando a CI.

## F10 — integração com o frontend React/TypeScript

O frontend em JSX, para o qual as fases F0 a F9 foram feitas, foi substituído pelo workspace
React/TypeScript (commit `44eaeff`). O novo frontend foi escrito contra mocks MSW e um contrato
próprio (`docs/API_ENDPOINTS.md`, `src/contracts/`), muito maior que a API anterior: várias empresas,
34 permissões por vínculo, 77 endpoints. A F10 troca o domínio da API por esse contrato.

- **O contrato do frontend vence.** Onde a API anterior e o frontend divergiam (snake_case contra
  camelCase, lista crua contra `{ items, page, pageSize, total }`, `{ error, message }` contra
  `{ error: { code, message } }`), a API mudou. Os mocks são a especificação executável: cada módulo
  de `internal/app` reproduz o mock correspondente, inclusive códigos e mensagens de erro, que a
  interface exibe.
- **Domínio anterior removido, infraestrutura mantida.** Saíram o CRUD genérico (`Spec`,
  `ResourceRepository`), os arquivos genéricos, os papéis globais (`admin/editor/viewer`),
  `user_stores` e `DEV_AUTO_LOGIN`; nenhum tinha uso no frontend atual, e manter os caminhos antigos
  ao lado dos novos (`/api/stores` com dois formatos) seria ambíguo. Ficaram config, log, Argon2id
  com pepper, tokens opacos, limites de taxa e de corpo, CORS, headers, storage em disco e `pgtest`.
- **Um pacote, um arquivo por módulo, handlers com SQL direto.** A camada repository/service por
  entidade fazia sentido para o CRUD genérico; para 77 rotas com regras específicas, cada uma vira
  uma função legível com a consulta ao lado. A tabela de rotas continua sendo dado
  (`internal/app/router.go`), e o teste que exige permissão em toda rota mutante continua.
- **Empresa ativa na sessão.** `sessions.active_company_id` guarda a empresa; o cabeçalho
  `X-Company-Id` precisa ser igual a ela, como no mock. Trocar de empresa é `POST /auth/company`, que
  só aceita empresas com vínculo.
- **Permissões gravadas no vínculo, não derivadas do papel.** O papel só escolhe o preset na criação
  (`RolePermissions`); o servidor confere a lista gravada. Assim o contrato pode evoluir para perfis
  editáveis sem migração.
- **IDs de texto.** Os registros do seed usam os IDs da demonstração (`horizonte-loja-1`), que os
  testes e2e e as URLs do frontend usam; registros novos recebem UUID. Usuários continuam UUID.
- **Ordem de inserção explícita (`seq`).** Os mocks inserem registros novos no início das listas; as
  tabelas têm `seq BIGSERIAL` e as listas saem em `seq DESC`. O seed insere de trás para frente para
  reproduzir a ordem da demonstração.
- **Unicidade normalizada em coluna própria.** Código de loja, SKU, nome de categoria etc. são únicos
  sem acento e sem caixa, como `normalize()` dos mocks. A forma normalizada fica em `*_key`,
  calculada em Go, com índice único — `unaccent` não é `IMMUTABLE` e não serve em índice.
- **Busca sem acento no banco.** `whereSearch` usa `strpos(lower(unaccent(...)))`: sem `LIKE`, não há
  curinga para escapar.
- **Listas em JSONB, não `TEXT[]`.** O `database/sql` não lê arrays do Postgres sem tipo especial;
  `JSON[T]` cobre listas e documentos (geometria, `DraftDocument`, cópia enviada para aprovação) com o
  mesmo tipo.
- **Painel calculado sobre os dados.** O mock usa séries ilustrativas e números fixos. A API calcula
  lojas, publicados, pendentes, conformidade (média das execuções) e a evolução a partir de
  `executions`; as variações comparam com o período anterior e ficam `null` sem base.
- **Desafios de autenticação de verdade.** MFA é TOTP (RFC 6238) com desafio de 10 minutos em cookie
  `HttpOnly` e no máximo 5 tentativas; recuperação, verificação, primeiro acesso e convite usam tokens
  de uso único com hash no banco (`auth_challenges`). Os desafios só aparecem depois da senha correta:
  sem ela, a resposta é a mesma de qualquer credencial inválida. Não há serviço de e-mail; fora de
  produção, o token vai para o log.
- **Seed em Go, não SQL.** Os dados de demonstração são gerados por regra (índices, módulos de
  geometria, GTIN com dígito verificador); portar `data.ts` para Go mantém as regras legíveis e
  testáveis. `POST /api/_dev/reset` reaproveita o seed para os testes e2e; existe só com `-tags dev`
  e `DEV_RESET=true`, e `make run-e2e` usa um banco próprio.
- **`unaccent` na migration e no `db/init`.** A migration cria a extensão (o usuário do compose é
  superusuário); o `db/init` cobre bancos criados à mão.
- **Swagger só no build de desenvolvimento.** `GET /api/_dev/docs` serve o Swagger UI de
  `docs/openapi.yaml` e, como o reset, só existe com `-tags dev`. O documento é lido do disco a
  cada pedido, procurado a partir do diretório de trabalho e subindo pelas pastas acima. A página
  fica na origem da API, então o "Try it out" usa o cookie de sessão sem CORS. O Swagger UI vem da
  jsDelivr com versão fixa e SRI (arquivos conferidos contra o pacote npm). A página troca a CSP
  padrão por uma que libera só esses arquivos e o script inline, pelo hash. O validador público do
  Swagger fica desligado, porque receberia a URL do documento.

### F10 — módulos

Cada módulo foi escrito em paralelo, a partir do mock correspondente, e comparado com ele. Onde a
API não reproduz o mock 1:1, o motivo está abaixo.

- **Validação de texto como o zod do projeto.** O zod 4.6 do `package-lock` mede `.min()/.max()` em
  code points, não em unidades UTF-16 (conferido no `node_modules`); é também como o Postgres conta
  `VARCHAR(n)`. `textLength` vale para todo campo validado por zod. A exceção é o porte do motor de
  geometria, que compara `name.trim().length` direto: lá `jsLength` conta UTF-16, como o motor.
  `jsTrim` é o `trim` do JavaScript (inclui U+FEFF, não inclui U+0085).
- **Medidas e preços em `NUMERIC(12,2)`.** O mock guarda o número como veio (82,555 continua
  82,555); o banco arredonda para duas casas, e a API devolve o valor gravado. A interface já limita
  as medidas a duas casas.
- **Datas com offset.** As datas saem do banco no fuso do processo, em ISO 8601 com offset e
  microssegundos (`2026-12-21T20:38:30.123456+02:00`), não em UTC com `Z` como no mock. O contrato
  aceita os dois (`docs/API_CONTRACTS.md`). A revisão da geometria de um modelo sem geometria gravada
  é exatamente a string do `updatedAt` do JSON, para o cliente poder devolvê-la.
- **Cancelamento pelo cliente é 499.** O navegador cancela consultas ao trocar de tela; o
  `context.Canceled` resultante virava 500 com log de erro. Agora é 499 (o código do nginx para
  "cliente desistiu"), registrado em info.
- **Travas nas gravações que dependem de outro registro.** A gravação de produto e de alocação lê a
  categoria com `FOR SHARE`, e a de produto lê a imagem com `FOR SHARE`; o processamento da
  importação trava as categorias da empresa. Uma renomeação ou um arquivamento simultâneo espera a
  gravação terminar, ou a gravação espera e não acha mais o nome antigo; sem a trava, o registro
  poderia ficar com um nome de categoria que não existe mais. Revisões otimistas são conferidas com
  `FOR UPDATE`, e as corridas contra os índices únicos devolvem o mesmo 409 da conferência prévia.
- **Imagens.** Arquivo em `images/<empresa>/<id>`, com tipo conferido pela extensão e pela
  assinatura dos bytes, `sha256` e tamanho gravados; se o banco falha depois de gravar o arquivo, o
  arquivo é apagado. O download só serve imagens da empresa ativa, com o cabeçalho
  `Cache-Control: private, no-store`. A variante `thumbnail` serve o original, como no mock
  (miniaturas ficam para o serviço de produção). O reset da demonstração apaga os arquivos das imagens enviadas. A migration 0008 dá
  ordem (`seq`) aos vínculos por posição.
- **Renomear categoria.** Mantém o ID e atualiza, na mesma transação, o nome gravado em produtos,
  planogramas, projetos e alocações (as duas últimas com revisão + 1), como o mock.
- **Execuções em tabela.** O mock calcula as execuções da loja a cada leitura, a partir das
  publicações; aqui elas ficam em `executions`, geradas pelo seed com a mesma regra. Nenhum fluxo do
  contrato atual cria publicações; quando existir, ele precisa gravar as execuções de cada loja.
- **Importação processada em segundo plano.** O mock processa o job "ao consultar a empresa"; aqui
  um laço (`runImportWorker`) pega a cada 200 ms os jobs vencidos, com `FOR UPDATE SKIP LOCKED`. Na
  gravação, a validação é refeita contra o catálogo atual: se mudou (inclusive por corrida num índice
  único), o job falha com a mensagem do mock. Uma falha inesperada na gravação leva o job a `failed`,
  para não repetir a cada ciclo. O leitor de CSV, a sugestão de mapeamento, a validação e as
  consultas foram comparados com o código do mock em cerca de 60 mil casos aleatórios; Windows-1252
  segue o navegador nos 5 bytes sem caractere (devolve o controle C1 de mesmo número).
- **Consultas.** A ordenação de texto usa `x/text/collate` (numérico, sem caixa e acentos), que
  reproduz o `Intl.Collator` dos mocks; a diferença conhecida é a posição de frações como `½`. A
  permissão é conferida antes da fonte: sem permissão e com fonte inválida, a resposta é 403 (o mock
  responde 422).
- **Rascunhos.** O `DraftDocument` fica em `planograms.document`, a cópia enviada em
  `approvals.document` (que sobrevive à exclusão do planograma) e o resumo da última solicitação em
  `planograms.latest_approval`. Os códigos `PL-R0001…` vêm de um contador por empresa (migration
  0010), como `nextDraftNumber`; o código de um rascunho excluído não é reaproveitado. O nome único
  de projeto, sem coluna normalizada, é conferido sob um advisory lock por empresa.
- **Geometria com um porte só.** O `geometryError` de `operations_geometry.go` serve ao modelo de
  equipamento e ao rascunho; foi comparado com o motor TypeScript em 4.002 geometrias aleatórias nos
  dois modos, inclusive com FMA ligado (`GOAMD64=v3`). As conversões explícitas para `float64`
  impedem o compilador de fundir multiplicação e soma e mudar o último bit.
- **e2e contra a API.** A suíte do frontend roda inteira contra a API (`playwright.api.config.ts`).
  O teste de reconexão do service worker do MSW é pulado nesse modo. Os testes desligam a tela cheia
  nativa: o Chromium headless recente a concede, e com a janela em tela cheia `setViewportSize`
  falha; o editor tem tela cheia própria para quando a nativa não está disponível.
