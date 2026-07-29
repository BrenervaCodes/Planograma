import { useCallback, useEffect, useState } from "react";
import { ShieldAlert, UserPlus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { FormAlert, FormField, FormSuccess } from "@/components/FormField";
import { ApiError, friendlyMessage } from "@/api/http";
import { createUser, listUsers } from "@/api/users";
import { useAuth } from "@/auth/AuthContext";

const PASSWORD_MIN = 12;

const ROLES = [
  { value: "viewer", label: "Viewer — so leitura" },
  { value: "editor", label: "Editor — le e escreve" },
  { value: "admin", label: "Admin — tudo, inclusive usuarios" },
];

const emptyForm = { name: "", email: "", password: "", role: "editor" };

/**
 * Tela de criacao de usuario.
 *
 * Deliberadamente minima: cria e lista. Editar, desativar, apagar e atribuir loja
 * continuam no `PATCH /api/users/{id}` e no CLI — o §10 os coloca fora de escopo.
 *
 * **Nao** expoe `scope_all_stores` nem selecao de loja: todo usuario criado aqui
 * nasce com escopo total. Um editor criado com escopo vazio loga e nao ve nada, e a
 * causa nao e obvia.
 */
export default function Users() {
  const { user: currentUser, isAdmin } = useAuth();

  const [form, setForm] = useState(emptyForm);
  const [fieldErrors, setFieldErrors] = useState({});
  const [formError, setFormError] = useState("");
  const [success, setSuccess] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const [users, setUsers] = useState([]);
  const [listError, setListError] = useState("");
  const [loading, setLoading] = useState(true);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      setUsers(await listUsers());
      setListError("");
    } catch (err) {
      setUsers([]);
      setListError(friendlyMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  function setField(key, value) {
    setForm((current) => ({ ...current, [key]: value }));
  }

  async function handleSubmit(event) {
    event.preventDefault();

    setFieldErrors({});
    setFormError("");
    setSuccess("");

    if (form.password.length < PASSWORD_MIN) {
      setFieldErrors({ password: `precisa ter no minimo ${PASSWORD_MIN} caracteres` });
      return;
    }

    setSubmitting(true);
    try {
      const created = await createUser(form);
      // Limpa o formulario e recarrega: o caso comum e cadastrar varios seguidos,
      // entao nao redireciona.
      setForm(emptyForm);
      setSuccess(`Usuario ${created.email} criado como ${created.role}.`);
      await reload();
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
    <div className="mx-auto max-w-4xl space-y-6 p-4 lg:p-8">
      <header>
        <h1 className="text-2xl font-bold text-gray-950">Usuarios</h1>
        <p className="mt-1 text-sm text-gray-500">
          Crie contas e defina a role. A senha e escolhida aqui e comunicada por fora — nao ha
          convite por e-mail.
        </p>
      </header>

      {/* Aviso de conveniencia: o item de menu nem aparece para nao-admin, mas dava
          para chegar aqui pela barra de enderecos. O controle de acesso e o 403 do
          backend, nao este aviso. */}
      {!isAdmin && (
        <div className="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
          <p>
            Sua role e <strong>{currentUser?.role}</strong>. Somente admin gerencia usuarios — o
            servidor vai recusar a criacao e a listagem.
          </p>
        </div>
      )}

      <section className="rounded-xl border border-gray-200 bg-white p-5 shadow-sm">
        <h2 className="mb-4 flex items-center gap-2 text-sm font-semibold text-gray-950">
          <UserPlus className="h-4 w-4" />
          Novo usuario
        </h2>

        <form onSubmit={handleSubmit} className="space-y-4" noValidate>
          <FormAlert>{formError}</FormAlert>
          <FormSuccess>{success}</FormSuccess>

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField
              id="user-name"
              label="Nome"
              required
              value={form.name}
              onChange={(v) => setField("name", v)}
              error={fieldErrors.name}
              disabled={submitting}
              placeholder="Ana Silva"
            />
            <FormField
              id="user-email"
              label="E-mail"
              type="email"
              autoComplete="off"
              required
              value={form.email}
              onChange={(v) => setField("email", v)}
              error={fieldErrors.email}
              disabled={submitting}
              placeholder="ana@empresa.com"
            />
            <FormField
              id="user-password"
              label="Senha"
              type="password"
              autoComplete="new-password"
              required
              value={form.password}
              onChange={(v) => setField("password", v)}
              error={fieldErrors.password}
              hint={`Minimo de ${PASSWORD_MIN} caracteres`}
              disabled={submitting}
            />

            <div className="space-y-1.5">
              <Label htmlFor="user-role">Role</Label>
              {/* <select> nativo em vez do stub de Select: aqui o valor tem que ir
                  no submit do formulario, e o stub nao registra name. */}
              <select
                id="user-role"
                name="role"
                value={form.role}
                onChange={(e) => setField("role", e.target.value)}
                disabled={submitting}
                className="w-full rounded-lg border border-gray-200 bg-white px-3 py-2 text-sm outline-none focus:border-blue-400 focus:ring-2 focus:ring-blue-100 disabled:opacity-50"
              >
                {ROLES.map((role) => (
                  <option key={role.value} value={role.value}>
                    {role.label}
                  </option>
                ))}
              </select>
              {fieldErrors.role ? (
                <p className="text-xs font-medium text-red-600">{fieldErrors.role}</p>
              ) : (
                <p className="text-xs text-gray-500">Todo usuario nasce com acesso a todas as lojas.</p>
              )}
            </div>
          </div>

          <Button type="submit" disabled={submitting}>
            {submitting ? "Criando..." : "Criar usuario"}
          </Button>
        </form>
      </section>

      <section className="overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm">
        <h2 className="border-b border-gray-200 px-5 py-4 text-sm font-semibold text-gray-950">
          Usuarios cadastrados
        </h2>

        {listError ? (
          <p className="px-5 py-6 text-sm text-red-600">{listError}</p>
        ) : loading ? (
          <p className="px-5 py-6 text-sm text-gray-500">Carregando...</p>
        ) : users.length === 0 ? (
          <p className="px-5 py-6 text-sm text-gray-500">Nenhum usuario para mostrar.</p>
        ) : (
          <div className="overflow-x-auto">
            {/* Somente leitura: sem editar, sem apagar, sem filtro, sem paginacao. */}
            <table className="w-full">
              <thead className="bg-gray-50 text-left text-xs font-semibold uppercase tracking-wide text-gray-500">
                <tr>
                  <th className="px-5 py-3">Nome</th>
                  <th className="px-5 py-3">E-mail</th>
                  <th className="px-5 py-3">Role</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {users.map((item) => (
                  <tr key={item.id}>
                    <td className="px-5 py-3 text-sm font-medium text-gray-950">
                      {item.name}
                      {item.id === currentUser?.id && (
                        <span className="ml-2 rounded bg-gray-100 px-1.5 py-0.5 text-xs font-normal text-gray-500">
                          voce
                        </span>
                      )}
                    </td>
                    <td className="px-5 py-3 text-sm text-gray-600">{item.email}</td>
                    <td className="px-5 py-3 text-sm text-gray-600">{item.role}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
