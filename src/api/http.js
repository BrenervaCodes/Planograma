// Wrapper de fetch para a API do planograma.
//
// Este arquivo e o unico lugar que fala HTTP com o backend. As paginas usam
// src/api/auth.js e src/api/users.js, que chamam daqui.

const BASE = import.meta.env.VITE_API_URL ?? "http://localhost:8080/api";

/**
 * Erro de API, com o corpo que o backend devolve:
 * { error, message, request_id, details }
 */
export class ApiError extends Error {
  constructor({ status, error, message, details, requestId, retryAfter }) {
    super(message || error || `HTTP ${status}`);
    this.name = "ApiError";
    this.status = status;
    // `error` e o codigo estavel (validation_error, invalid_credentials, ...).
    // A UI decide comportamento por ele, nunca pela mensagem.
    this.error = error;
    this.details = details ?? [];
    this.requestId = requestId;
    // Segundos do Retry-After, quando o backend responde 429.
    this.retryAfter = retryAfter;
  }

  /** Primeira mensagem de erro do campo, ou undefined. */
  fieldError(field) {
    return this.details.find((d) => d.field === field)?.message;
  }

  /** Mapa { campo: mensagem } para preencher o formulario de uma vez. */
  fieldErrors() {
    const out = {};
    for (const d of this.details) {
      if (d.field && !out[d.field]) out[d.field] = d.message || "valor invalido";
    }
    return out;
  }
}

// Handler global de 401. Quem registra e o AuthContext: ele zera o estado, e o
// RequireAuth redireciona para /login por conta — nao ha navegacao imperativa aqui,
// que precisaria do router dentro de um modulo sem componente.
//
// Nao existe refresh token neste plano: um 401 significa "a sessao acabou", e a
// unica saida e logar de novo.
let onUnauthorized = null;

export function setUnauthorizedHandler(handler) {
  onUnauthorized = handler;
}

/**
 * Faz a requisicao e devolve o JSON, ou null em 204.
 *
 * @param {string} path caminho depois de VITE_API_URL, comecando com "/"
 * @param {object} [options]
 * @param {string} [options.method]
 * @param {object} [options.body] serializado como JSON
 * @param {AbortSignal} [options.signal]
 * @param {boolean} [options.allowUnauthorized] nao dispara o handler global de 401.
 *   Usado por `me()`, onde 401 e a resposta **normal** de quem nao esta logado —
 *   sem isso, o proprio check de sessao dispararia "sua sessao acabou" em loop.
 */
export async function request(path, options = {}) {
  const { method = "GET", body, signal, allowUnauthorized = false } = options;

  let response;
  try {
    response = await fetch(BASE + path, {
      method,
      // Obrigatorio: sem isto o cookie de sessao nao vai na requisicao nem e
      // aceito na resposta, porque a API roda em outra origem (:8080 contra :5173).
      credentials: "include",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch (cause) {
    // Rede fora, API derrubada, CORS bloqueado. Nao ha status para reportar.
    if (cause?.name === "AbortError") throw cause;
    throw new ApiError({
      status: 0,
      error: "network_error",
      message: "nao foi possivel falar com o servidor. Ele esta rodando?",
    });
  }

  if (response.status === 401 && !allowUnauthorized) {
    onUnauthorized?.();
  }

  if (response.status === 204) return null;

  const payload = await readJSON(response);

  if (!response.ok) {
    throw new ApiError({
      status: response.status,
      error: payload?.error,
      message: payload?.message,
      details: payload?.details,
      requestId: payload?.request_id,
      retryAfter: parseRetryAfter(response.headers.get("Retry-After")),
    });
  }

  return payload;
}

async function readJSON(response) {
  const text = await response.text();
  if (!text) return null;
  try {
    return JSON.parse(text);
  } catch {
    // Resposta que nao e JSON (um proxy no meio, por exemplo).
    return { message: text.slice(0, 200) };
  }
}

function parseRetryAfter(raw) {
  if (!raw) return undefined;
  const seconds = Number.parseInt(raw, 10);
  return Number.isFinite(seconds) ? seconds : undefined;
}

/** Mensagem pronta para o usuario, com o caso de 429 tratado. */
export function friendlyMessage(err) {
  if (!(err instanceof ApiError)) {
    return "algo deu errado. Tente de novo.";
  }
  if (err.status === 429) {
    const wait = err.retryAfter;
    return wait
      ? `muitas tentativas. Tente de novo em ${wait} segundo${wait === 1 ? "" : "s"}.`
      : "muitas tentativas. Espere um pouco e tente de novo.";
  }
  return err.message;
}
