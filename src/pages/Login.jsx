import { useState } from "react";
import { Link, Navigate, useLocation } from "react-router-dom";
import { Grid3X3 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { FormAlert, FormField } from "@/components/FormField";
import { useAuth } from "@/auth/AuthContext";
import { ApiError, friendlyMessage } from "@/api/http";

export default function Login() {
  const { status, signIn } = useAuth();
  const location = useLocation();

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [fieldErrors, setFieldErrors] = useState({});
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const from = location.state?.from?.pathname ?? "/planograms";

  // Ja logado: sai da tela de login. Isto tambem e o que leva o usuario de volta
  // depois de um login bem-sucedido — o signIn muda o status, este componente
  // re-renderiza e navega. Sem navegacao imperativa, sem duas fontes de verdade.
  if (status === "authenticated") {
    return <Navigate to={from} replace />;
  }

  async function handleSubmit(event) {
    // Sem isto o navegador recarrega a pagina e o Enter no campo nao funciona.
    event.preventDefault();

    setFieldErrors({});
    setFormError("");
    setSubmitting(true);

    try {
      await signIn({ email, password });
      // O redirect acontece pelo status, no topo deste componente.
    } catch (err) {
      if (err instanceof ApiError) {
        setFieldErrors(err.fieldErrors());
      }
      setFormError(friendlyMessage(err));
    } finally {
      // Sempre reabilita o botao: um erro que trava o formulario obriga o usuario a
      // recarregar a pagina para tentar de novo.
      setSubmitting(false);
    }
  }

  return (
    <AuthLayout title="Entrar" subtitle="Acesse sua conta do Planograma">
      <form onSubmit={handleSubmit} className="space-y-4" noValidate>
        <FormAlert>{formError}</FormAlert>

        <FormField
          id="email"
          label="E-mail"
          type="email"
          autoComplete="email"
          autoFocus
          required
          value={email}
          onChange={setEmail}
          error={fieldErrors.email}
          disabled={submitting}
          placeholder="voce@empresa.com"
        />

        <FormField
          id="password"
          label="Senha"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={setPassword}
          error={fieldErrors.password}
          disabled={submitting}
        />

        {/* Desabilitado durante o envio: dois submits em sequencia gastariam duas
            tentativas do rate limit por credencial. */}
        <Button type="submit" className="w-full" disabled={submitting}>
          {submitting ? "Entrando..." : "Entrar"}
        </Button>
      </form>

      <p className="mt-6 text-center text-sm text-gray-600">
        Nao tem conta?{" "}
        <Link to="/register" className="font-medium text-blue-600 hover:text-blue-700">
          Criar conta
        </Link>
      </p>
    </AuthLayout>
  );
}

/**
 * Moldura das telas de autenticacao. Fica **fora** do shell: sem sidebar nem
 * topbar, porque quem esta aqui ainda nao tem sessao para navegar.
 *
 * Exportada para o Register usar a mesma.
 */
export function AuthLayout({ title, subtitle, children }) {
  return (
    <div className="flex min-h-screen items-center justify-center bg-gray-50 px-4 py-10">
      <div className="w-full max-w-sm">
        <div className="mb-8 flex flex-col items-center gap-3">
          <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-blue-600 text-white">
            <Grid3X3 className="h-6 w-6" />
          </div>
          <div className="text-center">
            <h1 className="text-xl font-bold text-gray-950">{title}</h1>
            <p className="mt-1 text-sm text-gray-500">{subtitle}</p>
          </div>
        </div>

        <div className="rounded-xl border border-gray-200 bg-white p-6 shadow-sm">{children}</div>
      </div>
    </div>
  );
}
