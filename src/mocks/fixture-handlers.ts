import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import type { FixtureGeometry } from '../contracts/fixture-geometry'
import { moduleListSchema } from '../contracts/fixture-geometry-validation'
import type { Fixture } from '../contracts/operations'
import type { Permission } from '../contracts/workspace'
import { defaultModules, geometryError, shelfCount } from '../engine/fixture-geometry'
import { allowsCategory } from './catalog-library-data'
import type { DemoTenant } from './data'
import { error, inStores, normalize, route } from './http'
import { projectStoreFixture } from './operations-data'

type ResolveCompany = (
  request: Request,
  permission: Permission | readonly Permission[],
) => DemoTenant | Response

const geometryWrite = z.object({
  revision: z.string().min(1),
  modules: moduleListSchema.min(1),
})

const allocationFields = z.object({
  fixtureId: z.string().min(1),
  aisle: z.string().trim().min(1).max(60),
  position: z.string().trim().min(1).max(40),
  category: z.string().trim().max(120),
  active: z.boolean(),
})
const allocationUpdate = allocationFields.extend({ revision: z.number().int().positive() })

export function fixtureGeometry(tenant: DemoTenant, fixture: Fixture): FixtureGeometry {
  const layout = tenant.fixtureLayouts.get(fixture.id)
  return {
    revision: layout?.revision ?? fixture.updatedAt,
    dimensions: fixture.dimensions,
    configured: Boolean(layout?.modules),
    modules: layout?.modules ?? defaultModules(fixture),
  }
}

export function fixtureHandlers(company: ResolveCompany) {
  async function saveGeometry(request: Request, id: string) {
    const payload: unknown = await request.json().catch(() => null)
    const tenant = company(request, ['FIXTURE_VIEW', 'FIXTURE_MANAGE'])
    if (tenant instanceof Response) return tenant
    const index = tenant.fixtures.findIndex((item) => item.id === id)
    const fixture = tenant.fixtures[index]
    if (!fixture) return error(404, 'FIXTURE_NOT_FOUND', 'Equipamento não encontrado.')
    const parsed = geometryWrite.safeParse(payload)
    if (!parsed.success)
      return error(422, 'INVALID_FIXTURE_GEOMETRY', 'Revise os campos da geometria.')
    const { revision, modules } = parsed.data
    if (revision !== fixtureGeometry(tenant, fixture).revision)
      return error(
        409,
        'STALE_FIXTURE_GEOMETRY',
        'O equipamento foi alterado. Reabra a geometria para obter a versão atual.',
      )
    const message = geometryError(fixture.dimensions, modules)
    if (message) return error(422, 'INVALID_FIXTURE_GEOMETRY', message)

    const updated = {
      ...fixture,
      shelfCount: shelfCount(modules),
      geometryConfigured: true,
      updatedAt: new Date().toISOString(),
    }
    tenant.fixtureLayouts.set(id, { revision: crypto.randomUUID(), modules })
    tenant.fixtures[index] = updated
    return HttpResponse.json(fixtureGeometry(tenant, updated))
  }

  async function saveAllocation(request: Request, storeId: string, id?: string) {
    const payload: unknown = await request.json().catch(() => null)
    const tenant = company(request, ['STORE_VIEW', 'STORE_MANAGE', 'FIXTURE_VIEW'])
    if (tenant instanceof Response) return tenant
    if (
      !inStores([storeId], new URL(request.url)) ||
      !tenant.workspace.stores.some((store) => store.id === storeId)
    )
      return error(404, 'STORE_NOT_FOUND', 'Loja indisponível no contexto selecionado.')

    const index = tenant.fixtureAssignments.findIndex(
      (item) => item.id === id && item.storeId === storeId,
    )
    const current = tenant.fixtureAssignments[index]
    if (id && !current)
      return error(404, 'FIXTURE_ASSIGNMENT_NOT_FOUND', 'Alocação não encontrada nesta loja.')
    const parsed = id ? allocationUpdate.safeParse(payload) : allocationFields.safeParse(payload)
    if (!parsed.success)
      return error(
        422,
        'INVALID_FIXTURE_ASSIGNMENT',
        'Revise o equipamento, o corredor e a posição.',
      )
    if (current && (!('revision' in parsed.data) || current.revision !== parsed.data.revision))
      return error(
        409,
        'STALE_FIXTURE_ASSIGNMENT',
        'A alocação foi alterada. Reabra a alocação para obter a versão atual.',
      )

    const { fixtureId, aisle, position, category, active } = parsed.data
    const fixture = tenant.fixtures.find((item) => item.id === fixtureId)
    if (
      !fixture ||
      (!fixture.active && (current?.fixtureId !== fixtureId || (active && !current?.active)))
    )
      return error(422, 'FIXTURE_UNAVAILABLE', 'Selecione um modelo ativo da empresa atual.')
    if (
      category &&
      !allowsCategory(
        tenant.categories.find((item) => item.name === category),
        current?.category,
      )
    )
      return error(
        422,
        'INVALID_FIXTURE_CATEGORY',
        'Selecione uma categoria disponível na empresa.',
      )
    if (
      active &&
      tenant.fixtureAssignments.some(
        (item) =>
          item.id !== id &&
          item.storeId === storeId &&
          item.active &&
          normalize(item.aisle) === normalize(aisle) &&
          normalize(item.position) === normalize(position),
      )
    )
      return error(
        409,
        'DUPLICATE_FIXTURE_POSITION',
        'Já existe uma alocação ativa nesse corredor e posição.',
      )

    const record = {
      id: id ?? crypto.randomUUID(),
      storeId,
      fixtureId,
      aisle,
      position,
      category,
      active,
      revision: (current?.revision ?? 0) + 1,
    }
    if (current) tenant.fixtureAssignments[index] = record
    else tenant.fixtureAssignments.unshift(record)
    return HttpResponse.json(projectStoreFixture(fixture, record), { status: current ? 200 : 201 })
  }

  return [
    http.get(route('/fixtures/:id/geometry'), ({ request, params }) => {
      const tenant = company(request, 'FIXTURE_VIEW')
      if (tenant instanceof Response) return tenant
      const fixture = tenant.fixtures.find((item) => item.id === params.id)
      return fixture
        ? HttpResponse.json(fixtureGeometry(tenant, fixture))
        : error(404, 'FIXTURE_NOT_FOUND', 'Equipamento não encontrado.')
    }),
    http.patch(route('/fixtures/:id/geometry'), ({ request, params }) =>
      saveGeometry(request, String(params.id)),
    ),
    http.post(route('/stores/:id/fixtures'), ({ request, params }) =>
      saveAllocation(request, String(params.id)),
    ),
    http.patch(route('/stores/:id/fixtures/:assignmentId'), ({ request, params }) =>
      saveAllocation(request, String(params.id), String(params.assignmentId)),
    ),
  ]
}
