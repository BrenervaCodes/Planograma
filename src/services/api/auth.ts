import type {
  AuthAction,
  AuthActionRequest,
  AuthActionResponse,
  Session,
} from '../../contracts/workspace'
import { request } from './client'

export const authApi = {
  session: (signal?: AbortSignal) => request<Session>('/auth/session', { signal, anonymous: true }),
  login: (email: string, password: string) =>
    request<Session>('/auth/login', { method: 'POST', body: { email, password }, anonymous: true }),
  logout: () => request<void>('/auth/logout', { method: 'POST' }),
  switchCompany: (companyId: string) =>
    request<Session>('/auth/company', { method: 'POST', body: { companyId } }),
  action: (action: AuthAction, body: AuthActionRequest) =>
    request<AuthActionResponse>(`/auth/${action}`, { method: 'POST', body, anonymous: true }),
}
