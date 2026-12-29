# Contratos de API

Os contratos são propostas para alinhamento. Os formatos em uso ficam em `src/contracts/workspace.ts` e nos serviços `src/services/api`. A URL padrão em desenvolvimento é `/api`. A URL de produção deve ser configurada no build.

- JSON em requisições e respostas de dados. `204` representa sucesso sem corpo. Erros seguem `{ "error": { "code": "...", "message": "..." } }`.
- Sessão baseada em cookies, com `credentials: include`. Combine domínio, atributos dos cookies, renovação e mecanismo CSRF com o backend.
- Recursos operacionais recebem `X-Company-Id` e aceitam `storeId` repetido quando indicado. O servidor valida empresa, permissão, vínculo com a loja e escopo de cada objeto.
- Paginação começa em 1 e recebe `page`, `pageSize`, `search` e `status` conforme o recurso. A resposta é `{ items, page, pageSize, total }`. O servidor ordena de forma estável e limita tamanhos.
- IDs são strings opacas. Datas de evento usam ISO 8601 com offset ou `Z`. Para vigência sem hora, alinhe data civil e fuso por empresa ou loja.
- `401` em recurso operacional encerra a sessão visual. `403` indica acesso negado, `404` recurso indisponível, `409` conflito, `422` validação, `429` limite e `5xx` falha transitória.
- Processamento assíncrono deve responder `202` com ID e endereço de status. O frontend só deve informar conclusão após confirmação do serviço.

## Entrada demonstrativa

Na instalação Windows integrada, `npm run dev` desliga o MSW e encaminha `/api` para a API Go local. **Preencher acesso de demonstração** apenas preenche o formulário. **Entrar** usa `POST /auth/login` e o cookie de sessão do servidor. Com `VITE_LOCAL_DEMO=true` em desenvolvimento, cadastro, recuperação e redefinição continuam locais. O modo isolado `npm run dev:mock` mantém a entrada livre descrita abaixo.

A identidade do produto passa a ser Gondora. No desenvolvimento com mocks, somente o botão Entrar do login usa `POST /auth/demo-session`, sem corpo, e recebe o contrato existente `Session` de uma gestora fictícia. Os valores dos campos não entram na requisição nem no armazenamento do navegador. O helper fica em `src/mocks/` e é importado somente no modo de demonstração. Essa rota não integra a API de produção.

O cadastro demonstrativo apresenta nome, empresa, e-mail, senha e confirmação de senha, todos obrigatórios na interface. Campos vazios ou só com espaços são recusados. O e-mail é conferido localmente, desconsiderando espaços nas extremidades, e a confirmação precisa ser exatamente igual à senha, sem modificar seus caracteres. Não há exigência adicional de tamanho ou composição de senha nesta etapa. Cada erro é descrito junto ao campo e a primeira falha recebe foco; a confirmação é revalidada quando a senha muda. As duas senhas conservam controles independentes de visibilidade.

A validação é apenas de UX: não representa autenticação, verificação de e-mail ou cadastro efetivo. Concluir o cadastro limpa o formulário e navega para `/login` com uma confirmação explícita de sucesso demonstrativo. Essa etapa não faz requisição, não cria sessão, conta, empresa ou vínculo e não acrescenta os cinco campos ao contrato de autenticação. O estado de navegação carrega apenas o sinal booleano da confirmação, consumido no login; nenhum dado do formulário é transportado. A mensagem desaparece ao recarregar ou sair do login. O primeiro campo recebe foco e tem a confirmação associada à sua descrição acessível.

Somente clicar em Entrar no login abre a sessão fictícia. Fora dos mocks, o cadastro informa que ainda estará disponível, sem fazer requisição. O login demonstrativo continua aceitando qualquer informação, inclusive campos vazios.

A recuperação demonstrativa em `/autenticacao/esqueci-a-senha` exige e-mail preenchido e com formato válido, usando a mesma validação local do cadastro. Campos vazios ou só com espaços e formatos inválidos mostram uma mensagem associada ao campo e recebem foco. A correção do endereço revalida o erro. Após uma entrada válida, o endereço é limpo e a tela exibe uma confirmação de sucesso demonstrativo, com foco na mensagem e a informação explícita de que nenhum e-mail foi enviado. A confirmação oferece Testar redefinição e Voltar ao login.

A recuperação demonstrativa não chama a API, não verifica existência de conta, não transporta nem armazena o endereço e não altera a sessão. Reabrir a tela começa com o campo vazio.

A redefinição demonstrativa em `/autenticacao/redefinir-senha` pode ser aberta diretamente ou pelo link Testar redefinição da recuperação. Apresenta nova senha e confirmação, ambas obrigatórias, com controles independentes para mostrar e ocultar. Recusa valores vazios ou só com espaços e compara as senhas sem alterar seus caracteres. Mudar a nova senha revalida a confirmação. Não exige token, conta, tamanho ou composição de senha nesta demonstração.

Após validar, a redefinição limpa os campos e volta a `/login`, passando apenas o sinal booleano de conclusão. O login mostra uma confirmação de sucesso demonstrativo e informa que nenhuma senha foi alterada, enviada ou salva. O sinal é consumido e a mensagem desaparece ao recarregar; e-mail e senha do login permanecem vazios. Não há chamada de API, mudança de sessão ou persistência de credenciais. A operação definitiva de redefinição e suas validações continuam a cargo do backend.

Nenhum endpoint ou integração de e-mail foi acrescentado. A autenticação do serviço real continua usando `/auth/login` e cookies definidos pelo servidor quando os mocks estão desativados. O build de produção exclui o acesso livre e os fixtures. Os identificadores técnicos anteriores permanecem compatíveis com os dados existentes.

## Lojas, clusters e catálogo

- O escopo do detalhe usa os `storeId` explícitos da seleção do workspace. Catálogo e cadastro de clusters são recursos da empresa, com escopo de autorização aplicado independentemente da seleção operacional de lojas.
- `ClusterFields` contém `name`, `description`, `basis` e `storeIds`. O nome é único na empresa. O `PATCH` usa `revision` e substitui o conjunto de vínculos em uma única operação. A revisão vigente é retornada após salvar. Nomes duplicados e revisão antiga retornam `409` com códigos distintos. Lojas fora do escopo retornam `422` para vínculos inválidos ou `403` para escopo de gestão insuficiente. O backend deve validar o direito de alterar todos os vínculos do grupo.
- `basis` descreve o critério escolhido pelo usuário. Os vínculos são explícitos, podem cruzar regionais e permitem associação a vários clusters. Um `storeIds: []` permite cadastrar um cluster ainda sem composição. A consulta de planogramas por cluster é uma projeção dos planogramas das lojas participantes.
- Produto e equipamento têm IDs de catálogo por empresa. Lojas referenciam esses IDs por registros de sortimento e alocação. Dimensões usam milímetros e a ordem de exibição é largura, altura e profundidade. SKU, código ERP e GTIN são strings e preservam zeros à esquerda. `executionRate: null` nos indicadores significa que a loja não possui execuções para calcular a taxa.

## Importação CSV

- O cliente envia o binário como `multipart/form-data`, preservando o boundary do navegador. A API separa leitura do cabeçalho, validação e efetivação. Os tipos TypeScript estão em `src/contracts/imports.ts`.
- A revisão da validação liga mapeamento, prévia, linhas, diagnóstico e execução. Use número inteiro crescente ou atualize o contrato para um identificador opaco na homologação. O resumo distingue cargas planejadas e valores efetivamente gravados.
- A confirmação grava as linhas válidas. A gravação identifica produtos pelo SKU da empresa, preserva campos opcionais sem mapeamento e mantém consistência se o catálogo mudar após a prévia. A mesma revisão pode ser confirmada mais de uma vez sem repetir alterações.
- Erros estruturais do arquivo retornam `422`. Erros de registros são resultados da validação. A API deve armazenar as evidências necessárias para consultar o histórico de execução conforme a política de retenção acordada.

## Consultas de produtos e sortimento

- `QueryRequest` usa `source` para identificar catálogo ou sortimento. `columns` contém uma ou mais chaves únicas autorizadas para a fonte. `sort` contém `column` e `direction`, inclusive para a ordenação por uma coluna fora da projeção. `page` começa em 1 e `pageSize` é limitado a 100.
- A busca, os filtros e a ordenação são aplicados ao conjunto autorizado antes da paginação. A resposta contém as chaves de navegação da linha e as colunas selecionadas em `values`. Preços, estoques e dimensões são numéricos. Identificadores comerciais são texto. Campos ausentes ficam no fim da ordenação e empates têm desempate estável.
- O catálogo é consultado por empresa. O sortimento combina a seleção do workspace, enviada por `storeId` na URL, com `filters.storeIds` e as lojas autorizadas. `GET /queries/options` usa o mesmo modelo de escopo.
- A rota de execução aceita JSON declarativo para operações de leitura. Os tipos estão em `src/contracts/queries.ts`. O mock rejeita chaves e combinações fora do contrato e verifica as permissões de consulta junto das permissões de produto e loja.

## Categorias e biblioteca de imagens

- Categorias possuem ID estável, nome único por empresa, descrição e situação. `productCount` é uma projeção. Renomear mantém a identidade e atualiza a categoria exibida em referências atuais. O contrato em uso ainda recebe `ProductFields.category` como nome. Uma futura migração por ID precisa manter a projeção textual e a compatibilidade com importações.
- `Workspace.categories` inclui categorias inativas para consulta. `activeCategories` informa as opções de novos vínculos. Produtos existentes podem conservar uma categoria inativa. O cadastro e a validação CSV rejeitam atribuí-la a outro produto.
- Imagens são enviadas como multipart. O contrato prevê PNG, JPEG e WebP de até 5 MiB. A produção deve validar e decodificar o conteúdo, gerar miniaturas e proteger o download do binário por empresa. `CatalogImage` retorna apenas metadados. `GET /images/{id}/content` devolve o binário com `Content-Type` apropriado e sem cache HTTP compartilhado.
- A associação usa `{ imageId }` por posição `front`, `side`, `top` ou `back`. `null` remove aquela posição. O vínculo frontal também aparece em `Product.imageId`. `ProductWrite.imageId` omitido conserva o vínculo e a biblioteca usa o endpoint por posição para gerenciá-lo. Arquivar preserva vínculos existentes e impede vincular a imagem a uma nova posição.
- Os tipos estão em `src/contracts/catalog-library.ts`. A biblioteca é independente da seleção multiloja do workspace e segue o escopo da empresa autorizada.

As alterações de geometria e alocação enviam a revisão carregada no formulário. A API deve validar as dimensões, a posição física e o escopo da loja, e atualizar as projeções de catálogo e indicadores após a gravação. [Geometria e alocação](FIXTURE_GEOMETRY.md).

## Projetos e rascunhos

O catálogo do editor usa o total para calcular as páginas, sem exibir o intervalo de registros. A remoção das mensagens de sucesso ao ajustar frentes pelo teclado é local e preserva a validação de espaço e o contrato de salvamento.

- Projetos mantêm lojas explícitas e clusters de referência. A ação de incluir lojas de um cluster copia os vínculos ativos naquele momento. A alteração da composição do cluster segue seu próprio fluxo.
- Projetos são gravados com revisão em edição. A API valida categoria, responsáveis, lojas, clusters e datas. Uma loja com planograma associado precisa permanecer vinculada. A seleção multiloja filtra as leituras, e a gravação de projeto valida todos os vínculos de gestão no escopo da empresa.
- A criação do rascunho registra a loja de destino, a categoria presente no catálogo ativo e a origem do modelo. Uma cópia registra também a loja e a revisão de referência. O vínculo de projeto é opcional. O salvamento atualiza a estrutura própria e as exposições de forma atômica e versionada, preservando as medidas de produto já registradas. [Documento do planograma](PLANOGRAM_SCHEMA.md).
- Duplicação, reabertura e exclusão recebem a revisão do documento. A duplicação devolve o rascunho independente da mesma loja. A reabertura de um aprovado avança a versão no mesmo cadastro. A exclusão retorna `204` e retira o documento da lista sem remover as disposições do histórico de aprovação.
- O envio para aprovação usa a revisão salva e registra uma cópia do documento. Apenas solicitações pendentes aceitam decisão. A devolução exige um motivo e avança a revisão do rascunho para edição. A aprovação registra o estado `approved`. O servidor deve gravar a transição, a decisão e os metadados do planograma na mesma operação. [Fluxo de aprovação](PLANOGRAM_SCHEMA.md).

Consulte a lista de [endpoints](API_ENDPOINTS.md), o [registro de requisitos](BACKEND_REQUIREMENTS.md) e a [especificação OpenAPI](openapi.yaml) para homologação.
