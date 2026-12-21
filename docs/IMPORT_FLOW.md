# Importação de produtos por CSV

A central **Importações** lista os envios da empresa. Quem tem `IMPORT_CREATE` pode iniciar um envio, conferir até cinco linhas de prévia do CSV e revisar o mapeamento sugerido pelo cabeçalho. A validação mostra a linha original, SKU, produto, categoria, ação prevista e mensagens por campo. A consulta pode ser filtrada para exibir apenas linhas com erro.

## Arquivo e mapeamento

- O CSV deve ter cabeçalho e pelo menos um registro. A interface aceita até 5 MiB e oferece vírgula ou ponto e vírgula para colunas, vírgula ou ponto decimal e codificação UTF-8 ou Windows-1252.
- SKU, nome, categoria, marca e fornecedor são obrigatórios. A pessoa com permissão de categorias pode ativar **Cadastrar categorias novas do CSV** no mapeamento. A confirmação registra as categorias novas das linhas válidas junto com os produtos. Categorias ativas com produtos ativos passam a aparecer no cadastro de planogramas.
- O SKU identifica o registro e pode conter zeros à esquerda. A validação do GTIN reutiliza o esquema do cadastro de produtos.
- A coluna do arquivo é identificada pela posição zero-based no contrato. Cabeçalhos iguais permanecem distinguíveis na interface. Cada coluna pode ser usada em apenas um campo.
- As dimensões são informadas em milímetros. Mapeie as três juntas. Quando as três estiverem em branco, o produto fica sem dimensões. Dimensão preenchida parcialmente ou em formato incompatível gera erro na linha.
- Campos opcionais sem mapeamento preservam o valor atual de um SKU existente. Uma célula de GTIN mapeada e vazia limpa o GTIN. Para produtos novos, a unidade padrão é `un` e a situação padrão é ativa. Para preencher esses campos, use `un`, `kg` ou `l` e `sim` ou `não`.

```csv
SKU;Nome;Categoria;Marca;Fornecedor;Largura (mm);Altura (mm);Profundidade (mm)
000079;Café especial 250 g;Cafés;Serra Clara;Cooperativa Sul;72,5;140;45
```

## Validação e execução

1. `POST /imports` recebe o multipart e retorna o ID, as colunas, a amostra e o mapeamento sugerido. Erros estruturais de CSV impedem o envio. Diferenças na quantidade de colunas entre registros são reportadas por linha.
2. `POST /imports/{id}/validate` valida o mapeamento e o conteúdo sem alterar o catálogo. A resposta contém a revisão e quantas linhas podem ser inseridas, atualizadas ou têm erros. SKU ou GTIN duplicado no CSV marca as linhas afetadas como inválidas. Um GTIN já vinculado a outro SKU no catálogo também é inválido.
3. `GET /imports/{id}/rows` consulta a revisão paginada. A revisão é necessária para evitar que a interface apresente dados de duas validações diferentes ao mesmo tempo.
4. Depois de confirmar as quantidades, `POST /imports/{id}/execute` aceita a revisão atual e agenda a importação. Linhas inválidas ficam registradas como ignoradas. Pelo menos uma linha válida é necessária. `IMPORT_EXECUTE` e `PRODUCT_EDIT` autorizam a gravação, além da leitura com `IMPORT_VIEW`.
5. `GET /imports/{id}` e `GET /imports` acompanham a conclusão. O histórico mostra data, responsável e resultado. Um catálogo alterado entre validação e gravação faz com que o mock marque o job como falho e exija revalidação. Reenviar a execução para a mesma revisão em andamento ou concluída retorna o job existente.

Os estados usados são `uploaded`, `validated`, `processing`, `completed`, `completed_with_errors` e `failed`. A aplicação mantém a consulta periódica enquanto o job exibido estiver processando. O atraso do MSW é demonstrativo e o processamento ocorre em memória ao consultar a empresa. Recarregar a aplicação reinicia os dados de demonstração. Em produção, a API será responsável por processar e armazenar arquivos, resultados e trilha de auditoria.

Cancelamento, reprocessamento de arquivo finalizado, relatório de erros para download, modelos reutilizáveis, outros formatos e domínios continuam previstos no [roteiro](ROADMAP.md).
