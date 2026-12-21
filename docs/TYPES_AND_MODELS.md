# Modelos e tipos

| Modelo em uso | Responsabilidade                                                                             |
| ------------- | -------------------------------------------------------------------------------------------- |
| `Session`     | identidade e vínculos com empresa, papel e permissões por vínculo                            |
| `Workspace`   | lojas e opções autorizadas usadas nos filtros do workspace                                   |
| `Store`       | código ERP, identificação comercial, região, formato, área, responsável, situação e clusters |
| `Planogram`   | projeção de consulta com versão atual e lojas vinculadas                                     |
| `Publication` | versão publicada, destinos, prazo, estado agregado e percentual de execução                  |
| `Activity`    | registro resumido com data, tipo, descrição, leitura e destino opcional                      |
| `Dashboard`   | métricas, séries, distribuição, registros recentes e itens de atenção                        |
| `Page<T>`     | itens paginados, tamanho da página, página corrente e total                                  |

Um `Planogram` de consulta carrega metadados e pode referenciar um projeto. O editor carrega o documento separado. Usuários e recursos serão identificados por IDs estáveis. Integrações futuras devem usar IDs para categorias, responsáveis e regionais, inclusive onde a demonstração usa nomes. [Documento de planograma](PLANOGRAM_SCHEMA.md).

## Projetos e rascunhos da Fase 3

| Modelo                            | Finalidade                                                                        |
| --------------------------------- | --------------------------------------------------------------------------------- |
| `ProjectFields`, `Project`        | Cadastro, escopo, responsáveis, datas e revisão do projeto                        |
| `DraftCreate`, `DraftWrite`       | Criação vinculada à alocação e gravação completa das exposições                   |
| `PlanogramDraft`, `DraftDocument` | Metadados, situação do projeto, documento em milímetros e revisão                 |
| `DraftEquipment`, `Placement`     | Geometria registrada do equipamento e produto exposto com coordenadas e dimensões |

## Modelos operacionais da Fase 2

| Modelo                                      | Finalidade                                                                                             |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `StoreFields`                               | Dados editáveis da loja. O vínculo de cluster vem na projeção de leitura `Store`                       |
| `ClusterFields`, `Cluster`, `ClusterUpdate` | Critério descritivo, composição explícita, revisão e data da atualização                               |
| `Product`, `ProductFields`                  | Produto da empresa com SKU, GTIN opcional, categoria, marca, fornecedor, unidade e dimensões opcionais |
| `Fixture`, `FixtureFields`                  | Modelo de equipamento com dimensões e quantidade de prateleiras                                        |
| `StoreFixture`, `AssortmentItem`            | Alocação física e sortimento por loja, com identidade do equipamento ou SKU relacionado                |
| `StoreExecution`, `StoreIndicators`         | Projeções de execução individual e indicadores agregados daquela unidade                               |

Esses tipos vivem em `src/contracts/workspace.ts` e `src/contracts/operations.ts`. Uma execução sem conclusão usa `completedAt: null`. A tabela de publicações mantém o estado agregado da publicação. A baixa individual da loja aparece na aba Execuções.

## Geometria e alocação de equipamentos

| Modelo                                    | Finalidade                                                                                    |
| ----------------------------------------- | --------------------------------------------------------------------------------------------- |
| `FixtureGeometry`, `FixtureGeometryWrite` | Dimensões externas, lista de módulos, estado da configuração e revisão de gravação            |
| `FixtureModule`, `FixtureShelf`           | Peças identificadas com posição e medidas em milímetros, e capacidade opcional por prateleira |
| `StoreFixture`, `StoreFixtureFields`      | Alocação por corredor e posição, projeção atual do modelo e situações independentes           |

A projeção de `Fixture` pode indicar que a quantidade de prateleiras já é derivada da geometria. [Regras de geometria e localização](FIXTURE_GEOMETRY.md).

## Importação CSV

| Modelo                        | Finalidade                                                        |
| ----------------------------- | ----------------------------------------------------------------- |
| `CsvOptions`, `CsvSample`     | Formato declarado e amostra com a posição física de cada registro |
| `ImportMapping`               | Índices do CSV associados aos campos de produto                   |
| `ImportSummary`, `ImportJob`  | Estado, autoria, datas, resultado gravado e detalhes de um envio  |
| `ImportValidation`            | Revisão e contagens de inserção, atualização e erros previstas    |
| `ImportRow`, `ImportRowError` | Valores lidos e normalizados, ação e erros por campo              |

## Central de consultas

| Modelo                                      | Finalidade                                                                  |
| ------------------------------------------- | --------------------------------------------------------------------------- |
| `QuerySource`, `QueryColumn`                | Fontes de dados e chaves de coluna permitidas                               |
| `QueryFilters`, `QuerySort`, `QueryRequest` | Filtros combinados, ordenação, projeção e paginação declarativas            |
| `QueryOptions`                              | Categorias, marcas, fornecedores e lojas disponíveis para a fonte           |
| `QueryRow`                                  | Chave estável, referências de produto e loja e projeção das colunas pedidas |

## Categorias e biblioteca de imagens

| Modelo                                        | Finalidade                                                                        |
| --------------------------------------------- | --------------------------------------------------------------------------------- |
| `Category`, `CategoryFields`                  | Identidade estável, nome, descrição, situação e projeção de produtos vinculados   |
| `CatalogImage`, `ImageFields`                 | Metadados, formato, tamanho, situação, texto alternativo e quantidade de produtos |
| `ProductImage`, `ImagePosition`, `ImageUsage` | Vínculo por posição, imagem atual do produto e produtos que utilizam um arquivo   |
| `ProductWrite`                                | Gravação de produto com `imageId` opcional para conservar a imagem frontal atual  |
