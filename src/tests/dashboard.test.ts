import { describe, expect, it } from 'vitest'
import { seedTenant, summarize } from '../mocks/data'

describe('indicadores de demonstração', () => {
  it('consolida somente lojas e categorias do filtro aplicado', () => {
    const tenant = seedTenant('horizonte', false)
    const selected = [tenant.workspace.stores[0].id]
    const result = summarize(tenant, { days: 30, category: 'Refrigerantes' }, selected)
    const list = tenant.planograms.filter(
      (item) => item.storeIds.includes(selected[0]) && item.category === 'Refrigerantes',
    )
    expect(result.metrics.stores.value).toBe(1)
    expect(Object.values(result.distribution).reduce((sum, count) => sum + count, 0)).toBe(
      list.length,
    )
    expect(
      result.recent.every(
        (item) => item.category === 'Refrigerantes' && item.storeIds.includes(selected[0]),
      ),
    ).toBe(true)
  })

  it('retorna séries vazias de volume para lojas fora do contexto', () => {
    const result = summarize(seedTenant('aurora', true), { days: 7 }, ['horizonte-loja-1'])
    expect(result.metrics.stores.value).toBe(0)
    expect(result.trend).toHaveLength(7)
    expect(result.trend.every((item) => item.completed === 0 && item.scheduled === 0)).toBe(true)
    expect(result.recent).toEqual([])
  })
})
