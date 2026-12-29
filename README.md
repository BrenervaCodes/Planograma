# Gondora

Frontend para criar e aprovar planogramas de varejo. O menu reúne Planogramas, Aprovações, Lojas, Importação de produtos e Perfis e permissões. O editor permite montar uma estrutura própria ou copiar um planograma de outra loja. [Escopo atual](docs/ROADMAP.md).

## GitHub e VS Code

O repositório é [BrenervaCodes/Planograma](https://github.com/BrenervaCodes/Planograma). O frontend React e TypeScript ocupa a raiz, com `backend/`, `docs/superpowers/plans/` e `.github/workflows/` preservados da migração anterior. O histórico anterior continua disponível no Git.

Abra a raiz no VS Code com `code .`. O painel **Controle do Código-Fonte** usa o Git da máquina e o remoto `origin`; a branch local `main` acompanha `origin/main`. A configuração do workspace habilita a detecção do repositório sem fixar o caminho do Git de outro computador. As extensões oficiais do GitHub estão nas recomendações do workspace.

O único remoto desta cópia local é `origin`, no repositório `Planograma`. A branch `homologacao` foi criada a partir da `main` atual e acompanha `origin/homologacao`. Use `git switch main` e `git switch homologacao` para alternar entre elas no terminal, ou selecione a branch pela barra de status do VS Code.

O backend Go em `backend/` implementa o contrato deste frontend, com persistência no Postgres. O workflow existente continua com acionamento manual.

## Executar

### Windows com ambiente portátil já preparado

Na raiz do projeto rode `npm run dev`. O comando compila a API, inicia ou reutiliza o PostgreSQL local na porta 55491, aplica migrações pendentes e aguarda a API na porta 18091. Abra [Gondora](http://127.0.0.1:4192/login), clique em **Preencher acesso de demonstração** e depois em **Entrar**. O login usa a API. Cadastro e recuperação de senha permanecem simulações locais.

Use Ctrl+C para encerrar o frontend e a API. O PostgreSQL permanece disponível e os dados são preservados. Para parar também o banco quando estiver ocioso, use `tmp\local-api\pgsql\bin\pg_ctl.exe -D tmp\local-api\data -m smart stop` na raiz. Não apague `tmp/local-api`. Essa pasta local contém o banco, fotos, ferramentas e chaves protegidas pela conta Windows. Ela fica fora do Git. Em outro computador siga a instalação manual abaixo.

### Outras formas de executar

- **Com a API:** frontend, API Go e Postgres rodando na sua máquina. Os dados ficam gravados no banco. É o modo da integração.
- **Só o frontend, com mocks:** não precisa de Go nem de Docker. Os dados são simulados no navegador e voltam ao início a cada carga da página.

### Pré-requisitos

| Ferramenta     | Versão                                    | Usada em      |
| -------------- | ----------------------------------------- | ------------- |
| Git            | recente                                   | os dois modos |
| Node.js        | 22.12 ou mais recente                     | os dois modos |
| Go             | 1.26 ou mais recente                      | só com a API  |
| Docker         | com Compose v2 (comando `docker compose`) | só com a API  |
| make e openssl | os do sistema                             | só com a API  |

Com o nvm, rode `nvm install` na raiz do repositório na primeira vez e `nvm use` nos terminais seguintes: os dois leem o `.nvmrc`, que pede o Node 22. No Windows, use o WSL 2: o `Makefile` do backend usa bash.

### Com a API

1. Clone o repositório e entre na branch da integração:

   ```sh
   git clone https://github.com/BrenervaCodes/Planograma.git
   cd Planograma
   git switch homologacao
   ```

2. Prepare e suba o backend. Os comandos rodam dentro de `backend/`:

   ```sh
   cd backend
   make gen-secrets   # cria backend/.env com segredos novos
   make tools         # instala o goose e as ferramentas de verificação; a primeira vez demora alguns minutos
   make up            # sobe o Postgres no Docker e espera ele ficar pronto
   make migrate       # cria as tabelas
   make db-seed       # carrega as contas, lojas, produtos e planogramas de demonstração
   make run           # API em http://127.0.0.1:8080; deixe este terminal aberto
   ```

   Se a porta 5432 já estiver em uso na sua máquina, troque `DB_PORT` no `backend/.env` (por exemplo, `DB_PORT=5442`) antes do `make up`.

3. Em outro terminal, na raiz do repositório, prepare e suba o frontend:

   ```sh
   npm ci
   cp .env.example .env.local
   ```

   No `.env.local`, troque `VITE_ENABLE_MOCKS=true` por `VITE_ENABLE_MOCKS=false`. Depois rode:

   ```sh
   npm run dev:web
   ```

4. Abra <http://localhost:5173> e entre com uma das [contas de demonstração](#contas-de-demonstração). Se o menu lateral mostrar o selo **Ambiente de demonstração**, o frontend ainda está com os mocks: confira o `.env.local`.

O Vite repassa `/api` para a API, então os dois ficam na mesma origem e o cookie de sessão funciona sem configuração extra. Os dados ficam no banco: recarregar a página não apaga nada. Detalhes do backend em [backend/README.md](backend/README.md).

O Swagger da API fica em <http://127.0.0.1:8080/api/_dev/docs>. No **Try it out**, faça `POST /auth/login` antes das outras chamadas e informe `X-Company-Id` (`horizonte` para a Mariana).

#### No dia a dia

- Rode `make run` em um terminal dentro de `backend/` e `npm run dev:web` em outro na raiz.
- Depois de reiniciar o computador, rode `make up` antes: o Postgres não volta sozinho.
- Depois de um `git pull`, rode `make migrate` se vieram migrations novas e `npm ci` se o `package-lock.json` mudou.
- `make db-reset` apaga o banco e recria a demonstração do zero.

#### Problemas comuns

| Sintoma                                                      | O que fazer                                                                                                                   |
| ------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| `make up` falha com `port is already allocated`              | Outro programa usa a porta do Postgres. Troque `DB_PORT` no `backend/.env`.                                                   |
| `make run` falha com `address already in use`                | Já existe outra API na porta 8080. Pare a outra ou troque `HTTP_PORT` no `backend/.env` e `API_PROXY_TARGET` no `.env.local`. |
| `make migrate` ou `make run` não conseguem conectar no banco | O Postgres não está rodando: `make up`.                                                                                       |
| O login falha e o terminal do Vite mostra `http proxy error` | A API não está rodando: `make run` em `backend/`.                                                                             |
| Os dados voltam ao início quando a página recarrega          | O frontend está com os mocks: confira `VITE_ENABLE_MOCKS=false` no `.env.local`.                                              |

### Só o frontend, com mocks

```sh
npm ci
npm run dev:mock
```

Abra o endereço local exibido no terminal, normalmente `http://localhost:5173`. A Gondora começa pela tela de login. Em desenvolvimento com mocks, qualquer informação nos blocos de e-mail e senha permite entrar, inclusive campos vazios. Os valores não são enviados nem salvos; o acesso cria uma sessão fictícia de gestora na Rede Horizonte. O seletor de empresa alterna para o Mercado Aurora, cujo contexto possui outro conjunto de permissões.

**Criar cadastro** apresenta nome, empresa, e-mail, senha e confirmação de senha. Todos são obrigatórios: a interface recusa campos vazios ou só com espaços, confere o formato do e-mail e exige senhas iguais. Após validar, o cadastro volta ao login com uma confirmação de sucesso e os campos de entrada limpos. Essa etapa é local: os valores não são enviados nem salvos, e nenhuma conta, empresa ou sessão é criada. Clique em **Entrar** no login para abrir a demonstração.

**Esqueci minha senha** exige um e-mail preenchido e com formato válido. Após validar, limpa o endereço e mostra uma confirmação de sucesso demonstrativo, informando que nenhum e-mail foi enviado. Não há requisição, armazenamento do endereço ou criação de sessão. A confirmação oferece **Testar redefinição** e **Voltar ao login**.

**Testar redefinição** abre `/autenticacao/redefinir-senha` com nova senha e confirmação, ambas obrigatórias e com controles independentes de visibilidade. A interface recusa valores vazios ou só com espaços e exige senhas exatamente iguais. Após validar, limpa os campos e volta ao login com uma confirmação de sucesso demonstrativo. Nenhuma senha é alterada, enviada ou salva, e nenhuma sessão é aberta. Para iniciar diretamente no workspace durante a manutenção, use `VITE_DEMO_AUTO_START=true`. O padrão é começar pelo login.

Os mocks operam em memória e reiniciam com uma nova carga da aplicação. Use `VITE_ENABLE_MOCKS=false` em desenvolvimento para apontar para uma API real. Defina `VITE_API_BASE_URL` conforme `.env.example`. O build de produção exclui o worker e os fixtures e depende da API configurada.

### Contas de demonstração

A senha das contas da API local é `Prateleira123!`. No modo de mocks, o login livre abre a conta de Mariana.

| E-mail                               | Perfil                                                                                  |
| ------------------------------------ | --------------------------------------------------------------------------------------- |
| `mariana@demo.prateleira.test`       | Gestora na Rede Horizonte, com todas as permissões, e operadora no Mercado Aurora       |
| `lucas@demo.prateleira.test`         | Operador no Mercado Aurora                                                              |
| `planogramador@demo.prateleira.test` | Planogramador na Rede Horizonte: cria, edita e envia planogramas para aprovação         |
| `aprovador@demo.prateleira.test`     | Aprovadora na Rede Horizonte: decide as solicitações de aprovação                       |
| `bloqueada@demo.prateleira.test`     | Conta bloqueada: o login é recusado                                                     |
| `mfa@demo.prateleira.test`           | Pede um código MFA: `123456` com os mocks; com a API, o código atual sai de `make totp` |
| `verificar@demo.prateleira.test`     | Pede a verificação do e-mail; o token de demonstração é `demonstracao`                  |

## Roteiro pela plataforma

Na Rede Horizonte, abra **Importação de produtos → Nova importação** para carregar o catálogo. [Guia de importação](docs/IMPORT_FLOW.md).

Para testar a edição, abra **Planogramas**, selecione **Horizonte Paulista** e clique em **Cafés – Rascunho de demonstração**. O detalhe permite editar, duplicar ou excluir. Em **Novo planograma**, selecione **Novo modelo** para começar com uma gôndola de 1,30 m e cinco prateleiras. Na categoria **Refrigerantes**, escolha **Horizonte Vila Madalena** como loja de referência para copiar a disposição de demonstração.

O editor usa os mesmos controles na tela normal e em **Tela cheia**. O catálogo fica à esquerda em telas largas e abre pelo botão **Produtos** em telas estreitas. Selecione um item do desenho e use **Propriedades** para abrir suas medidas e ações. **Modo foco** recolhe os painéis e **Ajustar à tela** reenquadra as gôndolas.

Sobre a vista frontal, use a rodinha do mouse para aproximar ou afastar o ponto sob o cursor. Clique e arraste uma área vazia do desenho para navegar na horizontal e na vertical. Esses gestos também funcionam em tela cheia.

Arraste a alça de uma gôndola para mudar a ordem. Arraste um produto do catálogo ou de outra prateleira para antes, entre ou depois dos itens do destino. Na mesma prateleira, arraste uma exposição para mudar sua ordem. A prévia mostra os vizinhos abrindo espaço e a origem fechando o vão quando há transferência. Soltar confirma a disposição. **Adicionar gôndola** amplia o desenho na escala escolhida e **Duplicar gôndola** copia as medidas e prateleiras. No desenho, use **↑/↓** para mover a prateleira, **Delete** para excluir e **Ctrl+C / Ctrl+V** para copiar uma exposição ou os produtos de uma prateleira. Use **⌘** no Mac.

Ao remover uma exposição ou transferi-la para outra prateleira, os produtos à direita deslizam para fechar o espaço na prateleira de origem. **Desfazer** e **Refazer** recuperam a disposição completa dessa operação.

Use **Ctrl+clique** para incluir ou retirar produtos da seleção e arraste um dos selecionados para levar o grupo à outra prateleira. O grupo segue a ordem visual do planograma, com espaço aberto no destino e vãos fechados na origem. **Limpar seleção** desfaz a seleção. Use **⌘+clique** no Mac.

Clique no primeiro produto e use **Shift+clique** no último para selecionar todo o intervalo visual. Repetir Shift+clique amplia ou reduz o intervalo a partir do primeiro clique. **Ctrl+Shift+clique** acrescenta o intervalo à seleção existente. Os grupos podem ser arrastados, copiados, recortados ou excluídos.

Com **um ou vários produtos selecionados**, digite um número de **1 a 9** para definir exatamente esse total de frentes em cada um. Os produtos mantêm suas prateleiras e sua ordem, e os vizinhos abrem ou fecham espaço automaticamente. Se alguma prateleira não comportar a nova disposição, o grupo inteiro permanece como estava. Uma única ação de desfazer recupera todas as frentes e posições anteriores. Os atalhos funcionam em tela cheia e respeitam a digitação dentro dos campos de formulário.

Use **→** para acrescentar uma frente a cada produto selecionado e **←** para retirar uma, com mínimo de uma frente. O ajuste parte da quantidade atual de cada produto e reorganiza os espaços nas prateleiras. Funciona também em grupos e em tela cheia. Com o produto focado, **Shift+← / Shift+→** mantém o deslocamento horizontal de 10 mm.

Com vários produtos selecionados, **Ctrl+C** copia o grupo em ordem visual. Clique em uma prateleira e use **Ctrl+V** para inserir o grupo no início; selecione um produto do destino para inserir antes dele. Os vizinhos abrem espaço e os originais permanecem na origem. A colagem mantém frentes, orientação, fileiras e pilhas e pode ser desfeita de uma vez. Se faltar espaço, o grupo inteiro é recusado. Funciona também em tela cheia e com **⌘+C / ⌘+V** no Mac.

Use **Delete** para excluir todos os produtos selecionados de uma vez. Os restantes fecham os vãos em cada prateleira afetada, mantendo sua ordem. **Desfazer** recupera o grupo e as posições anteriores em uma única ação. O atalho funciona em tela normal e em tela cheia; dentro de campos de formulário, Delete continua editando o campo.

Use **Ctrl+X** para preparar o recorte dos produtos selecionados, marcados com contorno tracejado. Clique na prateleira de destino ou no produto que ficará depois do grupo e use **Ctrl+V**. A colagem move os mesmos produtos na ordem visual, fecha os vãos nas origens e abre espaço no destino. Até uma colagem válida, os produtos permanecem na origem. **Esc** ou **Cancelar recorte** cancela a marcação. O recorte é concluído uma única vez e participa de desfazer/refazer como uma operação. Use **⌘+X / ⌘+V** no Mac; os atalhos também funcionam em tela cheia.

Para mostrar fotos, envie um PNG, JPEG ou WebP em **Biblioteca de imagens → Enviar imagem**. Na imagem enviada, escolha **Vincular a produto**, busque o SKU ou GTIN e confirme a posição **Frontal**. O vínculo aparece no catálogo, na prateleira e nas novas exportações em PDF. Os produtos importados por CSV recebem as fotos pelo mesmo vínculo.

Adicione produtos e salve. Para testar a revisão, envie para aprovação e abra **Aprovações → Pendentes**. Use **Concluídas** para consultar as decisões. A entrada demonstrativa usa o perfil de gestora; os demais perfis seguem cobertos pelos testes dos serviços simulados.

No editor, use **Exportar PDF** para baixar a vista frontal em A4 com as gôndolas, prateleiras e fotos. A lista de montagem vem após o desenho e traz o nome, o SKU e o total de frentes por gôndola e prateleira. Em layouts largos, as páginas dividem o desenho entre gôndolas. O cabeçalho identifica a loja, o planograma e a revisão. Alterações locais aparecem identificadas quando o rascunho ainda tem mudanças pendentes.

## Verificar

```sh
npm run lint
npm run typecheck
npm test
npx playwright install chromium
npm run test:e2e
npm run build
```

Os mesmos testes e2e rodam contra a API real com `npx playwright test -c playwright.api.config.ts`, que sobe a API em um banco próprio e recria a demonstração antes de cada teste. Os testes Go ficam em `make -C backend test test-int`.

O Playwright aceita `PLAYWRIGHT_EXECUTABLE_PATH` para usar um navegador Chromium compatível já instalado. Em hospedagem, sirva `dist/` com fallback de navegação para `index.html` e preserve o encaminhamento de `/api` para o serviço acordado.

O projeto `entrada` do Playwright confere o início pelo login na porta 4183. A regressão `workspace` usa uma sessão fictícia inicial explícita na porta 4182, para preservar os cenários operacionais existentes.

- [Progresso e pendências](docs/PROGRESS.md)
- [Arquitetura frontend](docs/FRONTEND_ARCHITECTURE.md)
- [Contratos e integração](docs/API_CONTRACTS.md)
- [Requisitos do backend](docs/BACKEND_REQUIREMENTS.md)
