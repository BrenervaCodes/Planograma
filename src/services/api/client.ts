import { apiBase, mocksEnabled } from '../../app/config/env'

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

export interface CompanyScope {
  companyId: string
  storeIds?: readonly string[]
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  scope?: CompanyScope
  params?: Record<string, string | number | undefined>
  signal?: AbortSignal
  anonymous?: boolean
  responseType?: 'blob'
}

let onExpired: (() => void) | undefined

export function setSessionExpiryHandler(handler: (() => void) | undefined) {
  onExpired = handler
}

function missingDemoResponse(response: Response, url: URL) {
  return (
    url.origin === window.location.origin &&
    response.status === 404 &&
    !response.headers.get('Content-Type')?.includes('json')
  )
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const url = new URL(`${apiBase}${path}`, window.location.origin)
  for (const [key, value] of Object.entries(options.params ?? {})) {
    if (value !== undefined && value !== '') url.searchParams.set(key, String(value))
  }
  const headers = new Headers({ Accept: 'application/json' })
  if (options.scope) {
    headers.set('X-Company-Id', options.scope.companyId)
    for (const id of options.scope.storeIds ?? []) url.searchParams.append('storeId', id)
  }
  const isMultipart = options.body instanceof FormData
  if (options.body !== undefined && !isMultipart) headers.set('Content-Type', 'application/json')
  const body = isMultipart
    ? (options.body as FormData)
    : options.body === undefined
      ? undefined
      : JSON.stringify(options.body)

  const method = options.method ?? 'GET'
  const init: RequestInit = {
    method,
    headers,
    credentials: 'include',
    signal: options.signal,
    body,
  }
  let response: Response
  try {
    response = await fetch(url, init)
    if (import.meta.env.DEV && mocksEnabled && missingDemoResponse(response, url)) {
      options.signal?.throwIfAborted()
      const { reconnectMockWorker } = await import('../../mocks/browser')
      const reconnected = await reconnectMockWorker()
      options.signal?.throwIfAborted()
      if (reconnected && method === 'GET') response = await fetch(url, init)
      if (missingDemoResponse(response, url)) {
        throw new ApiError(
          response.status,
          'DEMO_API_UNAVAILABLE',
          reconnected && method !== 'GET'
            ? 'A demonstração foi reconectada. Tente a operação novamente.'
            : 'A demonstração perdeu a conexão nesta aba. Abra o Prateleira em uma nova aba e tente novamente.',
        )
      }
    }
  } catch (error) {
    if (options.signal?.aborted || error instanceof ApiError) throw error
    throw new ApiError(0, 'NETWORK_ERROR', 'Não foi possível se conectar. Tente novamente.')
  }
  options.signal?.throwIfAborted()

  if (!response.ok) {
    if (response.status === 401 && !options.anonymous) onExpired?.()
    const payload: unknown = await response.json().catch(() => null)
    const envelope =
      payload && typeof payload === 'object' && 'error' in payload ? payload.error : undefined
    const code =
      envelope &&
      typeof envelope === 'object' &&
      'code' in envelope &&
      typeof envelope.code === 'string'
        ? envelope.code
        : 'HTTP_ERROR'
    const message =
      envelope &&
      typeof envelope === 'object' &&
      'message' in envelope &&
      typeof envelope.message === 'string'
        ? envelope.message
        : 'O serviço não conseguiu concluir a solicitação.'
    throw new ApiError(response.status, code, message)
  }

  if (response.status === 204) return undefined as T
  try {
    return (await (options.responseType === 'blob' ? response.blob() : response.json())) as T
  } catch (error) {
    if (options.signal?.aborted) throw error
    throw new ApiError(
      response.status,
      'INVALID_RESPONSE',
      'O serviço retornou uma resposta em formato inesperado.',
    )
  }
}
