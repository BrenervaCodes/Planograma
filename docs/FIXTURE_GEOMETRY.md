# Geometria e alocação de equipamentos

Em **Equipamentos**, abra um modelo e use **Configurar geometria**. As dimensões externas vêm do cadastro. Ajuste a posição e as dimensões dos módulos e prateleiras, confira a vista frontal e salve. É possível adicionar, duplicar e remover módulos e adicionar e remover prateleiras. Para duplicar um módulo, libere uma faixa com largura suficiente. Prateleiras que ocupam a largura ou profundidade total acompanham a alteração desse eixo no módulo. A capacidade em quilogramas é opcional.

Em **Lojas → Equipamentos**, use **Alocar equipamento**. Selecione um modelo ativo e informe corredor e posição. A categoria é opcional. **Editar alocação** permite mudar a localização, categoria, modelo e situação. Para usar o modelo em mais de uma loja, crie uma alocação na aba de cada unidade. A inativação preserva a alocação e libera sua posição.

## Geometria

- A leitura devolve `FixtureGeometry` com `revision`, `dimensions`, `configured` e `modules`. A gravação envia `revision` e a lista completa de módulos.
- As medidas usam milímetros com até duas casas decimais. `module.x` parte da esquerda do equipamento. Os módulos apoiam-se na base. `shelf.x` parte da esquerda do módulo e `shelf.elevation` parte da base até a face inferior da prateleira.
- A geometria aceita de 1 a 30 módulos e até 200 prateleiras no total. Cada peça precisa caber no contorno correspondente. A validação permite que peças se toquem. Módulos sobrepostos na horizontal ou prateleiras sobrepostas na vista frontal são inválidos. A profundidade de uma prateleira deve caber no módulo.
- Um modelo legado recebe um módulo com prateleiras distribuídas em altura ao consultar a geometria inicial. A primeira gravação torna a geometria explícita e atualiza `Fixture.shelfCount`. Uma redução das dimensões externas que recorte a geometria gravada retorna `422 FIXTURE_DIMENSIONS_CONFLICT`.
- A gravação retorna a geometria confirmada com nova revisão. Uma revisão desatualizada retorna `409 STALE_FIXTURE_GEOMETRY`. A interface permite descartar o rascunho e recarregar a versão atual.

## Alocação

- Cada alocação referencia o modelo da empresa e a loja autorizada. A resposta `StoreFixture` traz `assignmentId`, `assignmentRevision`, `aisle`, `position`, `category`, `assignmentActive` e `modelActive`, além dos dados atuais do modelo. `id` identifica o modelo. `active` é verdadeiro quando tanto a alocação quanto o modelo estão ativos. Esse estado alimenta o filtro e o indicador da loja.
- Corredor e posição formam uma chave em alocações ativas de cada loja. A comparação ignora maiúsculas e acentos. Uma posição ocupada retorna `409 DUPLICATE_FIXTURE_POSITION`. Uma alocação inativa pode ser reativada quando houver um modelo ativo e a posição estiver livre.
- A leitura exige `STORE_VIEW` e `FIXTURE_VIEW`. A gravação também exige `STORE_MANAGE` e usa a seleção multiloja. A edição exige a revisão devolvida na leitura como `revision`. Um conflito retorna `409 STALE_FIXTURE_ASSIGNMENT`.

A prévia em escala é frontal. A capacidade é informativa. Ganchos, divisórias e versões congeladas para publicação pertencem às próximas etapas. As gravações desta fatia usam dados voláteis nos mocks de desenvolvimento. [Endpoints](API_ENDPOINTS.md) e [OpenAPI](openapi.yaml).
