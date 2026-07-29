import { useState } from "react";
import { Link, Navigate, useLocation } from "react-router-dom";
import { Button } from "@/components/ui/button";
import { FormAlert, FormField } from "@/components/FormField";
import { AuthLayout } from "@/pages/Login";
import { useAuth } from "@/auth/AuthContext";
import { ApiError, friendlyMessage } from "@/api/http";

// Espelha o minimo do backend (service.PasswordMinLen). Se divergir, o usuario
// descobre o limite real so pelo 400.
const PASSWORD_MIN = 12;

export default function Register() {
  const { status, signUp } = useAuth();
  const location = useLocation();

  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [fieldErrors, setFieldErrors] = useState({});
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const from = location.state?.from?.pathname ?? "/planograms";

  // O registro ja abre sessao: quem se cadastra cai logado, sem passar pelo login.
  if (status === "authenticated") {
    return <Navigate to={from} replace />;
  }

  async function handleSubmit(event) {
    event.preventDefault();

    setFieldErrors({});
    setFormError("");

    // Checagem local antes de gastar uma tentativa do rate limit por credencial. O
    // backend valida de novo — esta e conveniencia, nao a garantia.
    if (password.length < PASSWORD_MIN) {
      setFieldErrors({ password: `precisa ter no minimo ${PASSWORD_MIN} caracteres` });
      return;
    }

    setSubmitting(true);
    try {
      await signUp({ name, email, password });
    } catch (err) {
      if (err instanceof ApiError) {
        setFieldErrors(err.fieldErrors());
      }
      setFormError(friendlyMessage(err));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <AuthLayout title="Criar conta" subtitle="Comece a usar o Planograma">
      <form onSubmit={handleSubmit} className="space-y-4" noValidate>
        <FormAlert>{formError}</FormAlert>

        <FormField
          id="name"
          label="Nome"
          autoComplete="name"
          autoFocus
          required
          value={name}
          onChange={setName}
          error={fieldErrors.name}
          disabled={submitting}
          placeholder="Seu nome"
        />

        <FormField
          id="email"
          label="E-mail"
          type="email"
          autoComplete="email"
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
          // "new-password" e nao "current-password": e o que faz o gerenciador de
          // senhas oferecer uma nova em vez de preencher a antiga.
          autoComplete="new-password"
          required
          value={password}
          onChange={setPassword}
          error={fieldErrors.password}
          hint={`Minimo de ${PASSWORD_MIN} caracteres`}
          disabled={submitting}
        />

        {/* Desabilitado durante o envio: dois submits criariam duas contas, ou a
            segunda bateria em 409 e pareceria erro do usuario. */}
        <Button type="submit" className="w-full" disabled={submitting}>
          {submitting ? "Criando..." : "Criar conta"}
        </Button>
      </form>

      <p className="mt-6 text-center text-sm text-gray-600">
        Ja tem conta?{" "}
        <Link to="/login" className="font-medium text-blue-600 hover:text-blue-700">
          Entrar
        </Link>
      </p>
    </AuthLayout>
  );
}
