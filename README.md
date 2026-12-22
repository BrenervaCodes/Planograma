# Prateleira

Frontend para criar e aprovar planogramas de varejo. O menu reúne Planogramas, Aprovações, Lojas, Importação de produtos e Perfis e permissões. O editor permite montar uma estrutura própria ou copiar um planograma de outra loja. [Escopo atual](docs/ROADMAP.md).

## GitHub e VS Code

O repositório é [BrenervaCodes/Planograma](https://github.com/BrenervaCodes/Planograma). O frontend React e TypeScript ocupa a raiz, com `backend/`, `docs/superpowers/plans/` e `.github/workflows/` preservados da migração anterior. O histórico anterior continua disponível no Git.

Abra a raiz no VS Code com `code .`. O painel **Controle do Código-Fonte** usa o Git da máquina e o remoto `origin`; a branch local `main` acompanha `origin/main`. A configuração do workspace habilita a detecção do repositório sem fixar o caminho do Git de outro computador. As extensões oficiais do GitHub estão nas recomendações do workspace.

O único remoto desta cópia local é `origin`, no repositório `Planograma`. A branch `homologacao` foi criada a partir da `main` atual e acompanha `origin/homologacao`. Use `git switch main` e `git switch homologacao` para alternar entre elas no terminal, ou selecione a branch pela barra de status do VS Code.

O backend Go em `backend/` implementa o contrato deste frontend, com persistência no Postgres e os mesmos dados de demonstração dos mocks. Por padrão, o desenvolvimento usa os mocks descritos abaixo; para usar a API real, veja [Executar com a API](#executar-com-a-api). O workflow existente continua com acionamento manual.

## Executar

Requer Node.js 22.12 ou mais recente.

```sh
npm ci
npm run dev
```

Abra o endereço local exibido no terminal, normalmente `http://localhost:5173`. A Rede Horizonte abre em uma sessão de demonstração em desenvolvimento. O seletor de empresa alterna para o Mercado Aurora, cujo contexto possui outro conjunto de permissões. Para começar pelo login, defina `VITE_DEMO_AUTO_START=false` em `.env.local`.

| Perfil        | E-mail fictício                      | Senha fictícia   |
| ------------- | ------------------------------------ | ---------------- |
| Gestora       | `mariana@demo.prateleira.test`       | `Prateleira123!` |
| Operador      | `lucas@demo.prateleira.test`         | `Prateleira123!` |
| Planogramador | `planogramador@demo.prateleira.test` | `Prateleira123!` |
| Aprovadora    | `aprovador@demo.prateleira.test`     | `Prateleira123!` |

Os mocks operam em memória e reiniciam com uma nova carga da aplicação. Use `VITE_ENABLE_MOCKS=false` em desenvolvimento para apontar para uma API real. Defina `VITE_API_BASE_URL` conforme `.env.example`. O build de produção exclui o worker e os fixtures e depende da API configurada.

### Executar com a API

Requer Go 1.26+ e Docker. Na primeira vez:

```sh
cd backend
make gen-secrets   # .env com segredos; ajuste DB_PORT se a 5432 estiver ocupada
make tools         # goose e ferramentas de verificação
make up migrate db-seed
make run           # API em http://127.0.0.1:8080
```

Em outro terminal, na raiz, crie `.env.local` com `VITE_ENABLE_MOCKS=false` e rode `npm run dev`. O Vite repassa `/api` para a API, e o login usa as mesmas contas da tabela acima. Os dados ficam no banco: recarregar a página não apaga nada. Para recriar a demonstração, use `make -C backend db-reset`. Detalhes em [backend/README.md](backend/README.md).

Com `make run`, o Swagger da API fica em <http://127.0.0.1:8080/api/_dev/docs>. No **Try it out**, faça `POST /auth/login` antes das outras chamadas e informe `X-Company-Id` (`horizonte` para a Mariana).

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

Adicione produtos e salve. Para testar a revisão, envie para aprovação e abra **Aprovações → Pendentes**. Use **Concluídas** para consultar as decisões. As contas de planogramador e de aprovadora podem alternar login na mesma aba de demonstração.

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

- [Progresso e pendências](docs/PROGRESS.md)
- [Arquitetura frontend](docs/FRONTEND_ARCHITECTURE.md)
- [Contratos e integração](docs/API_CONTRACTS.md)
- [Requisitos do backend](docs/BACKEND_REQUIREMENTS.md)
