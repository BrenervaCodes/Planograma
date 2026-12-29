# Endpoints

Os endpoints abaixo descrevem a superfície usada pelo frontend em desenvolvimento. A coluna de acesso representa a permissão funcional. Recursos autenticados devem passar por autorização no servidor.

| Método e caminho                                  | Entrada                                                                   | Resposta                     | Acesso                                                       |
| ------------------------------------------------- | ------------------------------------------------------------------------- | ---------------------------- | ------------------------------------------------------------ |
| `GET /auth/session`                               | cookie                                                                    | `Session`                    | sessão existente                                             |
| `POST /auth/login`                                | `{ email, password }`                                                     | `Session` e cookie           | público                                                      |
| `POST /auth/logout`                               | cookie                                                                    | `204`                        | sessão                                                       |
| `POST /auth/company`                              | `{ companyId }`                                                           | `Session`                    | vínculo com empresa                                          |
| `POST /auth/forgot-password`                      | `{ email }`                                                               | `AuthActionResponse`         | público                                                      |
| `POST /auth/reset-password`, `/auth/first-access` | `{ token, password }`                                                     | `AuthActionResponse`         | desafio válido                                               |
| `POST /auth/verify-email`, `/auth/accept-invite`  | `{ token }`                                                               | `AuthActionResponse`         | desafio válido                                               |
| `POST /auth/mfa`                                  | `{ code }` e desafio/cookie acordado                                      | `AuthActionResponse`         | desafio válido                                               |
| `GET /workspace`                                  | empresa ativa                                                             | `Workspace`                  | membro da empresa                                            |
| `GET /dashboard`                                  | `days`, `storeId`, `region`, `banner`, `cluster`, `category`, `owner`     | `Dashboard`                  | `DASHBOARD_VIEW`                                             |
| `GET /planograms`                                 | paginação, `search`, `status`, `storeId`, `clusterId`                     | `Page<Planogram>`            | `PLANOGRAM_VIEW` e `CLUSTER_VIEW` quando filtrar por cluster |
| `GET /planograms/{id}`                            | ID, `storeId`                                                             | `Planogram`                  | `PLANOGRAM_VIEW`                                             |
| `GET /publications`                               | paginação, `search`, `status`, `storeId`                                  | `Page<Publication>`          | `PUBLICATION_VIEW`                                           |
| `GET /stores`                                     | paginação, `search`, `status`, `storeId`, `region`, `banner`, `clusterId` | `Page<Store>`                | `STORE_VIEW`                                                 |
| `GET /stores/{id}`                                | ID e escopo de lojas                                                      | `Store`, com `clusterIds`    | `STORE_VIEW`                                                 |
| `POST /stores`                                    | `StoreFields`                                                             | `201 Store`                  | `STORE_MANAGE`                                               |
| `PATCH /stores/{id}`                              | `StoreFields`                                                             | `Store`                      | `STORE_MANAGE`                                               |
| `GET /stores/{id}/fixtures`                       | ID, escopo de lojas, paginação, `search`, `status`                        | `Page<StoreFixture>`         | `STORE_VIEW` + `FIXTURE_VIEW`                                |
| `POST /stores/{id}/fixtures`                      | Escopo de lojas e `StoreFixtureFields`                                    | `201 StoreFixture`           | `STORE_VIEW` + `FIXTURE_VIEW` + `STORE_MANAGE`               |
| `PATCH /stores/{id}/fixtures/{assignmentId}`      | Escopo de lojas, `StoreFixtureFields` e `revision`                        | `StoreFixture`               | `STORE_VIEW` + `FIXTURE_VIEW` + `STORE_MANAGE`               |
| `GET /stores/{id}/assortment`                     | ID, escopo de lojas, paginação, `search`, `status`, `category`            | `Page<AssortmentItem>`       | `STORE_VIEW` + `PRODUCT_VIEW`                                |
| `GET /stores/{id}/executions`                     | ID, escopo de lojas, paginação, `search`, `status`                        | `Page<StoreExecution>`       | `STORE_VIEW` + `EXECUTION_VIEW`                              |
| `GET /stores/{id}/indicators`                     | ID e escopo de lojas                                                      | `StoreIndicators`            | `STORE_VIEW` + `DASHBOARD_VIEW`                              |
| `GET /clusters`                                   | paginação, `search`, `basis`                                              | `Page<Cluster>`              | `CLUSTER_VIEW`                                               |
| `GET /clusters/{id}`                              | ID                                                                        | `Cluster`                    | `CLUSTER_VIEW`                                               |
| `POST /clusters`                                  | `ClusterFields`                                                           | `201 Cluster`                | `CLUSTER_MANAGE` + `STORE_VIEW`                              |
| `PATCH /clusters/{id}`                            | `ClusterFields` + `revision`                                              | `Cluster` com nova revisão   | `CLUSTER_MANAGE` + `STORE_VIEW`                              |
| `GET /products`, `GET /products/{id}`             | paginação, `search`, `status`, `category` na lista, ID no detalhe         | `Page<Product>` ou `Product` | `PRODUCT_VIEW`                                               |
| `POST /products`, `PATCH /products/{id}`          | `ProductWrite`                                                            | `201 Product` ou `Product`   | `PRODUCT_EDIT`                                               |
| `GET /fixtures`, `GET /fixtures/{id}`             | paginação, `search`, `status`, `type` na lista, ID no detalhe             | `Page<Fixture>` ou `Fixture` | `FIXTURE_VIEW`                                               |
| `POST /fixtures`, `PATCH /fixtures/{id}`          | `FixtureFields`                                                           | `201 Fixture` ou `Fixture`   | `FIXTURE_MANAGE`                                             |
| `GET /fixtures/{id}/geometry`                     | ID do modelo                                                              | `FixtureGeometry`            | `FIXTURE_VIEW`                                               |
| `PATCH /fixtures/{id}/geometry`                   | ID e `FixtureGeometryWrite`                                               | `FixtureGeometry`            | `FIXTURE_VIEW` + `FIXTURE_MANAGE`                            |
| `GET /notifications`                              | empresa                                                                   | `Activity[]`                 | membro da empresa, escopo do destinatário                    |
| `PATCH /notifications/{id}/read`                  | ID                                                                        | `204`                        | destinatário                                                 |
| `PATCH /notifications/read-all`                   | empresa                                                                   | `204`                        | destinatário                                                 |

`GET /stores` usa `active` ou `inactive`. Planogramas usam `draft`, `review`, `approved`, `published` ou `executed`. Publicações usam `scheduled`, `active` ou `closed`. Um código ERP duplicado retorna `409`. Consulte o contrato de erros e os endpoints futuros em [BACKEND_REQUIREMENTS.md](BACKEND_REQUIREMENTS.md).

Veja as unidades, as revisões e as regras de localização no [contrato de geometria e alocação](FIXTURE_GEOMETRY.md).

## Projetos e editor

| Método e caminho                         | Entrada                                                     | Resposta                                        | Acesso                                                                                            |
| ---------------------------------------- | ----------------------------------------------------------- | ----------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| `GET /projects`                          | Seleção de lojas, paginação, `search`, `status`             | `Page<Project>`                                 | `PROJECT_VIEW` + `STORE_VIEW`                                                                     |
| `GET /projects/{id}`                     | ID e seleção de lojas                                       | `Project`                                       | `PROJECT_VIEW` + `STORE_VIEW`                                                                     |
| `POST /projects`, `PATCH /projects/{id}` | `ProjectFields`, com `revision` na edição                   | `201 Project` ou `Project`                      | `PROJECT_VIEW` + `STORE_VIEW` + `PROJECT_MANAGE`, e `CLUSTER_VIEW` ao alterar vínculos de cluster |
| `GET /planograms?projectId={id}`         | ID do projeto, seleção de lojas e paginação                 | `Page<Planogram>`                               | `PLANOGRAM_VIEW` + `PROJECT_VIEW`                                                                 |
| `GET /planogram-categories`              | Empresa ativa                                               | Categorias ativas presentes nos produtos ativos | Acesso de leitura do editor                                                                       |
| `GET /stores/{id}/planogram-references`  | Loja de referência, categoria, seleção de lojas e paginação | `Page<PlanogramReference>`                      | Acesso de leitura do editor                                                                       |
| `POST /planograms`                       | `DraftCreate` e seleção de lojas                            | `201 PlanogramDraft`                            | Acesso de leitura do editor + `PLANOGRAM_CREATE`                                                  |
| `GET /planograms/{id}/draft`             | ID e seleção de lojas                                       | `PlanogramDraft`                                | `PLANOGRAM_VIEW` + `STORE_VIEW` + `PRODUCT_VIEW`                                                  |
| `PUT /planograms/{id}/draft`             | `DraftWrite` com revisão e seleção de lojas                 | `PlanogramDraft`                                | Acesso de leitura do editor + `PLANOGRAM_EDIT`                                                    |

Na criação, `storeId` identifica a loja de destino. `origin` indica modelo vazio ou uma cópia de planograma salvo, com loja de referência e revisão. Se a referência mudar após a seleção, o serviço retorna `409`. O cadastro anterior por `assignmentId` permanece disponível para clientes com `FIXTURE_VIEW`. [Documento do planograma](PLANOGRAM_SCHEMA.md).

`projectId` é opcional na criação do rascunho. Acesso a rascunhos vinculados a um projeto exige também `PROJECT_VIEW`.

| Ação                              | Entrada                                                   | Resposta                                                 | Permissão adicional à leitura do editor |
| --------------------------------- | --------------------------------------------------------- | -------------------------------------------------------- | --------------------------------------- |
| `POST /planograms/{id}/duplicate` | `DraftDuplicate` com nome da cópia e revisão              | `201 PlanogramDraft` na mesma loja ativa                 | `PLANOGRAM_CREATE`                      |
| `POST /planograms/{id}/reopen`    | Revisão do documento aprovado                             | `200 PlanogramDraft` no mesmo cadastro e com nova versão | `PLANOGRAM_EDIT`                        |
| `DELETE /planograms/{id}`         | `revision` na query, com rascunho ou aprovado como status | `204`                                                    | `PLANOGRAM_DELETE`                      |

## Aprovações

| Método e caminho                  | Entrada                                                               | Resposta                                  | Acesso                                                |
| --------------------------------- | --------------------------------------------------------------------- | ----------------------------------------- | ----------------------------------------------------- |
| `POST /planograms/{id}/approvals` | `revision` do último rascunho salvo, seleção de lojas                 | `201 Approval`                            | Acesso de leitura do rascunho + `PLANOGRAM_EDIT`      |
| `GET /approvals`                  | Paginação, busca, seleção de lojas e `status=pending` ou `completed`  | `Page<Approval>`                          | `PLANOGRAM_VIEW` + `STORE_VIEW` + `PLANOGRAM_APPROVE` |
| `GET /approvals/{id}`             | ID e seleção de lojas                                                 | `ApprovalDetail` com a disposição enviada | `PLANOGRAM_VIEW` + `STORE_VIEW` + `PLANOGRAM_APPROVE` |
| `PATCH /approvals/{id}`           | `decision` com `approved` ou `returned`, `comment` e seleção de lojas | `ApprovalDetail` com a decisão            | `PLANOGRAM_VIEW` + `STORE_VIEW` + `PLANOGRAM_APPROVE` |

Revisão desatualizada e decisão concorrente retornam `409`. O rascunho sem exposições e a devolução sem motivo retornam `422`. [Documento e transições do planograma](PLANOGRAM_SCHEMA.md).

## Importação de produtos

| Método e caminho              | Entrada                                                                               | Resposta                                                         | Acesso                                                                           |
| ----------------------------- | ------------------------------------------------------------------------------------- | ---------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| `GET /imports`                | paginação, `search` por arquivo ou autor, `status`                                    | `Page<ImportSummary>`                                            | `IMPORT_VIEW`                                                                    |
| `POST /imports`               | `multipart/form-data` com `type=products`, `file`, `delimiter`, `decimal`, `encoding` | `201 ImportJob`                                                  | `IMPORT_VIEW` + `IMPORT_CREATE`                                                  |
| `GET /imports/{id}`           | ID                                                                                    | `ImportJob`                                                      | `IMPORT_VIEW`                                                                    |
| `POST /imports/{id}/validate` | `{ mapping: ImportMapping, createCategories? }`, índices de colunas iniciados em zero | `200 ImportJob` com nova revisão e totais                        | `IMPORT_VIEW` + `IMPORT_CREATE`, com `CATEGORY_MANAGE` para cadastrar categorias |
| `GET /imports/{id}/rows`      | `revision`, paginação, `search`, `status=valid` ou `invalid`                          | `Page<ImportRow>`                                                | `IMPORT_VIEW`                                                                    |
| `POST /imports/{id}/execute`  | `{ revision }`                                                                        | `202 ImportJob` durante o processamento ou `200` se já concluído | `IMPORT_VIEW` + `IMPORT_EXECUTE` + `PRODUCT_EDIT`                                |

`413` indica arquivo acima do limite, `415` formato não suportado, `422` CSV estruturalmente inválido, mapeamento inválido ou ausência de linhas elegíveis, e `409` identifica revisão desatualizada ou estado incompatível. Erros de conteúdo por linha fazem parte da resposta paginada. Os jobs ficam no escopo da empresa, sem filtro multiloja. Consulte o [fluxo CSV](IMPORT_FLOW.md) para os estados e regras demonstrados.

O histórico de publicações e a lista de planogramas na loja reutilizam as coleções com `storeId` único. Publicações mostram o status agregado da publicação. A aba Execuções usa `pending`, `in_progress` e `done` para o estado individual da loja. `StoreFields` exclui `id` e `clusterIds`. A edição de vínculos ocorre na gravação do cluster.

## Central de consultas

| Método e caminho       | Entrada                                                                                      | Resposta                                                  | Acesso                                                    |
| ---------------------- | -------------------------------------------------------------------------------------------- | --------------------------------------------------------- | --------------------------------------------------------- |
| `GET /queries/options` | `source=products` ou `assortment`; `storeId` repetido no sortimento                          | `QueryOptions` com opções de filtro para a fonte e escopo | `QUERY_VIEW` + `PRODUCT_VIEW`; `STORE_VIEW` no sortimento |
| `POST /queries/run`    | `source`, `columns`, `filters`, `sort`, `page`, `pageSize`; `storeId` repetido no sortimento | `Page<QueryRow>` com a projeção pedida                    | `QUERY_VIEW` + `PRODUCT_VIEW`; `STORE_VIEW` no sortimento |

O servidor rejeita com `422` campos incompatíveis com a fonte e lojas explícitas fora da empresa ativa. Uma loja autorizada fora da seleção multiloja não participa da interseção. Confira os [filtros e o comportamento da consulta](QUERY_FLOW.md).

## Categorias e biblioteca de imagens

| Método e caminho                             | Entrada                                                      | Resposta                                    | Acesso                                         |
| -------------------------------------------- | ------------------------------------------------------------ | ------------------------------------------- | ---------------------------------------------- |
| `GET /categories`                            | paginação, `search`, `status`                                | `Page<Category>` com `productCount`         | `CATEGORY_VIEW`                                |
| `GET /categories/{id}`                       | ID                                                           | `Category`                                  | `CATEGORY_VIEW`                                |
| `POST /categories`, `PATCH /categories/{id}` | `CategoryFields`                                             | `201 Category` ou `Category`                | `CATEGORY_VIEW` + `CATEGORY_MANAGE`            |
| `GET /images`                                | paginação, `search`, `status`, `usage=linked` ou `unused`    | `Page<CatalogImage>`                        | `IMAGE_VIEW`                                   |
| `POST /images`                               | multipart com `file`, `name` e `altText`                     | `201 CatalogImage`                          | `IMAGE_VIEW` + `IMAGE_MANAGE`                  |
| `POST /images/by-sku`                        | multipart com `file`, `name`, `altText`, `sku` e `position`  | `201 ProductImageUpload`                    | ver abaixo                                     |
| `GET /images/{id}`                           | ID                                                           | `CatalogImage`                              | `IMAGE_VIEW`                                   |
| `PATCH /images/{id}`                         | `ImageFields`                                                | `CatalogImage`                              | `IMAGE_VIEW` + `IMAGE_MANAGE`                  |
| `GET /images/{id}/content`                   | `variant=thumbnail` ou `original`                            | Binário de PNG, JPEG ou WebP                | `IMAGE_VIEW`                                   |
| `GET /images/{id}/products`                  | ID, paginação, `search` por nome ou SKU                      | `Page<ImageUsage>` com posições por produto | `IMAGE_VIEW` + `PRODUCT_VIEW`                  |
| `GET /products/{id}/images`                  | ID do produto                                                | `ProductImage[]`                            | `PRODUCT_VIEW` + `IMAGE_VIEW`                  |
| `PATCH /products/{id}/images/{position}`     | `{ imageId }`, com ID ativo ou `null` para remover o vínculo | `ProductImage[]` atualizado                 | `PRODUCT_VIEW` + `PRODUCT_EDIT` + `IMAGE_VIEW` |

`POST /images/by-sku` é o envio em lote da biblioteca: grava a imagem e a vincula, na mesma transação, ao produto cujo SKU é o campo `sku`; sem SKU igual, vale o GTIN. `position` é opcional e o padrão é `front`. A resposta traz `{ image, product: { id, sku, name }, position, replaced }`, e `replaced` indica que a posição já tinha outra imagem, que continua na biblioteca. Sem produto, responde `404 PRODUCT_NOT_FOUND` e não grava nada. Exige `IMAGE_VIEW`, `IMAGE_MANAGE`, `PRODUCT_VIEW` e `PRODUCT_EDIT`.

`GET /products` também aceita `identifier` com SKU ou GTIN exato e `image=linked` ou `missing` para filtrar a imagem frontal. A resposta do workspace passou a distinguir `categories`, usada em consultas, e `activeCategories`, usada em novos vínculos. O mock retorna `409` para nome duplicado de categoria, `413` para arquivo acima do limite, `415` para formato ou conteúdo incompatível e `422` para categoria ou imagem indisponível para novo vínculo.
