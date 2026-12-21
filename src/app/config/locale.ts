import type { Dimensions } from '../../contracts/operations'
const locale = 'pt-BR'
const timeZone = 'America/Sao_Paulo'

export const number = new Intl.NumberFormat(locale)
export const decimal = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 })
export const currency = new Intl.NumberFormat(locale, { style: 'currency', currency: 'BRL' })
const shortDate = new Intl.DateTimeFormat(locale, { day: '2-digit', month: 'short', timeZone })
const dateTime = new Intl.DateTimeFormat(locale, {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone,
})
const clock = new Intl.DateTimeFormat(locale, { timeStyle: 'short', timeZone })
const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })

export const formatDate = (value: string) => shortDate.format(new Date(value)).replace('.', '')
export const formatDateTime = (value: string) => dateTime.format(new Date(value))
export const formatTime = (value: string) => clock.format(new Date(value))
export const formatDimensions = ({ width, height, depth }: Dimensions) =>
  `${number.format(width)} × ${number.format(height)} × ${number.format(depth)} mm`

export function formatRelative(value: string) {
  const minutes = Math.round((new Date(value).getTime() - Date.now()) / 60_000)
  if (Math.abs(minutes) < 60) return relative.format(minutes, 'minute')
  const hours = Math.round(minutes / 60)
  if (Math.abs(hours) < 24) return relative.format(hours, 'hour')
  const days = Math.round(hours / 24)
  return Math.abs(days) < 7 ? relative.format(days, 'day') : formatDate(value)
}

export const initials = (value: string) =>
  value
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => word[0])
    .join('')
    .toUpperCase()
