# Testes frontend

| Comando             | Escopo                                                                          |
| ------------------- | ------------------------------------------------------------------------------- |
| `npm run lint`      | regras TypeScript e React                                                       |
| `npm run typecheck` | tipos estritos da aplicação, testes e configuração                              |
| `npm test`          | cálculos de escopo demonstrativo, componentes de login e integração cliente/MSW |
| `npm run test:e2e`  | navegador Chromium, worker, fluxo operacional e layout móvel                    |
| `npm run build`     | compilação de produção e geração dos arquivos estáticos                         |

Os testes em Node cobrem respostas `401`, `403` e `503`, cancelamento do contexto anterior, limpeza de cache e credenciais. O Playwright cobre filtros do painel, troca de empresa, restrição de rota, cadastro de loja, logout/login e navegação móvel por teclado. Para rodar com o Edge instalado, defina `PLAYWRIGHT_EXECUTABLE_PATH` para o executável compatível.

Os testes operacionais com MSW verificam associações de cluster refletidas nas lojas e no dashboard, conflitos de revisão, escopo do operador e agregações por unidade. Os testes de navegador cobrem as sete abas do detalhe móvel, a comparação de lojas, a criação inter-regional e edição de clusters e os cadastros de produto e equipamento.

Os testes de importação cobrem BOM, Windows-1252, linhas com aspas e separador no campo, mapeamento, SKU com zeros à esquerda, gravação parcial, histórico, permissão e concorrência com o catálogo. No navegador, os cenários validam o fluxo do upload até a consulta do produto e arquivos sem linhas válidas no celular.

A central de consultas é coberta por testes MSW de projeção, filtros por fonte, ordenação numérica e estável, paginação e escopo de empresa e lojas. Os cenários no navegador exercitam configuração de colunas, troca de fonte, paginação do catálogo e filtros de sortimento em viewport móvel.

Os cenários de importação, motor, histórico, conflitos de edição, aprovação, execução, evidências e performance devem acompanhar a implementação dos respectivos módulos. Esses testes usam API simulada e exercitam o comportamento frontend.

O catálogo de categorias e imagens tem cenários de renomeação com referências, categoria inativa no cadastro e no CSV, binário de imagem, permissões, arquivo disfarçado e vínculo por posição. No navegador, os fluxos cobrem a manutenção de categorias, envio e prévia, busca do produto pelo SKU, vínculo, remoção e visualização móvel da biblioteca.
