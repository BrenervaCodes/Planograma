import { Navigate, Outlet, useLocation } from "react-router-dom";
import { useAuth } from "@/auth/AuthContext";

/**
 * Protege as rotas do shell.
 *
 * Os tres estados importam aqui:
 *
 *   loading   -> spinner. **Nao** redireciona: em cada F5 o /auth/me leva alguns
 *                milissegundos, e redirecionar nesse intervalo faria a tela de
 *                login piscar mesmo para quem esta logado.
 *   anonymous -> vai para /login, guardando de onde veio para voltar depois.
 *   ok        -> renderiza a rota.
 */
export default function RequireAuth() {
  const { status } = useAuth();
  const location = useLocation();

  if (status === "loading") {
    return (
      <div className="flex min-h-screen items-center justify-center bg-gray-50">
        <div
          role="status"
          aria-label="Carregando"
          className="h-8 w-8 animate-spin rounded-full border-2 border-gray-200 border-t-blue-600"
        />
      </div>
    );
  }

  if (status === "anonymous") {
    // `state.from` e o que permite voltar para a pagina de origem depois do login,
    // em vez de sempre cair no default.
    return <Navigate to="/login" replace state={{ from: location }} />;
  }

  return <Outlet />;
}
