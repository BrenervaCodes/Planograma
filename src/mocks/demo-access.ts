import type { Session } from '../contracts/workspace'
import { request } from '../services/api/client'

export const enterDemoWorkspace = () =>
  request<Session>('/auth/demo-session', { method: 'POST', anonymous: true })
