# Progresso

## Gondora integrada no Windows

- A homologação incorpora a API da main. O comando `npm run dev` na raiz inicia o PostgreSQL portátil, a API e o Vite em `http://127.0.0.1:4192`. Requer os arquivos e as chaves locais da conta Windows. A instalação manual e o modo com mocks estão descritos no README.
- Verificados início com banco parado, login da conta de demonstração na API, catálogo, inclusão de produto, ajuste de frentes e largura de 390 px. A carga local possui 129 produtos sem fotos.
- Passaram lint, TypeScript, build e 65 testes unitários. Dos 48 cenários Playwright com mocks, 46 passaram na primeira execução e os dois de arraste passaram na repetição após a recarga do Vite. A verificação integrada usou o banco local sem salvar o rascunho.

## Catálogo e ajustes de frentes no editor

- O catálogo mantém as setas e a página atual centralizadas, sem a contagem de registros. As demais listas permanecem iguais.
- As setas e as teclas de 1 a 9 ajustam frentes sem confirmação visual de sucesso. O editor continua avisando quando falta espaço na prateleira.
- Passaram lint, TypeScript, build, 65 testes unitários e 3 cenários de frentes no navegador, com verificação em 1440 e 390 px.

## Integração com a API Go

- Na branch `integracao-backend`, o backend em `backend/` implementa os endpoints usados pelo frontend, com persistência no Postgres, sessão por cookie, permissões por empresa e os mesmos dados de demonstração dos mocks. Os módulos reproduzem os handlers MSW, inclusive códigos e mensagens de erro. Detalhes em [backend/README.md](../backend/README.md) e [backend/DECISIONS.md](../backend/DECISIONS.md).
- Com `VITE_ENABLE_MOCKS=false` em `.env.local`, o Vite repassa `/api` para a API (`API_PROXY_TARGET`, padrão `http://127.0.0.1:8080`). Essa configuração manual se aplica ao comando `npm run dev:web`.
- Com `make run`, o Swagger UI da API fica em `http://127.0.0.1:8080/api/_dev/docs`, só no build de desenvolvimento. O `docs/openapi.yaml` descreve 58 das 73 rotas implementadas; as que faltam (painel, workspace, notificações, publicações, cadastro de produtos, sortimento, execuções e indicadores da loja, logout e ações de conta) estão em `API_ENDPOINTS.md`. Um teste em navegador entrou pelo "Try it out" e listou as lojas, direto na API e pelo proxy do Vite, sem violações de CSP.
- Testes Go unitários e de integração (com `-race`) e `golangci-lint` nos builds padrão, `dev` e `integration` passaram. ESLint, TypeScript, 59 testes Vitest e build de produção passaram; os 65 arquivos JavaScript do build não contêm o worker do MSW nem a senha, os e-mails ou os IDs da demonstração.
- Playwright: os 42 cenários passaram com os mocks. Contra a API real (`playwright.api.config.ts`), 41 passaram e 1 foi pulado: a reconexão do service worker do MSW, que não existe nesse modo.
- Em aberto: envio de e-mail (fora de produção, os tokens de recuperação e verificação vão para o log da API), criação de publicações (as execuções vêm do seed), miniaturas de imagem, gestão de usuários e perfis editáveis (sem endpoints no contrato) e a CI, que segue com acionamento manual.

## Demonstrações públicas temporárias

- `homologacao`: porta 5173, em `https://tp3h9nb1-5173.brs.devtunnels.ms/`. `main`: porta 5174, em `https://tp3h9nb1-5174.brs.devtunnels.ms/`. As duas portas estão públicas no VS Code, por autorização do usuário.
- As prévias usam cópias do frontend da revisão `fa2ea4b`, em `tmp/public-previews/homologacao` e `tmp/public-previews/main`. A origem da `main` é o worktree `tmp/previews/main`; o workspace principal continua em `homologacao`. Novos commits não atualizam as cópias automaticamente: o auxiliar local `tmp/preview-server.mjs` precisa ser reiniciado para copiar o estado atual da branch correspondente.
- Cada cópia contém apenas `src/`, `mocks-public/`, `index.html`, `package.json` e `vite.config.ts`. A lista de acesso ao sistema de arquivos fica restrita à cópia e às dependências; backend, documentação, configurações do Git, ambientes e backups foram verificados como inacessíveis pelo servidor. Os dados são fictícios e voláteis, com os mocks habilitados somente nessa execução de desenvolvimento.
- Os dois endereços responderam HTTP 200 sem autenticação. O primeiro acesso em navegador novo exibe o aviso padrão do Dev Tunnels, com a ação **Continuar**. Os testes da aplicação nas duas portas locais carregaram Planogramas e a loja demonstrativa, sem erros JavaScript e com largura de 390 px. ESLint passou ignorando `tmp/` e `.vite/`, que contêm os artefatos locais. O código da aplicação permanece igual à revisão anteriormente validada.
- Os servidores executam em segundo plano. Os logs e PIDs ficam em `tmp/preview-homologacao.*` e `tmp/preview-main.*`. O acesso externo depende do computador, dos processos e do encaminhamento do VS Code ativos. Para encerrar o acesso externo, use **Stop Forwarding Port** nas portas 5173 e 5174. Os arquivos auxiliares e as cópias de demonstração ficam fora do Git.

## Conexão com GitHub e VS Code

- O único remoto é `origin`, em `https://github.com/BrenervaCodes/Planograma.git`; `main` acompanha `origin/main` e `homologacao` acompanha `origin/homologacao`. A conexão com o repositório anterior foi removida.
- Frontend anterior substituído pela versão React e TypeScript do workspace. `backend/`, `docs/superpowers/plans/` e `.github/workflows/` preservados a partir da revisão `b91f3a7d461a8db3103db97d26c6d4d2d36b8572`.
- VS Code configurado para detectar o Git instalado e o repositório. Extensões oficiais do GitHub recomendadas no workspace. O workflow preservado continua com execução manual.
- A integração real com o backend preservado permanece pendente. Esta entrega não altera contratos nem o comportamento da aplicação.
- ESLint, TypeScript, 59 testes Vitest e build de produção passaram. Os 65 arquivos JavaScript distribuídos não contêm os marcadores de fixtures conferidos. O Node 26 emitiu avisos sobre `localStorage` nos testes e o Rollup emitiu avisos de comentários de dependências; os comandos terminaram com sucesso.
- Os 42 cenários Playwright passaram, incluindo as verificações de largura em 390 × 844. A captura do editor revisada mostra os controles contidos na largura da página e foco visível. A execução precisou ocorrer fora do isolamento para iniciar o servidor local e o navegador.
- O VS Code reconheceu o workspace, a branch `main`, `origin/main` e o histórico no painel de código-fonte. A cópia de segurança do histórico anterior foi validada com `git bundle verify`.
- Os ajustes de repositório alteram somente o destino Git, as branches e a documentação. O código da aplicação e as três pastas preservadas continuam iguais ao commit validado `44eaeff`. A `homologacao` foi recriada a partir da `main` atual; o histórico da antiga branch está preservado na cópia validada `tmp/antes-de-remover-remoto-antigo.bundle`.

## Escopo atual

O produto passa a se chamar **Gondora**. Sem uma sessão, o aplicativo abre no login. Em demonstração, qualquer informação nos blocos de e-mail e senha permite entrar sem transmitir ou salvar os valores. Após a entrada, o aplicativo abre em **Planogramas** e o menu principal oferece **Planogramas, Aprovações, Lojas, Importação de produtos e Perfis e permissões**. A loja selecionada em Planogramas define onde listar e salvar. O cadastro usa nome, categoria dos produtos e uma origem.

- **Acesso demonstrativo.** Login com e-mail, senha, mostrar/ocultar senha, Esqueci minha senha e Criar cadastro. O cadastro apresenta nome, empresa, e-mail, senha e confirmação de senha, com controles independentes para mostrar as senhas. Os cinco campos são obrigatórios na interface: campos vazios ou só com espaços, e-mail inválido e senhas diferentes impedem a conclusão e mostram mensagens junto aos campos. A confirmação é revalidada ao mudar a senha. Concluir o cadastro limpa o formulário e volta ao login com uma confirmação de sucesso, sem requisição ou criação de sessão, conta ou empresa. A recuperação exige e-mail preenchido e com formato válido; após validar, limpa o endereço e exibe uma confirmação de sucesso demonstrativo com foco na mensagem. Não há envio de e-mail, requisição, armazenamento do endereço ou mudança de sessão. Os valores não são enviados nem salvos. Somente clicar em Entrar no login abre a demonstração. O login livre continua nos mocks de desenvolvimento. `VITE_DEMO_AUTO_START=true` permite iniciar direto no workspace para manutenção.
- **Redefinição demonstrativa.** A confirmação da recuperação oferece Testar redefinição. A tela também pode ser aberta diretamente e apresenta nova senha e confirmação, com visibilidade independente. Ambas são obrigatórias, recusam valores só com espaços e precisam ser exatamente iguais. Mudar a nova senha revalida a confirmação. Após validar, os campos são limpos e o usuário volta ao login com uma confirmação de sucesso demonstrativo. Nenhuma senha é alterada, enviada ou salva, e nenhuma sessão é aberta.

Os atalhos **Modelos de equipamento** foram retirados de Lojas e de sua aba de equipamentos. O serviço não integra a oferta atual do SaaS. Os endereços anteriores conservam os dados e fluxos existentes.

- **Novo modelo.** O editor abre com uma gôndola de 1,30 m e cinco prateleiras prontas para receber produtos. A área cresce com rolagem horizontal, na escala do zoom selecionado. Excluir uma gôndola fecha o vão. As medidas e ações de gôndolas e prateleiras ficam no painel lateral.
- **Montagem.** O arraste do catálogo e a transferência pelo desenho inserem antes, entre ou depois dos produtos existentes com prévia dos vizinhos abrindo espaço. A transferência também fecha o vão na origem e preserva os dados da exposição. O botão de adicionar usa o primeiro espaço válido da esquerda. Setas movem a prateleira selecionada, Delete exclui e Ctrl+C/Ctrl+V copiam um produto ou a disposição de uma prateleira. A colagem mantém as posições relativas e passa pela validação de espaço.
- **Fechamento de espaços.** Remover uma exposição ou transferi-la pelo desenho ou por Propriedades faz os produtos à direita fecharem o espaço na origem, em ordem horizontal. Desfazer e refazer recuperam o conjunto completo da operação. O deslocamento animado respeita a preferência por movimento reduzido.
- **Ordem dos produtos.** Arrastar uma exposição na mesma prateleira permite inseri-la entre os vizinhos. A prévia abre espaço para a nova ordem e soltar confirma o conjunto. A operação funciona em tela normal e em tela cheia, com desfazer, refazer e gravação.
- **Seleção de grupo.** Ctrl+clique ou Cmd+clique alterna produtos na seleção. Arrastar um selecionado transfere o grupo em ordem visual, abrindo espaço no destino e fechando os vãos nas origens. O conjunto é confirmado e validado como uma operação do histórico, inclusive em tela cheia.
- **Seleção por intervalo.** Shift+clique seleciona do primeiro ao último produto na ordem visual. Repetir o gesto amplia ou reduz o intervalo mantendo a âncora. Ctrl+Shift+clique acrescenta um intervalo à seleção, que segue disponível para as ações em grupo.
- **Frentes pelo teclado.** Com um ou vários produtos selecionados, as teclas de 1 a 9 definem o mesmo total de frentes em cada um. As setas → e ← acrescentam ou retiram uma frente de cada produto, respeitando o mínimo de uma. Os produtos mantêm suas prateleiras e sua ordem, com os vizinhos abrindo ou fechando espaço. O documento completo é validado e confirmado como uma única etapa de desfazer/refazer, inclusive em tela cheia. A falta de espaço em qualquer prateleira recusa a alteração inteira. Shift+seta no produto focado mantém o deslocamento horizontal de 10 mm.
- **Cópia de grupo.** Ctrl+C copia os produtos selecionados em ordem visual. Ctrl+V insere o grupo no início da prateleira escolhida ou antes do produto selecionado, abrindo espaço entre os vizinhos. A colagem preserva as origens, gera novos IDs e conserva frentes, orientação, fileiras e pilhas. Funciona em tela cheia e participa de desfazer e refazer como uma operação.
- **Exclusão de grupo.** Delete remove todos os produtos selecionados em uma ação, inclusive em prateleiras e gôndolas diferentes. Os restantes fecham os vãos mantendo a ordem. A exclusão funciona em tela normal e em tela cheia, com desfazer e refazer do conjunto completo. Campos de formulário conservam o comportamento de edição do Delete.
- **Recorte de grupo.** Ctrl+X marca os produtos selecionados para recorte, em ordem visual. Ctrl+V confirma a transferência dos mesmos IDs, fecha os vãos nas origens e abre espaço no destino. Os produtos permanecem na origem até uma colagem válida. Esc ou Cancelar recorte cancela a marcação; uma colagem válida consome o recorte. A operação funciona em tela normal e em tela cheia, com desfazer/refazer do movimento inteiro.
- **Navegação no desenho.** A rodinha ajusta o zoom sob o cursor e o arraste de uma área vazia desloca a vista nos dois eixos. Os gestos ficam disponíveis também em tela cheia.
- **Fotos.** A lista compacta mostra o nome e a miniatura do cadastro. O campo Pesquisar produtos filtra o catálogo. A vista frontal prioriza a foto dessa posição e repete a miniatura de acordo com as frentes e pilhas da exposição. Produtos sem foto continuam identificáveis pelo SKU na prateleira.
- **Exportação.** O editor baixa um PDF com a vista frontal em A4, a identificação da loja e a revisão. A lista de montagem traz o nome, o SKU e o total de frentes por produto em cada prateleira. As páginas mantêm a escala do desenho e dividem os layouts largos entre gôndolas inteiras. O arquivo registra alterações locais quando há mudanças pendentes.
- **Planogramas existentes.** O detalhe da loja dá acesso às ações do documento salvo conforme a permissão e o status. Um rascunho abre diretamente para edição. Um aprovado pode voltar a rascunho em nova versão com o histórico de aprovação disponível. Duplicar cria um rascunho independente na mesma loja. Excluir pede confirmação e retorna à lista da loja.
- **Layout do editor.** Tela normal e tela cheia compartilham a vista ampla com catálogo compacto, propriedades sobrepostas, modo foco e ajuste à tela. As gôndolas ficam centralizadas quando cabem na área disponível. Em telas estreitas, o catálogo abre pelo botão **Produtos**. As verificações de encaixe ocorrem durante a edição e a gravação.
- **Referência.** O cadastro permite selecionar uma loja e um planograma da categoria com estrutura salva. O novo rascunho recebe uma cópia independente da disposição, associada à loja de destino.
- **Categorias.** A seleção vem dos produtos ativos do catálogo. A importação pode cadastrar novas categorias do CSV quando autorizada, junto às linhas válidas.
- **Aprovações.** O editor envia a revisão salva para a fila de pendentes. Uma pessoa com permissão de aprovação pode consultar a disposição enviada, aprovar ou devolver com motivo. Concluídas registra as decisões. O editor reabre para ajustes após a devolução.
- **Perfis.** A página exibe os acessos do perfil autenticado. A demonstração oferece contas separadas de planogramador e aprovadora na Rede Horizonte.

## Entregue

- Fundação React, TypeScript strict e Vite, com navegação privada, carregamento por rota, tema corporativo e layout responsivo.
- Sessão demonstrativa de duas empresas, usuários e permissões distintos. Login, telas de desafio, recuperação, primeiro acesso, convite, seleção de empresa, sessão expirada, bloqueio e acesso negado.
- Troca de empresa que remove o contexto anterior, cancelamento de consultas, seleção multiloja e filtros de período, regional, bandeira, categoria, cluster e responsável.
- Dashboard com indicadores, séries de execução, distribuição, registros recentes e trilha de atividade. Operadores recebem uma apresentação adequada ao seu perfil.
- Consultas paginadas de planogramas e publicações, detalhe de planograma, cadastro e edição de lojas, consulta de permissões e central de notificações.
- Cliente de API, contratos, mocks controlados por ambiente e documentação técnica para integração.
- **Fase 2 · Lojas.** Detalhe com as abas Visão geral, Equipamentos, Sortimento, Planogramas, Publicações, Execuções e Indicadores. A lista oferece filtros por regional, bandeira e cluster, seleção multiloja e comparação de características. O cadastro preserva os vínculos de cluster durante a edição.
- **Fase 2 · Clusters.** Busca, critério de agrupamento, criação, edição e composição com lojas de diferentes regionais. O detalhe compara as lojas participantes e consulta seus planogramas. O mock valida o escopo das lojas e a revisão da alteração antes de aplicar a composição.
- **Fase 2 · Catálogo.** Consulta, detalhe, criação, edição e inativação de produtos e modelos básicos de equipamentos, com SKU, GTIN opcional, dimensões e prateleiras conforme o recurso. A projeção por loja consulta sortimento e equipamentos alocados nos mocks.
- **Fase 2 · Importação CSV de produtos.** Envio com configuração de separadores e codificação, sugestão e revisão do mapeamento, prévia, validação paginada por linha e confirmação. A execução simulada insere e atualiza pelo SKU, guarda erros e contagens no histórico e usa o mesmo catálogo dos cadastros manuais.
- **Fase 2 · Central de consultas.** As fontes Produtos e Sortimento permitem combinar filtros, escolher colunas, alterar a ordenação, configurar linhas por página e navegar pelos resultados. O sortimento cruza filtros locais com a seleção multiloja. A API simulada filtra, ordena, pagina e projeta sobre os dados existentes.
- **Fase 2 · Categorias e biblioteca de imagens.** Cadastro, renomeação, inativação e reativação de categorias, com reflexo no catálogo, no sortimento e na importação CSV. Biblioteca em grade ou lista com upload, prévia, busca, atualização de metadados e arquivamento. O produto permite vincular, substituir e remover imagens nas posições frontal, lateral, superior e traseira. A biblioteca também permite vincular por SKU ou GTIN.
- **Fase 2 · Geometria e alocação de equipamentos.** Configuração de módulos e prateleiras com vista frontal em escala, medidas, capacidade informativa e validação de limites e sobreposições. A aba Equipamentos de cada loja permite criar, editar, inativar e reativar alocações por corredor e posição. O catálogo e as lojas refletem a geometria atual do modelo. A revisão protege alterações concorrentes. [Geometria e alocação](FIXTURE_GEOMETRY.md).
- **Fase 3 · Projetos.** Lista paginada, busca, filtros, cadastro, edição, duplicação de cadastro e arquivamento. O detalhe reúne lojas, clusters, responsáveis, prioridade, prazos e planogramas associados. As edições usam revisão e preservam lojas com planogramas vinculados.
- **Fase 3 · Primeira versão do editor.** Criação de rascunho a partir de uma alocação ativa com prateleiras configuradas na loja do projeto. A área em escala oferece seleção, arraste horizontal, coordenadas, ajuste de frentes, fileiras, pilhas e orientação. O motor valida limites e colisões. O editor suporta desfazer, refazer, validar, salvar e reabrir o rascunho. [Motor](PLANOGRAM_ENGINE.md) e [documento](PLANOGRAM_SCHEMA.md).

## Em andamento e pendências

O escopo ativo concentra-se na criação e na aprovação de planogramas. A capacidade em quilogramas depende do cadastro de peso de embalagem. A produção depende da API para autenticação, persistência, gestão de perfis e validações definitivas.

## Dependências externas

A produção depende da API real, autenticação por cookies, política CSRF/CORS, autorização por recurso e revisão dos contratos. SLAs, virtualização e desempenho com milhares de elementos aguardam o catálogo e os componentes gráficos das próximas fases. O projeto reconhece a origem simulada dos indicadores e operações em desenvolvimento.

## Verificação da redefinição demonstrativa de senha

- ESLint, TypeScript, build de produção e formatação passaram, assim como os 65 testes Vitest e os seis cenários Playwright de entrada no Edge.
- A nova tela exige nova senha e confirmação preenchidas, recusa valores só com espaços e compara as senhas exatamente. Os testes conferem foco no primeiro erro, correção das mensagens, controles independentes de visibilidade e revalidação ao mudar a nova senha, inclusive com espaços nas extremidades.
- O cenário percorre recuperação, Testar redefinição e retorno ao login com sucesso. Também confere acesso direto à tela, confirmação com Enter, campos limpos no login e ao reabrir a redefinição e remoção da mensagem ao recarregar. As confirmações anteriores de cadastro e recuperação continuam passando.
- Nenhuma requisição de alteração ocorre durante o fluxo. A sessão permanece anônima (`401`) e os armazenamentos local e de sessão continuam vazios. Senhas não são transportadas na navegação, enviadas, salvas ou alteradas; somente um sinal booleano de conclusão passa para o login e é consumido.
- Formulário e confirmação foram conferidos em 1440, 768, 390 e 320 px. As capturas do formulário no desktop e em 320 px e da confirmação em 320 px foram revisadas, assim como a recuperação com o novo botão: mensagens legíveis, foco visível, controles contidos e navegação disponível.
- Token, conta, política de senha e redefinição efetiva continuam dependentes do backend. Nenhuma integração ou endpoint foi acrescentado à demonstração.

## Verificação da recuperação demonstrativa de senha

- ESLint, TypeScript, build de produção e formatação passaram, assim como os 64 testes Vitest e os cinco cenários Playwright de entrada no Edge.
- A recuperação recusa campo vazio, espaços e formatos de e-mail inválidos. O erro fica associado ao campo, que recebe foco; corrigir o endereço remove o erro. Cadastro e recuperação compartilham a mesma validação local de e-mail.
- Após um endereço válido, inclusive ao confirmar com Enter, o formulário é limpo e substituído pela confirmação de sucesso demonstrativo. A mensagem recebe foco e informa explicitamente que nenhum e-mail foi enviado. Voltar ao login e reabrir a recuperação conserva o campo vazio.
- Os testes conferem ausência de requisições de alteração durante todo o fluxo, sessão anônima (`401`) e armazenamentos local e de sessão vazios. O endereço não aparece na confirmação e não é enviado ou persistido. Nenhum endpoint, consulta de conta ou integração de e-mail foi acrescentado.
- Erro e confirmação foram conferidos em 1440, 768, 390 e 320 px. As capturas de erro em 320 px e de sucesso no desktop e em 320 px foram revisadas: mensagens legíveis, foco visível, link de retorno disponível e largura da página contida.

## Verificação da confirmação de cadastro e retorno ao login

- ESLint, TypeScript e build de produção passaram, assim como os 63 testes Vitest e os quatro cenários Playwright de entrada no Edge. As validações locais dos cinco campos continuam cobertas.
- Concluir um cadastro válido navega para `/login`, com confirmação explícita de sucesso demonstrativo e campos de entrada vazios. O e-mail recebe foco e tem a mensagem associada à descrição acessível. O sinal booleano da confirmação é consumido na navegação, sem transportar dados pessoais; a mensagem desaparece ao recarregar.
- Os cenários de navegador conferem ausência de requisições de entrada durante todo o cadastro, inclusive ao concluir. A consulta de sessão permanece anônima (`401`) e os armazenamentos local e de sessão continuam vazios. Somente clicar em Entrar abre a sessão fictícia por uma requisição sem corpo.
- A confirmação foi conferida nas larguras de 1440, 768, 390 e 320 px. As capturas de desktop e de 320 px foram revisadas: mensagem visível, foco claro e campos, botões e links contidos na largura da página.
- Cadastro efetivo, criação de empresa, autenticação definitiva e envio de e-mail seguem pendentes de integração com o backend. Nenhuma dessas operações foi acrescentada ao frontend.

## Verificação da validação local do cadastro

- ESLint, TypeScript, build de produção e formatação passaram. Os 63 testes Vitest e os quatro cenários Playwright de entrada no Edge passaram; a suíte de seis testes de autenticação foi repetida após a correção de tipagem dos seletores dos novos testes.
- Os testes recusam os cinco campos vazios ou só com espaços, e-mail inválido e senhas diferentes, sem fazer requisição de entrada. As mensagens ficam associadas aos campos e a primeira falha recebe foco. Mudar a senha revalida a confirmação, inclusive depois de corrigir os demais erros.
- A comparação das senhas preserva os caracteres digitados, incluindo espaços nas extremidades. Os testes conferem correção das mensagens, controles independentes de visibilidade e entrada após informar valores válidos, sem acrescentar exigência de tamanho de senha.
- Nessa entrega, o cenário de navegador conferia a ausência de requisições enquanto havia erros e a abertura da sessão demonstrativa sem corpo após corrigir o cadastro. A entrega seguinte passou a confirmar o cadastro no login, deixando a abertura de sessão apenas para o botão Entrar. Os armazenamentos local e de sessão continuam vazios e não foi acrescentado endpoint de cadastro, criação de empresa ou integração de e-mail.
- A largura da página com os cinco erros foi conferida em 1440, 390 e 320 px. As capturas de desktop e de 320 px foram revisadas: mensagens legíveis, foco visível, campos e botões contidos na página e rolagem vertical para o formulário completo. O cenário anterior conserva as verificações do formulário preenchido em 768 px.
- As validações são apenas de UX. O login demonstrativo segue livre; autenticação e cadastro definitivos continuam dependentes do backend.

## Verificação dos cinco campos do cadastro demonstrativo

- ESLint, TypeScript e build de produção passaram, assim como os 61 testes Vitest e os três cenários Playwright de entrada no Edge. A suíte de autenticação foi repetida após o ajuste dos rótulos acessíveis das senhas.
- O cenário existente preenche nome, empresa, e-mail, senha e confirmação de senha com informações demonstrativas. Mostra e oculta a confirmação sem alterar a visibilidade da senha e entra no workspace fictício existente.
- O cadastro mantém somente a requisição de sessão demonstrativa, sem corpo. Os cinco valores ficam fora da requisição e dos armazenamentos local e de sessão. Nenhuma conta ou empresa é criada e não foi acrescentada integração com o backend.
- A largura da página foi conferida em 1440, 768, 390 e 320 px. As capturas de desktop e de 320 px foram revisadas: campos, foco, botões e links ficam contidos na página, com rolagem vertical para acessar o formulário completo em telas menores.
- Na entrega inicial dos cinco campos, eles eram livres e sem obrigatoriedade. A validação local foi acrescentada na entrega seguinte. Cadastro e validações definitivas permanecem pendentes de integração com o backend. O contrato de autenticação e a sessão fictícia permanecem os mesmos.

## Verificação da identidade Gondora e do login

- ESLint, TypeScript, build de produção, 61 testes Vitest e 45 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker, fixtures ou endpoint de entrada demonstrativa.
- Os três cenários de entrada conferem texto livre sem formato de e-mail, senha curta, campos vazios, mostrar/ocultar senha, retorno ao endereço solicitado, saída e recarga. A requisição de entrada não tem corpo e os armazenamentos local e de sessão continuam vazios.
- Cadastro abre a demonstração sem criar uma conta. Recuperação exibe que nenhum e-mail foi enviado, sem fazer uma requisição de envio. Os testes unitários também conferem a recusa de falhas no serviço simulado e preservam a validação do contrato de autenticação real.
- As capturas do login em 1440 × 900, 768 × 844, 390 × 844 e 320 × 844 e do cadastro em 320 × 844 foram revisadas. A versão móvel mantém os campos, os links e o botão de entrada contidos na largura da página.
- A regressão operacional mantém os fluxos de planogramação, aprovação, catálogo e lojas. A sessão inicial automática é explícita apenas no projeto de testes `workspace`; o projeto `entrada` valida o início pelo login.
- O lint passa a ignorar caches e arquivos temporários já excluídos pelo Git (`.vite/`, `coverage/` e `tmp/`), preservando a verificação dos fontes e das configurações. Cadastro definitivo, envio de e-mail e persistência de acesso continuam dependentes do backend.

## Verificação das frentes com as setas

- ESLint, TypeScript, build de produção, 59 testes Vitest e 42 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O novo cenário ajusta contagens diferentes com → e ← em produtos não consecutivos e prateleiras diferentes. Confere o incremento ou decremento relativo, a ordem dos produtos e o reposicionamento dos vizinhos. Desfazer/refazer recupera a alteração inteira.
- O mínimo de uma frente conserva o item no limite e permite reduzir os demais selecionados. Repetir uma redução sem efeito não cria etapa no histórico. A falta de espaço em uma das prateleiras recusa o grupo inteiro. As setas dentro do campo de frentes conservam a edição local do formulário.
- O cenário confere repetição de tecla, seleção com Ctrl e Shift, produto focado, tela cheia e cancelamento de uma prévia de arraste antes do ajuste. A gravação e a reabertura mantêm IDs, contagens, fileiras e orientação lateral pelo contrato existente. A regressão anterior de Shift+seta continua conferindo o deslocamento horizontal de 10 mm.
- A captura em 390 × 844 foi revisada: três produtos selecionados, confirmação da redução das frentes, vizinhos dentro das prateleiras e foco visível na área gráfica, sem aumento da largura da página.
- O teste do motor cobre diferenças entre contagens, precisão decimal, orientação lateral, referência de cópia, limites de 1 e 100, ordem de seleção invertida e imutabilidade dos dados de entrada.

## Verificação das frentes em grupo

- ESLint, TypeScript, build de produção, 58 testes Vitest e 41 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O novo cenário define três frentes em produtos não consecutivos de duas prateleiras, aumentando e reduzindo contagens ao mesmo tempo. Confere a ordem dos produtos, os vizinhos reposicionados, os IDs e os dados preservados. Um único desfazer/refazer recupera todas as frentes e posições.
- Uma tentativa que cabe na primeira prateleira e excede a largura da segunda é recusada integralmente, conservando o documento salvo. A digitação no campo de frentes continua restrita ao formulário. Repetir o valor já aplicado não cria outra etapa no histórico.
- O cenário confere todas as teclas de 1 a 9 em um grupo, seleção com Ctrl e Shift, tela cheia e cancelamento de uma prévia de arraste antes de alterar as frentes. A gravação e a reabertura mantêm os mesmos IDs, fileiras e orientação lateral pelo contrato existente.
- A captura em 390 × 844 foi revisada: indicação dos três produtos selecionados, mensagem de frentes aplicadas ao grupo e vizinhos contidos nas prateleiras, sem aumento da largura da página.
- O teste do motor cobre o cálculo conjunto que cabe mesmo quando aumentar isoladamente o primeiro produto excederia a largura. Inclui centésimos de milímetro, ordem de seleção invertida, prefixos e prateleiras sem alteração, referência de cópia, recusa de IDs ausentes ou repetidos e imutabilidade dos dados de entrada.

## Verificação dos atalhos de frentes, intervalo e menu de Lojas

- ESLint, TypeScript, build de produção, 57 testes Vitest e 40 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O cenário de frentes confere todas as teclas de 1 a 9 como valores absolutos, aumento e redução, deslocamento dos vizinhos e conservação da posição inicial. Inclui edição de um produto intermediário, rejeição por falta de largura, desfazer/refazer, gravação e reabertura com os mesmos IDs.
- Essa entrega inicialmente limitava o atalho à seleção individual; a ampliação para grupos está registrada na verificação mais recente. O cenário confere a digitação no campo de frentes, tela cheia, um evento de teclado numérico, a ausência de ação para zero e a largura da página em 390 × 844. O teste do motor cobre precisão decimal, orientação lateral, posições anteriores preservadas e referência de cópia.
- O cenário de seleção confere Ctrl para incluir e retirar produtos, Shift nos dois sentidos e ajuste do intervalo com a mesma âncora. Ctrl+Shift conserva a seleção fora do intervalo. As ações de copiar, arrastar, excluir e desfazer funcionam com o grupo, inclusive entre prateleiras e em tela cheia.
- As capturas em 390 × 844 foram revisadas: controles contidos na largura da página, indicação de seis produtos selecionados e frentes ajustadas com os vizinhos reposicionados. A seleção de intervalo conserva o rascunho salvo até uma ação de edição.
- Os cenários de lojas conferem a ausência de Modelos de equipamento na lista e na aba de equipamentos, no desktop e no celular. O teste do cadastro anterior usa seu endereço direto para preservar a cobertura dos dados e fluxos existentes.

## Verificação do recorte e da colagem em grupo

- ESLint, TypeScript, build de produção, 56 testes Vitest e 38 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O novo cenário recorta três produtos não consecutivos de duas prateleiras, selecionados fora da ordem visual, e cola entre produtos existentes. Confere a ordem do grupo, o fechamento das origens, a abertura do destino e a conservação dos mesmos IDs, frentes, fileiras e orientação.
- O recorte pendente não altera o documento. Esc e Cancelar recorte removem a marcação. A falta de destino ou de largura conserva os produtos e permite tentar novamente. Uma colagem válida consome o recorte, e repetir Ctrl+V não duplica o grupo. Um único desfazer ou refazer recupera o movimento inteiro.
- O cenário também confere colagem no início da prateleira, tela cheia, gravação e reabertura. A revisão visual em 390 × 844 confirmou o contorno tracejado, o estado pendente e o botão de cancelamento dentro da largura da página.
- O segundo cenário confere Ctrl+X dentro de um campo, substituição do recorte por Ctrl+C e recorte individual. Quando desfazer remove uma das exposições de origem, a colagem inteira é recusada, sem recriar o item ausente nem mover parcialmente o restante. Os testes usam os mocks e o contrato existente de `DraftWrite.placements`.

## Verificação da exclusão em grupo

- ESLint, TypeScript, build de produção, 56 testes Vitest e 36 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O novo cenário exclui quatro produtos não consecutivos de três prateleiras em duas gôndolas com um único Delete. Confere o fechamento dos vãos, a ordem e os IDs dos restantes e a conservação de uma prateleira sem produtos selecionados. Um único desfazer restaura o grupo, a seleção e as posições; refazer reaplica a exclusão inteira.
- O cenário verifica a exclusão em tela normal, tela cheia e em 390 × 844, incluindo Delete durante uma prévia de arraste. Delete dentro do campo de frentes conserva os produtos e o documento. Excluir todos os produtos deixa a estrutura disponível; repetir Delete sem seleção não cria uma operação no histórico.
- A gravação envia somente os IDs restantes e suas posições finais pelo contrato existente. A reabertura conserva as exclusões. A revisão visual em 390 × 844 confirmou os controles dentro da largura da página, as duas gôndolas no zoom escolhido e o foco visível no desenho.
- O teste do motor cobre múltiplos vãos em várias prateleiras, frentes, orientação lateral, precisão decimal e referência de cópia. Os dados de entrada e os itens de prateleiras sem exclusão são preservados. Os testes continuam usando dados fictícios e voláteis dos mocks.

## Verificação da cópia e colagem em grupo

- ESLint, TypeScript, build de produção, 55 testes Vitest e 35 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O cenário copia produtos não consecutivos selecionados em ordem inversa à disposição e cola antes de um produto existente, conferindo a ordem visual e o deslocamento dos vizinhos. A origem conserva seus IDs e posições. As cópias recebem IDs independentes e mantêm frentes, fileiras e orientação capturadas, mesmo após editar e salvar a origem.
- A colagem para uma prateleira sem largura disponível é recusada integralmente. Desfazer e refazer recuperam as cópias e as posições dos vizinhos em uma operação. Colagens repetidas conservam o grupo anterior inteiro e usam a mesma área de transferência.
- O cenário confere tela normal, tela cheia, colagem no início da prateleira, gravação com `copiedFrom` e reabertura. A revisão visual da captura em 390 × 844 confirmou os controles dentro da largura da página e a seleção visível, com rolagem contida no editor.
- O teste do motor confere ordem entre gôndolas e prateleiras, precisão decimal, orientação lateral e múltiplas frentes sem alterar as origens. A cópia individual e a cópia da disposição de uma prateleira seguem cobertas pela regressão existente. A área de transferência continua temporária na memória do editor, com o contrato de gravação existente.

## Verificação da seleção e transferência em grupo

- ESLint, TypeScript, build de produção, 54 testes Vitest e 34 cenários Playwright no Edge passaram. Os 65 arquivos JavaScript distribuídos foram conferidos sem worker ou dados de demonstração.
- O novo cenário seleciona produtos não consecutivos com Ctrl+clique em ordem inversa à disposição e confere a alternância da seleção. Ao arrastar um deles, o grupo mantém a ordem visual, os vizinhos do destino abrem espaço e os da origem fecham os vãos durante a prévia.
- Cancelar por Esc ou tentar inserir em uma prateleira sem espaço conserva a disposição inteira. Desfazer e refazer recuperam o movimento completo. O cenário também confere IDs, gravação, reabertura e arraste em tela cheia e em 390 × 844, com rolagem contida no editor.
- O teste do motor cobre grupos vindos de várias prateleiras, precisão decimal, orientação lateral, múltiplas frentes e referência de cópia. IDs ausentes ou repetidos não produzem transferências parciais. A seleção permanece local e a gravação continua usando `DraftWrite.placements`.

## Verificação da transferência entre produtos

- ESLint, TypeScript, build de produção, 53 testes Vitest e 33 cenários Playwright no Edge passaram. O pacote de produção foi conferido sem worker ou dados de demonstração.
- O cenário transfere um bloco entre produtos de outra prateleira e confere, na prévia, o fechamento da origem e a abertura do destino. Verifica identidade, frentes e posições, com cancelamento, desfazer e refazer.
- A transferência para uma prateleira sem largura disponível é recusada e ambas as disposições são conservadas. O cenário também confere gravação, reabertura e arraste em tela cheia com zoom e em 390 × 844.
- O teste do motor cobre precisão decimal, orientação lateral, múltiplas frentes, referência de cópia e a ausência de exposições duplicadas.

## Verificação da inserção do catálogo entre produtos

- ESLint, TypeScript, build de produção, 52 testes Vitest e 32 cenários Playwright no Edge passaram. O pacote de produção foi conferido sem worker ou dados de demonstração.
- O cenário insere um produto entre exposições de larguras diferentes e múltiplas frentes, confere os vizinhos abrindo espaço durante a prévia e confirma as posições ao soltar. Inclui tela normal, tela cheia com zoom e reabertura em 390 × 844.
- A prévia pode ser cancelada por Esc. Desfazer e refazer recuperam a inclusão e todos os deslocamentos. O teste também confere a recusa por falta de espaço e as posições de outra prateleira.
- O motor foi conferido com posições em centésimos de milímetro, orientação lateral e inserções no início, no meio e no final da prateleira.

## Verificação da reordenação por arraste

- ESLint, TypeScript, build de produção, 51 testes Vitest e 31 cenários Playwright no Edge passaram. O pacote de produção foi conferido sem worker ou dados de demonstração.
- A regressão usa uma prateleira de 1.300 mm totalmente preenchida por produtos de larguras diferentes e múltiplas frentes. Confere os vizinhos abrindo espaço durante a prévia e a nova ordem nos dois sentidos do arraste.
- O cenário confirma cancelamento por Esc, desfazer, refazer, gravação e reabertura. Inclui tela normal, tela cheia e largura de 390 px, além de conferir as posições de outra prateleira.
- O teste do motor confere precisão decimal, orientação lateral, medidas registradas e validação da altura em prateleiras sobrepostas parcialmente.

## Verificação do fechamento de espaços nas prateleiras

- ESLint, TypeScript, build de produção, 50 testes Vitest e 30 cenários Playwright no Edge passaram. O pacote de produção foi conferido sem worker ou dados de demonstração.
- O cenário do editor remove uma exposição central pelo botão e por Delete, transfere pelo desenho e por Propriedades e confere as posições da origem e do destino. Também verifica desfazer, refazer, salvar e reabrir em 390 × 844.
- A transferência para uma prateleira cheia é recusada antes de alterar a disposição. O teste do motor confere centésimos de milímetro, orientação lateral, múltiplas frentes e as exposições de outras prateleiras.

## Verificação do layout unificado e do encaixe dos produtos

- ESLint, TypeScript, build de produção, 49 testes Vitest e 29 cenários Playwright no Edge passaram. O cenário de reconexão dos mocks foi estabilizado com uma consulta direta antes da navegação, evitando o cancelamento da consulta inicial pelo modo estrito.
- Em 1.536 × 900, a revisão visual confirmou duas gôndolas centralizadas nos dois eixos, com 1.031 × 555 px de área de montagem na tela normal e 1.232 × 637 px em tela cheia. A revisão também conferiu a abertura de Propriedades em 768, 390 e 320 px.
- Os cenários do editor conferem a inclusão no primeiro espaço válido da esquerda, a transferência entre prateleiras, o encaixe nas duas bordas e o aumento de frentes perto da borda direita. O cadastro, a gravação e a aprovação continuam usando os mocks.

## Verificação da navegação no desenho

- ESLint, TypeScript, build de produção, 49 testes Vitest e 29 cenários Playwright no Edge passaram. O build foi conferido sem os mocks.
- Em modo normal e em tela cheia, a regressão confere a ampliação e redução pela rodinha, a posição do desenho sob o cursor e a rolagem nos dois eixos durante o arraste do fundo.
- A navegação foi exercitada com cinco gôndolas e verificou a ordem dos módulos, a posição do produto e o estado de rascunho salvo depois dos gestos.
- Em 390 × 844, a rodinha em tela cheia alterou o zoom e a rolagem horizontal permaneceu dentro do desenho.

## Verificação da área ampliada em tela cheia

- ESLint, TypeScript e build de produção passaram. Passaram 49 testes Vitest e 28 cenários Playwright no Edge. O build foi conferido sem worker ou dados de demonstração.
- Em uma janela de 1.440 × 900, a vista frontal ficou com 1.136 px de largura com o catálogo aberto e 1.384 px no modo foco. Abrir Propriedades manteve a largura do desenho.
- A revisão incluiu larguras de 768, 390 e 320 px. Em telas estreitas, os atalhos da barra usam ícones com nomes acessíveis e o catálogo reabre abaixo da vista frontal. A rolagem do desenho fica contida no editor.
- A regressão de montagem verifica arraste no desktop e no celular. O zoom ajustado permanece estável quando se acrescentam gôndolas até acionar **Ajustar à tela** de novo.

## Verificação da escala e do catálogo do editor

- ESLint, TypeScript e build de produção passaram. O pacote distribuído continua sem os mocks. Passaram 49 testes Vitest e 27 cenários Playwright. O cenário de reconexão dos mocks excedeu o tempo na primeira rodada e passou isoladamente e na repetição da suíte completa.
- A revisão no Edge em 1.440 × 900 e 390 × 844 conferiu a escala constante ao adicionar gôndolas, a rolagem dentro da vista frontal e a busca em uma linha. Após excluir uma gôndola central, as vizinhas ficaram lado a lado. O produto da gôndola deslocada conservou a prateleira e a posição ao salvar.
- A revisão de imagens confirmou o vínculo pelo SKU, a foto no catálogo e na prateleira, e a inclusão nas novas exportações em PDF.

## Verificação da lista de montagem no PDF

- ESLint, TypeScript e build passaram. Passaram 48 testes Vitest e 26 cenários Playwright no Edge.
- A lista foi conferida em um PDF de quatro páginas renderizado com Poppler. As páginas de continuação mostram novamente a gôndola, a prateleira e as colunas. Os nomes longos quebram em linhas, e a coluna de SKU mantém os zeros à esquerda.
- Os testes verificam a ordem física da estrutura, a soma de frentes por produto e prateleira e a presença de todos os itens quando a lista ocupa várias páginas. No Edge, o PDF foi baixado com as fotos e a lista de montagem no mesmo arquivo.

## Verificação da exportação em PDF

- ESLint, TypeScript e build de produção passaram. O módulo de PDF é carregado sob demanda. A inspeção dos 64 arquivos JavaScript confirmou a exclusão dos mocks.
- Passaram 46 testes Vitest e 26 cenários Playwright no Edge. Os novos casos verificam o download em tela cheia em 390 × 844, a incorporação da foto nas duas frentes e a exportação de cinco gôndolas em três páginas A4.
- A renderização com Poppler permitiu conferir todas as páginas dos dois arquivos, incluindo as fotos alinhadas na prateleira, o SKU completo, os cabeçalhos e a numeração. Os arquivos de teste usam dados fictícios.

## Verificação das fotos de produto no planograma

- ESLint, TypeScript e build de produção passaram. A inspeção dos 63 arquivos JavaScript confirmou a exclusão dos mocks.
- Passaram 46 testes Vitest e 25 cenários Playwright no Edge. O cenário de biblioteca vincula uma foto depois que o planograma já está salvo e verifica a miniatura no catálogo, nas duas frentes da prateleira e em tela cheia em 390 × 844.
- A leitura reutiliza os endpoints autorizados de vínculos e miniaturas. O cenário de desvinculação frontal verifica a exibição da foto lateral. A gravação do rascunho conserva o contrato de disposição.

## Verificação do arraste a partir do catálogo

- ESLint, TypeScript e build de produção passaram. A inspeção dos 62 arquivos JavaScript confirmou a exclusão dos mocks.
- Passaram 46 testes Vitest e 24 cenários Playwright no Edge. O cenário de arraste adiciona produtos nas prateleiras escolhidas em modo normal e em tela cheia, rejeita uma sobreposição, desfaz e refaz a inclusão e confirma a disposição após salvar e reabrir.
- Em 390 × 844, o cenário exercita a rolagem durante o arraste da lista até a vista frontal em tela cheia. A gravação usa `DraftWrite` no serviço simulado e as exposições passam pela validação de disposição.

## Verificação da edição direta no desenho

- ESLint, TypeScript e build de produção passaram. Os 62 arquivos JavaScript distribuídos foram inspecionados para verificar a exclusão dos mocks.
- Passaram 46 testes Vitest. A cobertura inclui gravação de 41 gôndolas e 205 prateleiras com área calculada, além da edição da cópia do equipamento em rascunhos vinculados a alocações.
- Passaram 23 cenários Playwright no Edge. O cenário em 390 × 844 verifica arraste de gôndolas e produtos em tela cheia, Ctrl+C e Ctrl+V para exposições e prateleiras, rejeição de sobreposição, movimento com Shift+seta, Delete com confirmação, desfazer e refazer e acréscimo de estrutura pelo desenho.
- OpenAPI 0.11 documenta a área calculada e a geometria do documento. As 437 referências internas foram resolvidas. Os testes usam os mocks e dados temporários.

## Verificação da gestão de planogramas e gôndolas

- ESLint, TypeScript e build de produção passaram. A distribuição foi inspecionada para confirmar a exclusão do worker e dos dados fictícios.
- Passaram 45 testes Vitest. A cobertura valida duplicação independente, escopo de loja, conflitos de revisão, permissão de exclusão e consulta à disposição aprovada após reabertura e exclusão do cadastro.
- Passaram 23 cenários Playwright no Edge. Em 390 × 844, o editor abriu um planograma existente em tela cheia, duplicou e moveu uma gôndola com produtos, confirmou sua exclusão, desfez e refez a alteração e salvou. O cenário também duplicou e excluiu uma cópia pela lista da loja.
- OpenAPI 0.10 documenta a duplicação, a reabertura e a exclusão, com 437 referências internas resolvidas. Os testes usam o serviço simulado e dados temporários.

## Verificação do fluxo de planogramas por loja

- ESLint, TypeScript e build de produção passaram. A inspeção dos 62 arquivos JavaScript distribuídos confirmou a exclusão do worker e dos dados fictícios.
- Passaram 44 testes Vitest. Os casos novos cobrem a independência da cópia, a revisão da referência, o escopo entre lojas e a gravação da estrutura própria.
- Passaram 22 cenários Playwright no Edge. A cobertura inclui cópia por loja, edição e reabertura, um produto recém-importado chegando ao editor e um planograma montado do zero passando pela aprovação. Em 390 × 844, o editor contém a rolagem horizontal do desenho e o fluxo de criação e aprovação permanece acessível.
- A proposta OpenAPI 0.9 documenta as origens, categorias, referências e gravação da estrutura. Foram resolvidas as 415 referências internas do documento.
- A verificação usou apenas dados fictícios. A persistência entre sessões e a autorização definitiva aguardam a API.

## Verificação do escopo simplificado anterior

- ESLint, TypeScript e build de produção passaram. A inspeção dos 60 arquivos JavaScript distribuídos confirmou a exclusão do worker e dos dados fictícios.
- Passaram 42 testes Vitest. Os novos casos exercitam acesso por perfil e loja, envio da revisão salva, devolução com motivo, reapresentação e aprovação.
- Passaram 21 cenários Playwright no Edge. A revisão incluiu o menu com as cinco áreas e a criação até a aprovação em tela de 390 × 844. Os cenários existentes confirmaram o acesso às rotas anteriores.
- A proposta OpenAPI 0.8 documenta o cadastro direto e as filas de aprovação. As 398 referências internas foram resolvidas.

## Verificação da Fase 3

- ESLint, verificação TypeScript e build de produção passaram. O pacote distribuído conserva os serviços reais. Os mocks ficam restritos ao ambiente de desenvolvimento e testes.
- A suíte Vitest passou com 40 testes. Os cinco novos casos verificam projetos, referências por empresa e loja, cópia da geometria, registro das dimensões dos produtos, conflitos de revisão e validações de disposição.
- A suíte Playwright da entrega passou com 19 cenários no Edge. Após a correção da reconexão dos mocks, os três cenários de planejamento passaram no Edge. A regressão de reinício do worker confirma que um projeto da aba é preservado e pode ser usado para criar um rascunho. Os fluxos incluem verificação da largura da página em 390 × 844.
- Os contratos e erros foram registrados em `API_ENDPOINTS.md`, `BACKEND_REQUIREMENTS.md`, `PLANOGRAM_SCHEMA.md` e `openapi.yaml`. As gravações da etapa são voláteis nos mocks.

## Verificação da Fase 2

- ESLint, verificação TypeScript e build de produção passaram. O build mantém os mocks fora dos arquivos distribuídos.
- A suíte Vitest passou com 35 testes. Os quatro novos casos cobrem a geometria inicial, limites e colisões, revisões de geometria e alocação, projeção nas lojas, unicidade de posição e escopo por empresa e permissões.
- O Playwright passou com 17 cenários no Edge. Os dois novos cenários exercitam edição e reabertura da geometria e criação, edição, inativação e reativação de alocações. As verificações móveis em 390 × 844 confirmaram que o formulário e a tabela cabem na largura da página, com rolagem contida na tabela.
- A revisão dos contratos está em `API_ENDPOINTS.md`, `API_CONTRACTS.md`, `BACKEND_REQUIREMENTS.md` e `openapi.yaml`. As gravações da etapa foram testadas com MSW e são voláteis.

## Verificação da fundação

- ESLint, TypeScript e build de produção concluídos. O build gerou `index.html` e `assets/`, sem worker ou dados de demonstração empacotados. O Rollup emitiu avisos sobre comentários de anotação em dois módulos do Zod, sem interromper a compilação.
- Vitest executou oito testes unitários, de componente e integração com MSW. Playwright executou quatro cenários no Edge, incluindo troca de empresa, cadastro, login e navegação móvel.
- O build mediu aproximadamente 104 kB gzip para o JavaScript inicial e 127 kB gzip para o módulo carregado sob demanda do dashboard. A revisão visual usou viewports de 1440 × 950 e 390 × 844. Esses tamanhos de arquivo e viewports não são um benchmark do editor.
- A consulta ao registro npm não retornou avisos de vulnerabilidade para a árvore de dependências de produção na data da verificação.

## Próxima fatia

Validar o editor com um CSV real e homologar com a API a gravação por loja, a cópia da revisão e a aprovação. [Requisitos do backend](BACKEND_REQUIREMENTS.md) e [próximos critérios de aceite](ROADMAP.md).
