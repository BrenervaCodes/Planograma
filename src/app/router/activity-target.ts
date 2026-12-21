export function isActivityTarget(target: string | undefined): target is string {
  return Boolean(target && /^\/(?:planogramas(?:\/[\w-]+)?|publicacoes|lojas)$/.test(target))
}
