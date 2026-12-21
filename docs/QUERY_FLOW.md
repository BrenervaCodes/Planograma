# Central de consultas

A tela **Consultas** apresenta duas fontes. Produtos consulta o catálogo da empresa. Sortimento retorna uma linha por produto vinculado a uma loja, com estoque e preço da unidade. A consulta de sortimento usa a interseção entre as lojas autorizadas, a seleção multiloja do workspace e as lojas escolhidas nos filtros.

## Configurar a consulta

1. Escolha a fonte e aplique os filtros. A busca textual cobre SKU, GTIN e nome, sem diferenciar acentos e caixa. Categoria, marca e situação podem ser combinadas nas duas fontes. Produtos também permite filtrar fornecedor e presença de dimensões. Sortimento permite escolher lojas, disponibilidade e faixa de preço.
2. Use **Colunas** para escolher a projeção. Pelo menos uma coluna permanece selecionada. A escolha determina quais valores são retornados pela API e exibidos na tabela.
3. Ordene pelos cabeçalhos ou pelos seletores de coluna e direção. A coluna de ordenação pode ficar fora da projeção. A classificação numérica é feita nos valores originais. Dimensões ou GTIN ausentes ficam no fim da ordenação.
4. Use a paginação e o seletor de linhas por página. Aplicar filtros ou alterar a ordenação ou o tamanho da página volta à primeira página. Trocar somente colunas mantém a página. Cada fonte conserva a configuração enquanto a central está aberta.

## Contrato e escopo

- `GET /queries/options` retorna categorias, marcas, fornecedores e lojas aplicáveis à fonte e ao escopo.
- `POST /queries/run` executa uma consulta declarativa de leitura com `source`, `filters`, `columns`, `sort`, `page` e `pageSize`. A filtragem e a ordenação acontecem antes da paginação e da projeção.
- `Page<QueryRow>` retorna uma chave da linha, `productId`, `storeId` no sortimento e `values` com as colunas pedidas. `total` conta os registros filtrados. Se a página solicitada superar a última disponível, a resposta traz a última. Um resultado vazio traz a página 1.
- As duas fontes exigem `QUERY_VIEW` e `PRODUCT_VIEW`. Sortimento também exige `STORE_VIEW`. A API valida a lista de campos e os filtros de cada fonte e retorna `422` para filtro, projeção ou faixa de preço inválidos.

O MSW consulta o mesmo catálogo usado pelo cadastro e pela importação CSV. Consultas salvas, agrupamentos, exportações e reordenação de colunas seguem no roteiro. A execução em produção depende da API homologada.
