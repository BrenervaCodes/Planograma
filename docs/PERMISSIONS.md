# Permissões

As permissões do vínculo no tipo `Session` orientam menus, rotas, atalhos e ações. O papel orienta a apresentação, como o painel de operador. A API deve enviar as permissões efetivas após login, troca de empresa e mudanças de acesso.

| Módulo       | Permissões utilizadas                                                      |
| ------------ | -------------------------------------------------------------------------- |
| Painel       | `DASHBOARD_VIEW`                                                           |
| Planogramas  | `PLANOGRAM_VIEW`                                                           |
| Publicações  | `PUBLICATION_VIEW`                                                         |
| Lojas        | `STORE_VIEW`, `STORE_MANAGE`                                               |
| Clusters     | `CLUSTER_VIEW` para leitura, `CLUSTER_MANAGE` + `STORE_VIEW` para gravação |
| Produtos     | `PRODUCT_VIEW`, `PRODUCT_EDIT`                                             |
| Equipamentos | `FIXTURE_VIEW`, `FIXTURE_MANAGE`                                           |
| Perfis       | `USER_MANAGE`                                                              |

A consulta de perfis mostra permissões efetivas da sessão agrupadas por módulo. Edição de perfis e gerenciamento de usuários dependem dos endpoints propostos. As permissões da plataforma e de suporte precisam existir separadamente do acesso operacional. O backend valida cada endpoint e objeto, inclusive quando o cliente manipular menus, rotas ou IDs.

As abas de detalhe de lojas seguem as permissões do domínio consultado. Equipamentos, sortimento, planogramas, publicações, execuções e indicadores usam `FIXTURE_VIEW`, `PRODUCT_VIEW`, `PLANOGRAM_VIEW`, `PUBLICATION_VIEW`, `EXECUTION_VIEW` e `DASHBOARD_VIEW`, respectivamente.

A central usa `IMPORT_VIEW` para consulta, `IMPORT_CREATE` para envio e revisão do mapeamento, e `IMPORT_EXECUTE` com `PRODUCT_EDIT` para gravar os produtos validados.

A central de consultas exige `QUERY_VIEW` com `PRODUCT_VIEW`. A fonte Sortimento também exige `STORE_VIEW` e respeita as lojas autorizadas e selecionadas no workspace.

Categorias usam `CATEGORY_VIEW` para consulta e `CATEGORY_MANAGE` junto com `CATEGORY_VIEW` para criar ou alterar. Imagens usam `IMAGE_VIEW` para metadados e binários e `IMAGE_MANAGE` junto com `IMAGE_VIEW` para envio e manutenção. Consultar vínculos de imagens exige também `PRODUCT_VIEW`. Para vincular, substituir ou remover uma posição, o perfil precisa ainda de `PRODUCT_EDIT`.
