import { HttpResponse } from 'msw'
import { apiBase } from '../app/config/env'
import type { Page } from '../contracts/workspace'

export const route = (path: string) => `${apiBase.startsWith('/') ? '*' : ''}${apiBase}${path}`
export const error = (status: number, code: string, message: string) =>
  HttpResponse.json({ error: { code, message } }, { status })

export function page<T>(rows: T[], url: URL): Page<T> {
  const read = (key: string, fallback: number) => {
    const value = Number(url.searchParams.get(key))
    return Number.isSafeInteger(value) && value > 0 ? value : fallback
  }
  const page = read('page', 1)
  const pageSize = Math.min(100, read('pageSize', 10))
  return {
    items: rows.slice((page - 1) * pageSize, page * pageSize),
    page,
    pageSize,
    total: rows.length,
  }
}

export const normalize = (value: string) =>
  value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLocaleLowerCase('pt-BR')
export const matches = (text: string, url: URL) =>
  normalize(text).includes(normalize(url.searchParams.get('search')?.trim() || ''))
export const selectedStores = (url: URL) => url.searchParams.getAll('storeId')
export const inStores = (ids: string[], url: URL) => {
  const selected = selectedStores(url)
  return !selected.length || selected.some((id) => ids.includes(id))
}
export const statusMatches = (status: string, url: URL) => matchesParam(status, 'status', url)
export const matchesParam = (value: string, key: string, url: URL) =>
  !url.searchParams.get(key) || url.searchParams.get(key) === value
