# Ambiente de demonstração

`src/mocks/data.ts` fornece dados sintéticos e `src/mocks/handlers.ts` trata as requisições via MSW. O worker está em `mocks-public/`, servido pelo Vite somente durante desenvolvimento. Node usa os mesmos handlers para Vitest. As alterações ficam em memória e reiniciam ao carregar a aplicação.

A Rede Horizonte inicia com 24 lojas e uma gestora. O Mercado Aurora possui oito lojas iniciais e contexto de operador. As empresas possuem listas de planogramas, publicações, responsáveis e indicadores próprios. Métricas agregadas, variações e séries ilustram os contratos de resposta, com escopo definido pelos filtros da operação simulada.

| E-mail de demonstração               | Fluxo                                                   |
| ------------------------------------ | ------------------------------------------------------- |
| `mariana@demo.prateleira.test`       | gestora com dois vínculos                               |
| `lucas@demo.prateleira.test`         | operador no Mercado Aurora                              |
| `planogramador@demo.prateleira.test` | cria, edita e envia planogramas na Rede Horizonte       |
| `aprovador@demo.prateleira.test`     | consulta a fila e decide solicitações na Rede Horizonte |
| `bloqueada@demo.prateleira.test`     | conta bloqueada                                         |
| `mfa@demo.prateleira.test`           | autenticação multifator com `123456`                    |
| `verificar@demo.prateleira.test`     | verificação com token `demonstracao`                    |

Use a senha fictícia descrita no README. Para ligar a API local, desative o MSW e configure `VITE_API_BASE_URL`. O guard `import.meta.env.DEV` é substituído no build. `publicDir` fica desabilitado no build e evita copiar `mockServiceWorker.js` para `dist/`. [Variáveis e modos do Vite](https://vite.dev/guide/env-and-mode).

Se o navegador reiniciar o worker com a aplicação aberta, uma chamada aos mocks pode chegar ao Vite e retornar `404` sem JSON. O frontend reconecta a aba ao worker da demonstração e repete a consulta uma vez, preservando os dados em memória. Após a recuperação, gravações podem ser reenviadas pelo usuário.
