# Categorias e biblioteca de imagens

## Categorias

Em **Categorias** é possível consultar, cadastrar, renomear, inativar e reativar categorias. Cada registro tem um ID estável e mostra quantos produtos estão vinculados. A API simulada rejeita nomes duplicados na empresa, com comparação sem distinção de caixa ou acentos.

O contrato atual do produto usa o nome da categoria. No mock, renomear uma categoria atualiza os nomes exibidos no catálogo, no sortimento, nos planogramas e nas alocações de equipamentos. A projeção do workspace distingue as categorias usadas nos filtros das que podem receber novos produtos. Categorias inativas ficam disponíveis para consulta e podem continuar em produtos já vinculados. A validação aplica essa regra ao cadastro e à importação por CSV.

## Biblioteca

Em **Imagens** é possível consultar em grade ou lista, buscar pelo nome, arquivo ou texto alternativo, filtrar por situação e vínculo, enviar PNG, JPEG ou WebP de até 5 MiB, editar metadados e arquivar ou reativar. O detalhe oferece prévia em fundo quadriculado, dados do arquivo e produtos associados. O mock mantém os arquivos em memória e oferece o binário original nas duas variantes. A geração de miniaturas proporcionais fica no serviço de produção.

Na biblioteca, **Vincular a produto** procura pelo SKU ou GTIN exato e permite escolher a posição. No detalhe do produto, **Imagens do produto** permite escolher, substituir ou remover os vínculos frontal, lateral, superior e traseiro. Uma imagem pode ser reutilizada em produtos diferentes. Cada posição comporta uma imagem. A posição frontal também atualiza `Product.imageId`, campo usado pela consulta de produtos com ou sem imagem frontal.

Arquivar uma imagem mantém o arquivo acessível nos vínculos existentes e impede novas associações até a reativação. A edição cadastral de produtos, quando omite `imageId`, preserva a imagem frontal. A biblioteca e os vínculos são separados por empresa. A interface carrega prévias conforme a visibilidade, libera as URLs temporárias e mantém as imagens fora do armazenamento permanente do navegador.

Upload em lote, recorte, rotação, ajuste de enquadramento e remoção de fundo seguem no roteiro. O [registro de endpoints](API_ENDPOINTS.md) e os [contratos de API](API_CONTRACTS.md) descrevem os recursos implementados.
