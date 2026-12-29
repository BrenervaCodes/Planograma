# Decisões técnicas

## Integração com a API Go

- O frontend fala com a API pela mesma origem: em desenvolvimento, o Vite repassa `/api` quando os mocks estão desligados. O cookie de sessão continua `HttpOnly` e `SameSite=Strict`, sem configuração de CORS. Em hospedagem, o mesmo encaminhamento de `/api` vale para `dist/`.
- O botão **Preencher acesso de demonstração** aparece no login com API em desenvolvimento. Com mocks o login é livre. O build de produção remove o botão e os dados de demonstração.
- Na instalação Windows preparada, `npm run dev` usa as ferramentas e o banco da pasta privada `tmp/local-api`. Aplica apenas migrações pendentes e mantém o reset desativado. Os testes do navegador usam comandos separados para evitar alterações nessa base. A instalação manual em outros ambientes usa `npm run dev:web`.
- Os testes Playwright rodam nos dois modos por `e2e/support.ts`. Contra a API, cada teste recria a demonstração em um banco próprio (`POST /api/_dev/reset`, disponível só no build de desenvolvimento da API) e entra como a gestora, o que equivale à sessão automática dos mocks.
- Os testes desligam a tela cheia nativa do navegador. O editor tem tela cheia própria e só pede a nativa quando o navegador a oferece; o Chromium headless recente a concede, e com a janela em tela cheia o Playwright não consegue redimensionar a página. O comportamento da aplicação não mudou.

## Compartilhamento temporário das duas branches

- O usuário autorizou o acesso público às demonstrações de `homologacao` e `main`. Cada branch usa uma porta e uma cópia de frontend separadas, com os hostnames exatos dos túneis permitidos no Vite e escuta local em `127.0.0.1`.
- As cópias de desenvolvimento usam dados fictícios voláteis e uma lista restrita de arquivos. O repositório completo, os arquivos do backend, os ambientes locais e os backups não fazem parte das raízes servidas. O build de produção e seus contratos permanecem inalterados.
- As prévias são snapshots locais, atualizados ao reiniciar o auxiliar da sessão, e dependem do computador e do VS Code ativos. A `main` tem seu próprio worktree para executar simultaneamente com a `homologacao` do workspace principal. O aviso inicial do Dev Tunnels é mantido para o visitante confirmar o acesso.

## Conexão única e branch de homologação

- Por solicitação do usuário, o remoto `projeto-anterior` foi removido desta cópia local. Apenas `origin`, em `BrenervaCodes/Planograma`, permanece configurado. O repositório anterior no GitHub não foi alterado.
- A branch `homologacao` do Planograma parte da `main` atual e acompanha `origin/homologacao`. A antiga branch local pertencia ao repositório anterior e teve seu histórico guardado em `tmp/antes-de-remover-remoto-antigo.bundle`, validado antes da atualização.
- O ajuste não altera a aplicação, as três pastas preservadas ou o workflow manual. A documentação e os vínculos Git foram conferidos; as verificações funcionais da revisão `44eaeff` continuam aplicáveis ao código inalterado.

## Novo repositório Planograma

- O destino principal passa a ser `BrenervaCodes/Planograma`, em `origin`, por solicitação do usuário. A `main` contém o frontend React e TypeScript já validado, as três pastas preservadas e o histórico existente.
- Na migração inicial, o remoto anterior foi renomeado localmente para `projeto-anterior`, preservando a referência e o vínculo da branch antiga `homologacao`. Essa conexão foi removida posteriormente, conforme a decisão acima. O conteúdo publicado no repositório anterior foi mantido.
- A troca altera apenas os remotos, o vínculo da `main` e a documentação. O backend, o workflow manual e o comportamento do frontend permanecem iguais à revisão `44eaeff`.

## Substituição do frontend no GitHub

- A versão React e TypeScript deste workspace substitui o frontend anterior na raiz de `BrenervaCodes/Projeto_Planograma`, em um commit sobre a `main` existente. O histórico remoto é preservado, sem envio forçado.
- `backend/`, `docs/superpowers/plans/` e `.github/workflows/` são copiados integralmente da revisão `b91f3a7d461a8db3103db97d26c6d4d2d36b8572`, sem alterações. O plano preservado descreve a versão anterior; a integração com os contratos do frontend atual continua pendente.
- A configuração do VS Code usa a descoberta do Git instalado, removendo a dependência do caminho absoluto do computador anterior. A autoria do Git é configurada apenas neste repositório, usando a identidade de Breno Morais já presente no histórico.
- Dependências, builds, relatórios, arquivos de ambiente locais e `tmp/` ficam fora do versionamento. Uma cópia local do histórico anterior fica em `tmp/github-antes-da-substituicao.bundle`.

## Escopo simplificado

- O menu concentra os fluxos de criar e aprovar planogramas, cadastrar lojas, importar produtos e consultar as permissões do próprio perfil. Equipamentos são acessados pelo fluxo de lojas e o projeto é opcional no cadastro do planograma.
- Uma aprovação referencia o documento salvo no momento do envio. A devolução exige motivo e abre uma nova revisão do rascunho. Cada decisão permanece consultável em Concluídas.

## Fundação

- React, TypeScript strict, Vite e React Router permitem que cada domínio amadureça separadamente. A pasta inicial estava vazia e a implementação seguiu o modelo de módulos por domínio do briefing.
- O nome de apresentação passa a ser **Gondora**, com a identidade verde preservada no login, na marca do workspace, no título do navegador e nos metadados de PDF. Identificadores técnicos, dados e histórico anteriores permanecem compatíveis.
- A demonstração começa pelo login da Gondora. Os blocos de e-mail e senha aceitam qualquer conteúdo, sem transmitir os valores, e a entrada usa uma sessão fictícia de gestora. A opção `VITE_DEMO_AUTO_START=true` permite iniciar diretamente no workspace para manutenção. A sessão é volátil no mock.
- Criar cadastro e recuperar senha são blocos navegáveis de demonstração. O cadastro contém nome, empresa, e-mail, senha e confirmação de senha, com visibilidade independente das senhas. A interface exige os cinco campos preenchidos, formato de e-mail válido e igualdade exata das senhas, com mensagens por campo e foco no primeiro erro. Valores só com espaços são recusados. São validações locais de UX; após validar, o formulário é limpo e o usuário volta ao login com uma confirmação de sucesso demonstrativo, sem requisição, conta, empresa ou sessão. Somente um sinal booleano passa pela navegação e é consumido no login; a mensagem não reaparece ao recarregar. O login demonstrativo continua livre e abre a sessão apenas ao clicar em Entrar.
- A recuperação demonstrativa compartilha a validação local de e-mail com o cadastro: endereço obrigatório, formato válido e mensagem acessível junto ao campo. Após validar, limpa o endereço e leva o foco à confirmação de sucesso, informando que nenhum e-mail foi enviado. O link Voltar ao login permanece disponível; reabrir a recuperação começa com o campo vazio. Não há chamada de API, consulta de conta, armazenamento do endereço ou mudança de sessão. O frontend não acrescenta processamento de contas ou integração de e-mail ao backend.
- A confirmação da recuperação oferece Testar redefinição. Essa tela demonstrativa também pode ser aberta diretamente, sem token ou conta. Nova senha e confirmação são obrigatórias e precisam coincidir exatamente; valores só com espaços são recusados, e mudar a senha revalida a confirmação. Após validar, os campos são limpos e o usuário volta ao login com uma confirmação temporária de sucesso demonstrativo. Somente um sinal booleano passa pela navegação; senhas não são enviadas, salvas ou alteradas. Não há requisição ou abertura de sessão. As regras e a operação definitiva de redefinição continuam no backend.
- TanStack Query é a fonte de estado remoto. Zustand guarda sessão, contexto de lojas e navegação. Mudanças de empresa limpam endereço de cache antes de renderizar a empresa seguinte.
- Consultas operacionais básicas e o cadastro de lojas foram antecipados para validar a fundação com operações reais de interface. Módulos planejados no menu são identificados como indisponíveis.
- O painel usa Recharts para as séries interativas, um gráfico de distribuição com CSS e uma legenda textual. Os filtros e os indicadores são obtidos por serviço, inclusive em demonstração.

## Editor

- A primeira versão usa HTML e CSS com foco nativo e área gráfica em escala. O motor e o documento são independentes da renderização. A adoção de Canvas e React Konva pode ser reavaliada com seleção múltipla, exportação e medições de desempenho. [Motor de planogramas](PLANOGRAM_ENGINE.md).
- A loja selecionada na lista é o destino do rascunho. A loja de referência serve para escolher uma revisão com estrutura salva na mesma categoria. A cópia ganha sua própria estrutura e exposições. O histórico anterior registra alocações quando o documento foi criado por esse caminho.
- A categoria do planograma vem do catálogo ativo. A criação de categorias a partir do CSV é explícita e ocorre na confirmação das linhas válidas.
- Os vínculos de lojas do projeto são explícitos. Incluir lojas pelos clusters copia os membros ativos, e editar a composição do cluster segue seu próprio fluxo. Duplicar copia o cadastro do projeto para uma nova ficha em estado Planejado. Arquivar bloqueia novas edições dos rascunhos e preserva sua consulta.

## Estrutura operacional

- Um cluster tem critério descritivo e uma composição explícita. A troca da composição é atômica no mock e exige a revisão carregada no formulário. A loja expõe seus vínculos na leitura. A edição do cadastro da loja preserva esses vínculos.
- A consulta de detalhe reutiliza as coleções de planogramas e publicações limitadas à unidade. As demais abas consultam projeções específicas paginadas para evitar carregar sete domínios na entrada da página.
- Catálogo e modelos de equipamento vivem na empresa. Alocações e sortimento vivem na loja e referenciam os IDs da empresa. Alterações de cadastro aparecem nas consultas correspondentes sem duplicar as entidades de catálogo no mock.
- O equipamento usa vista frontal em CSS e medidas em milímetros. A validação converte medidas para centésimos de milímetro para comparar limites e colisões. O modelo legado recebe uma geometria inicial calculada a partir das dimensões e do total de prateleiras. A primeira gravação torna as peças explícitas e o total passa a ser derivado delas.
- A alocação é editada na aba da loja. Corredor e posição identificam um local ocupado por alocação ativa. A inativação libera esse local e preserva o vínculo. O indicador de equipamentos conta alocações com modelo e vínculo ativos.
- A importação CSV valida uma revisão por vez, usa os mesmos esquemas do cadastro de produtos e reaproveita o SKU para inserção ou atualização. A decisão de importar linhas válidas é explícita e o histórico mantém a contagem e os erros das linhas ignoradas.
- A central de consultas usa um pedido declarativo por fonte. Os mocks aplicam escopo, campos autorizados, filtros, ordenação e paginação antes de devolver as colunas selecionadas. As configurações ficam em memória durante a navegação entre fontes.
- Categorias têm ID estável no cadastro e mantêm compatibilidade com o nome usado pelos contratos de produto. A renomeação atualiza as projeções nos mocks. A inativação preserva vínculos atuais e restringe os novos.
- As imagens são binários autenticados por empresa, com metadados separados. A associação permite uma imagem por posição no produto e mantém `imageId` como projeção frontal. Prévia, arquivamento e vínculo usam endpoints próprios.

## Gerenciamento de planogramas na loja

O novo modelo começa com uma gôndola de 1.300 × 1.800 × 450 mm e cinco prateleiras. O editor calcula a área a partir da estrutura e exibe as medidas da seleção ao lado do desenho. Duplicar uma gôndola copia somente sua geometria. O editor confirma exclusões de gôndolas ou prateleiras com produtos e registra as alterações no histórico de edição.

A escala da vista frontal depende do zoom, com 430 px de altura para uma gôndola de 1.800 mm em 100%. A largura do desenho cresce com os módulos. Excluir uma gôndola fecha o vão até a anterior e desloca as seguintes em conjunto, conservando o espaçamento entre elas e a disposição dos produtos.

O editor compartilha o layout compacto entre a tela normal e a tela cheia. Em ambas, **Propriedades** sobrepõe o desenho sob demanda, **Modo foco** recolhe os painéis, e **Ajustar à tela** calcula o zoom a partir da área disponível no momento do clique. Em larguras estreitas, **Produtos** abre o catálogo abaixo do desenho para permitir o arraste. As gôndolas ficam centralizadas nos eixos em que há espaço livre. O editor valida o encaixe durante as edições e o serviço valida a disposição ao gravar.

A rodinha sobre a vista frontal altera o zoom do editor e usa o cursor como âncora dentro dos limites de rolagem. O arraste do fundo com o botão esquerdo desloca a área visível nos dois eixos. Os produtos e as alças de gôndola conservam seus próprios gestos de edição. A rolagem por toque e os atalhos de zoom do navegador seguem disponíveis.

A cópia de exposições e prateleiras usa uma área de transferência em memória no editor. A colagem de uma prateleira preserva as posições relativas e valida todo o conjunto antes de alterar a disposição. O arraste de produtos usa a escala do desenho e a prateleira sob o ponteiro. A geometria continua independente do zoom e do modo de tela cheia.

O arraste do catálogo e a transferência pelo desenho usam o ponteiro para escolher a prateleira e a inserção antes ou depois dos vizinhos pelo meio de cada bloco. A reordenação na própria prateleira usa o mesmo critério. Os itens se alinham a partir da esquerda na ordem proposta, considerando orientação e frentes. Na transferência, a prévia também fecha o vão na origem e conserva a identidade e os dados do bloco movido. A disposição completa é validada antes de confirmar a operação. Esc cancela o arraste. O botão de adicionar e a troca de prateleira por Propriedades buscam o primeiro espaço válido a partir da esquerda. A lista oferece uma alça para arraste por toque e o botão de adicionar para uso por teclado.

Remover ou transferir uma exposição fecha o espaço da prateleira de origem. A partir da posição liberada, os produtos seguem a ordem horizontal e encostam no produto anterior ou na borda esquerda. O cálculo usa as medidas registradas, a orientação e as frentes em centésimos de milímetro. A alteração completa passa pela validação antes de entrar em uma única etapa do histórico. O deslocamento recebe uma animação curta que respeita a preferência por movimento reduzido.

Ctrl+clique e Cmd+clique alternam os produtos da seleção. Arrastar um selecionado mantém o grupo, com ordem definida pelas gôndolas da esquerda para a direita, prateleiras de cima para baixo e posições da esquerda para a direita. A transferência insere os blocos juntos no destino e fecha os vãos nas origens. O conjunto completo é validado antes de uma única alteração no histórico. A seleção fica na memória do editor e acompanha os IDs das exposições.

Shift+clique usa uma âncora estável para selecionar um intervalo inclusivo na ordem visual, inclusive entre prateleiras. Um novo Shift+clique ajusta o intervalo mantendo a âncora. Ctrl+Shift+clique acrescenta o intervalo à seleção. O gesto com modificador seleciona sem iniciar arraste. A âncora e a seleção são locais e não sujam o rascunho.

As teclas de 1 a 9 definem o mesmo total de frentes em todos os produtos selecionados, inclusive em prateleiras diferentes. Cada prateleira é recalculada a partir da primeira exposição com mudança de frentes, preservando sua posição e a ordem dos produtos. Todas as larguras novas são consideradas antes de validar, permitindo aumentos e reduções simultâneos. O documento completo é confirmado como uma única etapa do histórico. Se qualquer prateleira não comportar a disposição, toda a alteração é recusada. Repetir o valor já aplicado não cria uma etapa no histórico. O atalho ignora campos de formulário, modificadores e repetição automática da tecla. A configuração detalhada segue disponível em Propriedades.

As setas horizontais sem modificadores ajustam frentes em vez da posição do produto: direita acrescenta uma e esquerda retira uma de cada selecionado. O cálculo parte das contagens individuais e respeita o mínimo de uma e o limite de 100 por exposição. A repetição da seta mantém o ajuste contínuo por eventos; cada alteração aceita entra no histórico. A validação e o reposicionamento dos vizinhos são compartilhados com o ajuste numérico. Um grupo sem mudança de quantidade não cria etapa no histórico. O deslocamento horizontal por teclado permanece em Shift+seta no produto focado, em passos de 10 mm. Os controles de módulos e prateleiras mantêm seus próprios atalhos.

Os atalhos Modelos de equipamento foram retirados da lista de lojas e da aba de equipamentos da loja, pois o serviço não integra a oferta atual. Os endereços anteriores e os dados existentes continuam disponíveis para compatibilidade.

Ctrl+C e Cmd+C capturam a seleção múltipla na mesma ordem visual usada no arraste. A colagem insere o grupo no início da prateleira escolhida ou antes do primeiro produto selecionado no destino, com novos IDs, conservando os dados capturados e as origens. Os vizinhos abrem espaço e o conjunto passa pela validação antes de entrar no histórico. As cópias ficam selecionadas para permitir arraste ou nova cópia. Colagens repetidas recebem IDs independentes e mantêm o grupo anterior inteiro. A cópia de uma prateleira inteira continua preservando suas posições relativas.

Delete aplica a exclusão à seleção inteira e fecha os vãos em todas as prateleiras afetadas. O editor registra a remoção e os deslocamentos em uma única etapa reversível, mantendo IDs e dados dos restantes. Desfazer também recupera a seleção original. A ação reutiliza a validação do documento e retorna o foco ao desenho. Um arraste em curso é cancelado antes de excluir a seleção. Delete dentro de um campo ou diálogo mantém o comportamento desse controle; a exclusão de uma estrutura selecionada segue o fluxo existente.

O recorte por Ctrl+X ou Cmd+X fica pendente até a colagem, com IDs em ordem visual, contorno tracejado e cancelamento explícito. Essa escolha permite validar a origem e o destino juntos e evita remover produtos antes de saber se cabem. A colagem reutiliza a transferência de grupo, preserva IDs e dados atuais e consome o recorte somente após confirmar o movimento. Desfazer/refazer trata o movimento inteiro como uma operação; a área de transferência permanece fora do histórico. Produtos removidos após o recorte tornam a colagem inválida, sem recuperação de cópias antigas ou movimento parcial. Copiar substitui o recorte pendente. Os atalhos conservam o comportamento dos campos de formulário e cancelam uma prévia de arraste antes de recortar ou colar.

As fotos do planograma vêm do vínculo atual no catálogo. A miniatura frontal tem prioridade e os outros ângulos servem para produtos cujo cadastro tem foto apenas em outra posição. O editor carrega as miniaturas perto da área visível e reaproveita o cache por empresa e imagem. A disposição mantém suas dimensões registradas e referências ao produto.

A exportação usa o cálculo de posição do editor e gera um PDF no navegador. A divisão em páginas mantém gôndolas inteiras e escala comum. Uma única gôndola estreita usa A4 em retrato e os conjuntos usam A4 em paisagem. A exportação usa o layout atual e identifica alterações locais no cabeçalho. O carregamento das imagens usa a autorização do catálogo e é cancelado quando o contexto da sessão muda.

A lista de montagem segue as vistas frontais e usa páginas A4 em retrato. Nome, SKU e frentes vêm das exposições do mesmo documento. Exposições repetidas do mesmo produto e SKU na mesma prateleira são somadas em uma linha. As prateleiras aparecem na ordem visual de cima para baixo.

O detalhe permite duplicar um documento salvo para a mesma loja ativa, editar rascunhos e reabrir um aprovado em nova versão. A exclusão é autorizada com `PLANOGRAM_DELETE`, confirmação, revisão e status compatível. As decisões de aprovação conservam documentos imutáveis para consulta. O servidor é responsável por aplicar essas regras na integração real.
