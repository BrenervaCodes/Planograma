# Fluxo de acesso

Ao carregar, a interface consulta `GET /auth/session`. Uma sessão válida leva ao contexto ativo. Uma sessão com múltiplos vínculos e sem empresa ativa leva ao seletor de empresa. Uma sessão ausente leva ao login e preserva um endereço de retorno dentro da aplicação.

O login envia e-mail e senha por POST e segue os códigos de desafio da API para MFA, verificação, primeiro acesso ou conta bloqueada. Recuperação, redefinição e aceite de convite têm rotas próprias. Confirmações e desafios exigem códigos ou tokens válidos no backend. No mock, o código de ação `demonstracao` e o MFA `123456` existem apenas para testar a interface.

Uma resposta `401` recebida durante a operação encerra a sessão visual, cancela consultas e limpa cache e lojas. Após logout autorizado pelo backend, a interface volta ao login. A sessão de demonstração padrão é criada em memória ao carregar o app, e pode ser desabilitada com `VITE_DEMO_AUTO_START=false`.

Definir com backend os desafios criptograficamente válidos, escopo e expiração de links, aprovação de primeiro acesso, reenvio de e-mail, políticas de bloqueio, limites de tentativas e renovação. Em recuperação, o tom da resposta deve preservar a privacidade do endereço informado.
