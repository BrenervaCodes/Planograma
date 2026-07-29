import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import * as authApi from "@/api/auth";
import { setUnauthorizedHandler } from "@/api/http";

const AuthContext = createContext(null);

/**
 * Estado de autenticacao com **tres** valores, nao um booleano:
 *
 *   "loading"       | ainda perguntando ao /auth/me
 *   "authenticated" | ha sessao, `user` preenchido
 *   "anonymous"     | nao ha sessao
 *
 * O `loading` existe para a tela de login nao piscar em cada F5 enquanto o
 * `GET /auth/me` nao responde. Com booleano, "nao sei ainda" e "nao esta logado"
 * ficam indistinguiveis, e o usuario ve a tela de login por um instante em toda
 * recarga.
 */
export function AuthProvider({ children }) {
  const [status, setStatus] = useState("loading");
  const [user, setUser] = useState(null);

  // A fonte de verdade e o /auth/me, nao o localStorage. Cachear o usuario cria
  // sessao fantasma: cookie expirado e a UI achando que continua logada.
  const refresh = useCallback(async () => {
    try {
      const current = await authApi.me();
      setUser(current);
      setStatus(current ? "authenticated" : "anonymous");
      return current;
    } catch {
      // Erro de rede: nao da para afirmar que esta deslogado, mas tambem nao da
      // para seguir como logado. Anonimo e o estado seguro.
      setUser(null);
      setStatus("anonymous");
      return null;
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // Qualquer 401 vindo de qualquer chamada zera o estado. O RequireAuth reage e
  // manda para /login — sem navegacao imperativa aqui, o que evitaria duas fontes
  // de verdade sobre "para onde ir".
  useEffect(() => {
    setUnauthorizedHandler(() => {
      setUser(null);
      setStatus("anonymous");
    });
    return () => setUnauthorizedHandler(null);
  }, []);

  const signIn = useCallback(async (credentials) => {
    const logged = await authApi.login(credentials);
    setUser(logged);
    setStatus("authenticated");
    return logged;
  }, []);

  const signUp = useCallback(async (data) => {
    // O registro ja devolve cookie de sessao: quem se cadastra entra direto.
    const created = await authApi.register(data);
    setUser(created);
    setStatus("authenticated");
    return created;
  }, []);

  const signOut = useCallback(async () => {
    try {
      await authApi.logout();
    } finally {
      // Mesmo se o logout falhar no servidor, o estado local vai a anonimo: manter
      // a UI "logada" depois de o usuario pedir para sair e pior que o erro.
      setUser(null);
      setStatus("anonymous");
    }
  }, []);

  const value = useMemo(
    () => ({
      status,
      user,
      isAdmin: user?.role === "admin",
      isViewer: user?.role === "viewer",
      signIn,
      signUp,
      signOut,
      refresh,
    }),
    [status, user, signIn, signUp, signOut, refresh]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth precisa estar dentro de <AuthProvider>");
  return ctx;
}
