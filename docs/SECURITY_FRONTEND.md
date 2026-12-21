# Segurança frontend

Sessão e permissões são obtidas da API em memória. A integração usa `credentials: 'include'` e depende de cookies e proteção CSRF definidos pelo servidor. O cliente limpa o cache e os estados operacionais em logout, expiração e troca de empresa. Não há credenciais de produção no bundle nem persistência de dados operacionais via localStorage.

Rotas e controles de permissão influenciam a interface. O servidor deve verificar vínculo, escopo e direito de acesso para cada leitura, mutação e exportação. Configure políticas CSP, CORS e cookies conforme a topologia do produto. Defina tratamento de tokens em URLs e como invalidá-los depois do uso.

React renderiza os textos recebidos como texto. Não há HTML dinâmico, execução de fórmulas nem URLs de imagem de terceiros nesta fase. As notificações aceitam apenas destinos internos previstos. Nos módulos de arquivos, valide tipo, tamanho, origem e autorização no cliente e no servidor conforme o papel de cada camada.

Os mocks, testes de contrato local e testes ponta a ponta verificam comportamento da interface com respostas simuladas. O isolamento efetivo entre empresas exige testes e revisão do backend integrado.
