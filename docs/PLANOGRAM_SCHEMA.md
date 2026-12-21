# Documento de planograma

## Rascunho em uso no frontend

O cadastro usa a loja de destino, o nome, uma categoria presente nos produtos ativos e a origem do rascunho. A origem `blank` inicia com o Módulo 1 de 1.300 × 1.800 × 450 mm, cinco prateleiras e área livre para posicionar produtos. A origem `copy` identifica a loja de referência, o planograma e sua revisão. O serviço registra para a loja de destino uma cópia independente da geometria e das exposições salvas, com novos IDs de exposição. Se a revisão da referência mudar entre seleção e criação, a API retorna `409 STALE_REFERENCE`.

| Campo do documento       | Formato em uso                                                                                                                                         |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `schemaVersion`, `units` | `1` e `mm`                                                                                                                                             |
| `storeId`                | Loja de destino do rascunho                                                                                                                            |
| `source`                 | Loja, planograma e revisão de referência, quando criado por cópia                                                                                      |
| `equipment`              | Nome e geometria com dimensões, módulos e prateleiras. IDs de modelo e alocação, corredor e posição aparecem nos documentos vinculados a uma alocação. |
| `revision`               | Inteiro que começa em 1 e aumenta a cada gravação                                                                                                      |
| `placements`             | Exposições com ID, produto, prateleira, posição horizontal, orientação, frentes, fileiras e pilhas                                                     |
| `placements[].product`   | SKU, nome e dimensões registrados pelo serviço para cada exposição salva                                                                               |

A resposta `PlanogramDraft` reúne o documento e os metadados do planograma. Quando há projeto, a projeção inclui `Planogram.projectId` e a resposta inclui `projectStatus`. O editor lista os produtos ativos da categoria escolhida para rascunhos com estrutura própria. Novas exposições exigem dimensões cadastradas. Exposições gravadas conservam suas medidas quando o cadastro de produto muda.

A lista usa a foto frontal indicada por `Product.imageId`. As prateleiras consultam os vínculos atuais pelo `productId` da exposição salva. Quando a frontal não está vinculada, as duas vistas podem usar outra foto do cadastro. O editor reutiliza `GET /products/{id}/images` e `GET /images/{id}/content?variant=thumbnail` com as permissões da empresa. A miniatura se repete por frente e unidade empilhada na vista frontal. O SKU representa a exposição quando a foto estiver indisponível. A foto é uma projeção visual do cadastro atual, e `DraftWrite` registra a disposição.

`PUT /planograms/{id}/draft` envia a revisão e a lista completa de exposições. A gravação também pode enviar `geometry` com as dimensões e módulos do documento. Em rascunhos vinculados a uma alocação, a edição se aplica à cópia da geometria do planograma. O serviço valida estrutura, posições e referências antes de gravar. `409 STALE_DRAFT` indica revisão concorrente. `422 INVALID_DRAFT_LAYOUT` indica colisão, excesso de largura, altura ou profundidade ou referência a uma prateleira excluída. Um projeto arquivado permite consulta e bloqueia gravações.

A área do desenho é calculada pelas dimensões e posições das gôndolas. Novas gôndolas ampliam a área com rolagem horizontal na escala do zoom selecionado. Duplicar copia somente as medidas e prateleiras com novos IDs. Ao excluir uma gôndola, as seguintes se deslocam para fechar o vão até a gôndola anterior. As exposições das gôndolas movidas conservam suas prateleiras e posições relativas. Arrastar uma exposição altera sua prateleira e posição horizontal como uma única mudança. A edição direta participa do histórico de desfazer e refazer.

Os painéis e o modo foco são estado local do editor. **Ajustar à tela** calcula o zoom a partir da área visível e da geometria em edição no momento do clique. A rodinha altera a escala da vista e o arraste do fundo desloca a rolagem. Zoom, posição da vista e disposição dos painéis ficam fora de `DraftWrite` e do histórico de edição.

Soltar um produto do catálogo escolhe `shelfId` e o ponto de inserção pelo ponteiro. O editor recalcula `x` do novo item e dos vizinhos da prateleira em posições adjacentes na ordem proposta. A inclusão e o deslocamento são validados e confirmados juntos no histórico. Uma inserção inválida conserva a disposição anterior. O botão de adicionar e a troca de prateleira por Propriedades usam o primeiro espaço válido a partir da esquerda. O ajuste horizontal limita `x` ao intervalo entre zero e a largura da prateleira menos a largura da exposição. Ao salvar, a operação envia `DraftWrite` com a revisão e todas as posições resultantes.

Transferir uma exposição pelo desenho escolhe o destino e o índice de inserção pelo ponteiro. O editor altera `shelfId` mantendo ID, produto, medidas registradas, orientação, quantidades e referência de cópia. A prévia reúne o fechamento do vão na origem e a abertura de espaço no destino. A transferência e todos os deslocamentos são validados e confirmados como uma operação do histórico. Cancelar ou rejeitar o encaixe conserva ambas as prateleiras. A gravação envia o conjunto completo em `DraftWrite.placements`.

A seleção múltipla guarda os IDs localmente no editor. A transferência de um grupo ordena as exposições pela posição visual de origem e as insere consecutivamente no destino. O editor valida o destino e todas as origens depois de fechar os vãos. A operação preserva os IDs e dados de cada exposição, além dos itens de outras prateleiras. Rejeitar ou cancelar a transferência conserva a disposição inteira. A gravação usa o mesmo `DraftWrite.placements` com as posições finais e a revisão atual.

Shift+clique seleciona o intervalo inclusivo entre a âncora e o produto escolhido, usando a mesma ordem visual das operações em grupo. A âncora permanece durante os ajustes com Shift; um clique simples ou com Ctrl define uma nova âncora. Ctrl+Shift+clique acrescenta o intervalo aos IDs já selecionados. Seleção e âncora são estado local e não alteram `DraftWrite` nem o histórico.

As teclas numéricas de 1 a 9 definem `facings` como valor absoluto em todas as exposições selecionadas. O editor conserva IDs, prateleiras, produtos, orientações, fileiras, pilhas e referências de cópia. Em cada prateleira afetada, a primeira exposição com mudança de frentes conserva sua posição inicial e as seguintes são alinhadas em posições adjacentes usando todas as novas larguras. Os itens anteriores e os de prateleiras sem alteração conservam suas posições. O cálculo da disposição final é independente da ordem da seleção e não valida estados intermediários. O documento inteiro passa pela validação antes de uma única etapa do histórico; uma recusa conserva todas as frentes e posições. A gravação envia o mesmo `DraftWrite.placements` com as frentes e posições finais. Campos de formulário e teclas com modificadores não acionam esse atalho.

ArrowRight e ArrowLeft sem modificadores ajustam `facings` em +1 ou -1 para cada exposição selecionada, a partir da própria contagem. Cada valor é limitado ao intervalo de 1 a `maxPlacementCount` (100); os itens no limite conservam sua quantidade. O ajuste usa o mesmo cálculo conjunto e a mesma validação das teclas numéricas. Cada evento aceito, inclusive a repetição ao segurar a seta, é confirmado em uma etapa do histórico. Se nenhum valor mudar ou a disposição for recusada, o histórico é conservado. Uma prévia de arraste é cancelada antes do ajuste. Shift+ArrowLeft e Shift+ArrowRight no produto focado mantêm o deslocamento horizontal de 10 mm e não alteram frentes. A gravação continua usando `DraftWrite.placements`.

Reordenar pelo arraste na própria prateleira recalcula `x` de todos os seus itens na nova ordem, em posições adjacentes a partir de zero. IDs, produtos, medidas registradas, orientação e quantidades acompanham cada exposição. A prévia mostra a disposição proposta e o encaixe é validado antes de confirmar o conjunto em uma única etapa do histórico. O cancelamento ou uma disposição inválida conserva o documento anterior. `DraftWrite.placements` inclui todas as posições resultantes na gravação.

Ao remover ou transferir uma exposição, o editor recalcula `x` dos itens à direita na prateleira de origem. O primeiro encosta na exposição anterior ou em zero e os seguintes ocupam posições adjacentes, na mesma ordem horizontal. As larguras consideram orientação e frentes. A remoção ou transferência e o fechamento do espaço são validados e registrados juntos no histórico. Uma transferência rejeitada conserva a disposição anterior. `DraftWrite.placements` envia todas as posições resultantes para validação e gravação pelo serviço.

Delete remove todas as exposições cujos IDs estão na seleção ativa, inclusive quando pertencem a prateleiras ou gôndolas diferentes. O editor fecha os vãos a partir da primeira posição removida de cada prateleira e valida o conjunto antes de confirmar uma única operação no histórico. Os itens restantes conservam IDs e metadados. A gravação usa o mesmo `DraftWrite.placements`, omitindo os IDs excluídos e incluindo as posições finais dos restantes. Desfazer restaura os itens, as posições e a seleção; refazer reaplica a exclusão inteira. O foco volta à área gráfica após a exclusão, e o atalho é ignorado em campos de formulário e diálogos.

Ao copiar uma prateleira, o editor registra as exposições, posições relativas, orientações e quantidades. A colagem aplica a disposição inteira em uma prateleira de destino quando todos os itens cabem. Uma cópia individual para a mesma prateleira pode ocupar o primeiro espaço livre. A validação de colisão, altura, profundidade e largura permanece na edição e na gravação. `DraftWrite.placements[].copiedFrom` pode apontar para a exposição salva no mesmo documento que fornece as dimensões registradas do produto. O conteúdo copiado é temporário no editor.

Copiar uma seleção múltipla captura os dados das exposições em ordem visual, independentemente da ordem dos cliques. Colar o grupo cria novos IDs e insere os blocos consecutivamente no início da prateleira selecionada ou antes do primeiro produto selecionado no destino. Os vizinhos são alinhados em posições adjacentes, considerando orientação e frentes. As origens permanecem intactas. A validação abrange o grupo e os vizinhos antes de uma única operação do histórico; a recusa conserva toda a disposição e a área de transferência. As cópias ficam selecionadas após a colagem. `DraftWrite` mantém o contrato existente, com `copiedFrom` por exposição quando aplicável e todas as posições finais. Seleção e área de transferência ficam apenas na memória da instância do editor.

Ctrl+X registra os IDs selecionados em ordem visual na área de transferência como um recorte pendente. A marcação não altera o documento nem o histórico. Ctrl+V move esses mesmos IDs para o início da prateleira escolhida ou antes do primeiro produto selecionado do destino, excluindo os IDs do recorte ao calcular o índice. A operação conserva os dados atuais das exposições, fecha os vãos nas origens, abre espaço no destino e valida toda a disposição antes de confirmar uma única etapa do histórico. A colagem válida consome o recorte; a recusa por falta de espaço mantém os produtos e permite escolher outro destino. Esc ou Cancelar recorte limpa a marcação. Ctrl+C substitui o recorte por uma cópia. Se algum ID não existir mais, a colagem inteira é recusada e o recorte é cancelado, sem recriar ou mover parcialmente os itens. `DraftWrite.placements` segue enviando os mesmos IDs com as posições finais, sem uma operação de recorte adicional na API.

## Ações em planogramas existentes

Um rascunho salvo abre no editor com a revisão atual. `POST /planograms/{id}/duplicate` recebe o nome da cópia e a revisão de origem, cria um rascunho independente na mesma loja ativa e abre o editor. `POST /planograms/{id}/reopen` recebe a revisão aprovada, avança a versão e abre para edição o mesmo planograma. `DELETE /planograms/{id}?revision={revision}` exclui rascunhos e aprovados com documento salvo da lista da loja após confirmação. Pendências de aprovação, documentos publicados e projetos arquivados restringem a edição e a exclusão. O histórico de decisões conserva as disposições enviadas.

## Exportação em PDF

O editor oferece o download em A4 a perfis com `PLANOGRAM_EXPORT`. O navegador usa a estrutura e as exposições em edição no momento do clique, com identificação de loja, versão e revisão. As alterações locais recebem identificação no cabeçalho. A paginação mantém uma escala comum e divide o desenho entre gôndolas inteiras. O motor usa as mesmas coordenadas da vista frontal para posicionar as fotos. A leitura das imagens reutiliza as permissões e os endpoints do catálogo. O SKU identifica as exposições sem foto. O PDF é montado no navegador com os dados autorizados da sessão.

A lista de montagem vem depois das vistas frontais e inclui nome, SKU e total de frentes de cada produto por prateleira ocupada. As gôndolas aparecem da esquerda para a direita, as prateleiras de cima para baixo e os produtos na ordem da primeira exposição na prateleira. O total soma as frentes das exposições do mesmo produto com o mesmo SKU naquela prateleira. As páginas de continuação repetem a gôndola, a prateleira e os títulos das colunas.

Os documentos anteriores vinculados a uma alocação conservam os IDs de equipamento e alocação de origem. O cadastro por `assignmentId` continua disponível para clientes anteriores.

Os limites atuais são 500 exposições por rascunho e até 100 frentes, fileiras ou unidades empilhadas por exposição. A posição `x` parte da esquerda da prateleira em milímetros. Na orientação `90`, largura e profundidade da embalagem trocam de eixo. O serviço estabiliza os dados da geometria na criação e as medidas do produto na primeira gravação de cada exposição.

## Aprovação do planograma

`POST /planograms/{id}/approvals` recebe a revisão salva com pelo menos uma exposição. O serviço registra a disposição, a loja, o autor e a data de envio e muda o planograma para `review`. O editor fica disponível para consulta enquanto há uma decisão pendente.

`GET /approvals` retorna pendentes ou concluídas. `GET /approvals/{id}` inclui a cópia do documento examinado. A decisão `approved` conclui a solicitação com o planograma aprovado. A decisão `returned` exige comentário e reabre o rascunho. Enviar ou decidir avança a revisão do rascunho. Cada envio preserva seu documento e sua decisão no histórico.

Os mocks permitem testar a fila e as decisões com a gestora ou com contas separadas. A API definitiva deve validar permissões, transições, autoria e escopo da loja.

## Proposta anterior de versões e publicação

| Campo                                   | Formato proposto                                                      |
| --------------------------------------- | --------------------------------------------------------------------- |
| `schemaVersion`                         | inteiro usado em validação e migração de documentos                   |
| `planogramId`, `versionId`, `fixtureId` | IDs opacos no contexto da empresa                                     |
| `units`                                 | constante `mm`                                                        |
| `modules`                               | módulos com dimensões, posição, prateleiras e limites                 |
| `placements`                            | produto, prateleira, posição, rotação, frentes, profundidade e pilhas |
| `annotations`                           | textos e elementos de comunicação visual em estruturas declarativas   |
| `productReferences`                     | IDs e snapshot das dimensões e imagens necessárias para reprodução    |
| `revision`                              | revisão concorrente retornada pelo servidor                           |

Imagens e anexos serão referências a arquivos autorizados. O JSON validado será a entrada para indicadores, exportações e versões publicadas imutáveis. O contrato de versão acrescentará anotações e referências autorizadas de imagens conforme as necessidades desses fluxos.
