// Chamadas de autenticacao. Contrato em backend/README.md (F2).

import { request } from "@/api/http";

/** Cria a conta e ja abre sessao. Devolve o usuario. */
export function register({ name, email, password }) {
  return request("/auth/register", { method: "POST", body: { name, email, password } });
}

/** Abre sessao. Devolve o usuario. */
export function login({ email, password }) {
  return request("/auth/login", { method: "POST", body: { email, password } });
}

/** Encerra a sessao. Devolve null (204). */
export function logout() {
  return request("/auth/logout", { method: "POST" });
}

/**
 * Devolve o usuario da sessao, ou null quando nao ha sessao.
 *
 * `allowUnauthorized`: 401 aqui e a resposta **normal** de quem nao esta logado, e
 * nao deve disparar o handler global de sessao expirada.
 */
export async function me() {
  try {
    return await request("/auth/me", { allowUnauthorized: true });
  } catch (err) {
    if (err?.status === 401) return null;
    throw err;
  }
}

/** Troca a senha do usuario logado. */
export function changePassword({ currentPassword, newPassword }) {
  return request("/auth/change-password", {
    method: "POST",
    body: { current_password: currentPassword, new_password: newPassword },
  });
}
