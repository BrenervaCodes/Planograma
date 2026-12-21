# Arquitetura frontend

O ponto de entrada inicia o MSW apenas em desenvolvimento, carrega a sessão e monta os provedores React. `app/router` organiza rotas protegidas e módulos por carregamento sob demanda. `layouts` contém a navegação operacional. `features` contém páginas do domínio e `components` concentra controles compartilhados.

`services/api` define cliente e serviços tipados. TanStack Query gerencia estado remoto, cancelamento, cache, invalidação e reenvio limitado a falhas transitórias. Zustand guarda sessão, contexto de lojas e preferências de navegação em memória. Formulários usam React Hook Form e Zod conforme o domínio. Recharts renderiza as séries do painel e Lucide fornece os ícones.

## Ciclo de uma consulta

Página → hook por domínio → chave de consulta por empresa, recurso, filtros e lojas → serviço → cliente com `AbortSignal` → API configurada.

Na troca de empresa, as rotas operacionais saem da tela, as consultas são canceladas e o cache é limpo. A nova sessão remonta o layout com a empresa e permissões atualizadas. Uma falha volta ao contexto anterior e comunica o erro. O servidor decide a autorização de cada requisição.

As listas operacionais recebem páginas da API e aplicam debounce de 250 ms na busca. A seleção global de lojas usa uma lista de contexto autorizada. Para redes muito grandes, a seleção deverá migrar para consulta paginada, mantendo os IDs já selecionados. Meça a resposta e a navegação antes de introduzir virtualização na biblioteca ou no editor.

O futuro editor terá layout próprio, motor em TypeScript independente de DOM e um adaptador React Konva. Planos, indicadores, comandos e persistência usam o documento de domínio descrito em [PLANOGRAM_SCHEMA.md](PLANOGRAM_SCHEMA.md), com validação autoritativa do backend.
