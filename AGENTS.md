# Desenvolvimento da Prateleira

- Trabalhe exclusivamente no frontend React e TypeScript. Autenticação, autorização, persistência, processamento de arquivos e regras comerciais definitivas pertencem ao backend.
- Preserve o modo estrito, os fluxos existentes e os limites entre módulos. Os componentes acessam dados por hooks e serviços tipados. Os fixtures ficam em `src/mocks/`.
- Trate a troca de empresa como uma troca de contexto. Oculte o conteúdo anterior, cancele consultas, limpe o cache e a seleção de lojas e use as permissões da nova sessão.
- Use mocks apenas em desenvolvimento e testes. São dados fictícios voláteis. Identifique o ambiente na interface e nunca fallback de produção para mocks. Nunca armazene tokens, credenciais ou dados operacionais no armazenamento do navegador.
- Utilize cookies definidos pelo servidor. Considere as permissões visuais como informação de UX e espere que o servidor valide toda operação.
- Faça mudanças em fatias funcionais. Oculte ou identifique módulos planejados e vincule botões a ações reais do ambiente atual.
- Mantenha a interface em pt-BR, com acessibilidade, foco visível e responsividade para operação em lojas. Reutilize tokens e componentes.
- Atualize contratos e registre diferenças entre implementação e proposta. Atualize `docs/PROGRESS.md` e `docs/DECISIONS.md` conforme necessário.
- Execute lint, verificação de tipos, testes, build e revisão de responsividade. Documente resultados e limitações observados.
- Preserve os dados e arquivos existentes. Deploy em produção, publicação externa e serviços pagos precisam de autorização do usuário.
