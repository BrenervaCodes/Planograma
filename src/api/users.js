// Gestao de usuarios. Exige role admin no backend (permissao user:manage).

import { request } from "@/api/http";

/** Lista os usuarios. Array puro. */
export function listUsers() {
  return request("/users");
}

/**
 * Cria um usuario.
 *
 * `scope_all_stores` vai sempre true: a tela nao expoe escopo por loja de
 * proposito. Um editor criado com escopo vazio loga e nao ve nada, e a causa nao e
 * obvia — restricao por loja continua no CLI e no PATCH.
 */
export function createUser({ name, email, password, role }) {
  return request("/users", {
    method: "POST",
    body: { name, email, password, role, scope_all_stores: true },
  });
}
