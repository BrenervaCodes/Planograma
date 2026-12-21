import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import { clusterBases } from '../contracts/operations'
import type { Cluster, ClusterBasis, Fixture, Product } from '../contracts/operations'
import type { Permission } from '../contracts/workspace'
import { fixtureFieldsSchema, productFieldsSchema } from '../contracts/catalog-validation'
import { geometryError, shelfCount } from '../engine/fixture-geometry'
import type { DemoTenant } from './data'
import {
  error,
  inStores,
  matches,
  matchesParam,
  normalize,
  page,
  route,
  statusMatches,
} from './http'
import { storeAssortment, storeExecutions, storeFixtures, storeIndicators } from './operations-data'
import { allowsCategory } from './catalog-library-data'

type ResolveCompany = (
  request: Request,
  permission?: Permission | readonly Permission[],
) => DemoTenant | Response

const clusterSchema = z.object({
  name: z.string().trim().min(2).max(100),
  description: z.string().trim().max(500),
  basis: z.enum(Object.keys(clusterBases) as ClusterBasis[]),
  storeIds: z.array(z.string().min(1)),
})
const updateSchema = clusterSchema.extend({ revision: z.number().int().positive() })
const activeStatus = (record: { active: boolean }) => (record.active ? 'active' : 'inactive')

export function operationalHandlers(company: ResolveCompany) {
  function scopedStore(request: Request, id: string, permission: Permission) {
    const tenant = company(request, ['STORE_VIEW', permission])
    if (tenant instanceof Response) return tenant
    const store = tenant.workspace.stores.find(
      (item) => item.id === id && inStores([id], new URL(request.url)),
    )
    return store
      ? tenant
      : error(404, 'STORE_NOT_FOUND', 'Loja indisponível no contexto selecionado.')
  }

  function materializeCluster(
    tenant: DemoTenant,
    cluster: DemoTenant['clusters'][number],
  ): Cluster {
    return {
      ...cluster,
      storeIds: tenant.workspace.stores
        .filter((store) => store.clusterIds.includes(cluster.id))
        .map((store) => store.id),
    }
  }

  async function saveCluster(request: Request, id?: string) {
    const tenant = company(request, ['CLUSTER_MANAGE', 'STORE_VIEW'])
    if (tenant instanceof Response) return tenant
    const payload: unknown = await request.json().catch(() => null)
    const parsed = id ? updateSchema.safeParse(payload) : clusterSchema.safeParse(payload)
    if (!parsed.success)
      return error(422, 'INVALID_CLUSTER', 'Revise o nome, o critério e as lojas do cluster.')
    const { storeIds, name, description, basis } = parsed.data
    const index = tenant.clusters.findIndex((cluster) => cluster.id === id)
    const current = tenant.clusters[index]
    if (id && !current) return error(404, 'CLUSTER_NOT_FOUND', 'Cluster não encontrado.')
    if (current && (!('revision' in parsed.data) || current.revision !== parsed.data.revision)) {
      return error(
        409,
        'STALE_CLUSTER',
        'O cluster foi alterado. Abra a versão mais recente antes de salvar novamente.',
      )
    }
    if (
      tenant.clusters.some(
        (cluster) => cluster.id !== id && normalize(cluster.name) === normalize(name),
      )
    ) {
      return error(409, 'DUPLICATE_CLUSTER_NAME', 'Já existe um cluster com esse nome na empresa.')
    }
    const stores = tenant.workspace.stores
    const knownIds = new Set(stores.map((store) => store.id))
    const members = new Set(storeIds)
    if ([...members].some((storeId) => !knownIds.has(storeId))) {
      return error(
        422,
        'INVALID_CLUSTER_STORES',
        'Uma ou mais lojas estão indisponíveis na empresa ativa.',
      )
    }
    const cluster = {
      id: id ?? crypto.randomUUID(),
      name,
      description,
      basis,
      revision: (current?.revision ?? 0) + 1,
      updatedAt: new Date().toISOString(),
    }
    if (id) tenant.clusters[index] = cluster
    else tenant.clusters.unshift(cluster)
    for (const store of stores) {
      const linked = store.clusterIds.includes(cluster.id)
      const selected = members.has(store.id)
      if (selected && !linked) store.clusterIds = [...store.clusterIds, cluster.id]
      if (!selected && linked)
        store.clusterIds = store.clusterIds.filter((clusterId) => clusterId !== cluster.id)
    }
    return HttpResponse.json(materializeCluster(tenant, cluster), { status: id ? 200 : 201 })
  }

  async function saveProduct(request: Request, id?: string) {
    const tenant = company(request, 'PRODUCT_EDIT')
    if (tenant instanceof Response) return tenant
    const parsed = productFieldsSchema
      .partial({ imageId: true })
      .safeParse(await request.json().catch(() => null))
    if (!parsed.success) return error(422, 'INVALID_PRODUCT', 'Revise os dados do produto.')
    const index = tenant.products.findIndex((item) => item.id === id)
    if (id && index === -1) return error(404, 'PRODUCT_NOT_FOUND', 'Produto não encontrado.')
    const current = tenant.products[index]
    if (
      !allowsCategory(
        tenant.categories.find((category) => category.name === parsed.data.category),
        current?.category,
      )
    )
      return error(
        422,
        'INVALID_PRODUCT_CATEGORY',
        'Selecione uma categoria disponível na empresa.',
      )
    const imageId =
      parsed.data.imageId === undefined ? (current?.imageId ?? null) : parsed.data.imageId
    if (imageId !== (current?.imageId ?? null)) {
      const authorized = company(request, 'IMAGE_VIEW')
      if (authorized instanceof Response) return authorized
      if (imageId && !tenant.images.some((image) => image.id === imageId && image.active)) {
        return error(422, 'IMAGE_UNAVAILABLE', 'Selecione uma imagem ativa da empresa atual.')
      }
    }
    if (
      tenant.products.some(
        (item) => item.id !== id && normalize(item.sku) === normalize(parsed.data.sku),
      )
    )
      return error(409, 'DUPLICATE_SKU', 'Já existe um produto com esse SKU na empresa.')
    if (
      parsed.data.ean &&
      tenant.products.some((item) => item.id !== id && item.ean === parsed.data.ean)
    )
      return error(
        409,
        'DUPLICATE_GTIN',
        'Já existe um produto com esse código de barras na empresa.',
      )
    const product: Product = {
      ...parsed.data,
      imageId,
      id: id ?? crypto.randomUUID(),
      updatedAt: new Date().toISOString(),
    }
    if (id) tenant.products[index] = product
    else tenant.products.unshift(product)
    return HttpResponse.json(product, { status: id ? 200 : 201 })
  }

  async function saveFixture(request: Request, id?: string) {
    const tenant = company(request, 'FIXTURE_MANAGE')
    if (tenant instanceof Response) return tenant
    const parsed = fixtureFieldsSchema.safeParse(await request.json().catch(() => null))
    if (!parsed.success) return error(422, 'INVALID_FIXTURE', 'Revise os dados do equipamento.')
    const index = tenant.fixtures.findIndex((item) => item.id === id)
    if (id && index === -1) return error(404, 'FIXTURE_NOT_FOUND', 'Equipamento não encontrado.')
    if (
      tenant.fixtures.some(
        (item) => item.id !== id && normalize(item.code) === normalize(parsed.data.code),
      )
    )
      return error(
        409,
        'DUPLICATE_FIXTURE_CODE',
        'Já existe um equipamento com esse código na empresa.',
      )
    const layout = id ? tenant.fixtureLayouts.get(id) : undefined
    if (layout?.modules) {
      const message = geometryError(parsed.data.dimensions, layout.modules)
      if (message) return error(422, 'FIXTURE_DIMENSIONS_CONFLICT', message)
    }
    const fixture: Fixture = {
      ...parsed.data,
      ...(layout?.modules && { shelfCount: shelfCount(layout.modules), geometryConfigured: true }),
      id: id ?? crypto.randomUUID(),
      updatedAt: new Date().toISOString(),
    }
    if (id) {
      tenant.fixtures[index] = fixture
      tenant.fixtureLayouts.set(id, { ...layout, revision: crypto.randomUUID() })
    } else tenant.fixtures.unshift(fixture)
    return HttpResponse.json(fixture, { status: id ? 200 : 201 })
  }

  return [
    http.get(route('/stores/:id/fixtures'), ({ request, params }) => {
      const id = String(params.id)
      const tenant = scopedStore(request, id, 'FIXTURE_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      return HttpResponse.json(
        page(
          storeFixtures(tenant, id).filter(
            (item) =>
              matches(
                `${item.code} ${item.name} ${item.aisle} ${item.position} ${item.category}`,
                url,
              ) &&
              (url.searchParams.get('geometry') !== 'configured' ||
                (item.geometryConfigured && item.shelfCount > 0)) &&
              statusMatches(activeStatus(item), url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/stores/:id/assortment'), ({ request, params }) => {
      const id = String(params.id)
      const tenant = scopedStore(request, id, 'PRODUCT_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      return HttpResponse.json(
        page(
          storeAssortment(tenant, id).filter(
            (item) =>
              matches(`${item.sku} ${item.name} ${item.category}`, url) &&
              statusMatches(activeStatus(item), url) &&
              matchesParam(item.category, 'category', url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/stores/:id/executions'), ({ request, params }) => {
      const id = String(params.id)
      const tenant = scopedStore(request, id, 'EXECUTION_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      return HttpResponse.json(
        page(
          storeExecutions(tenant, id).filter(
            (item) => matches(item.planogram, url) && statusMatches(item.status, url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/stores/:id/indicators'), ({ request, params }) => {
      const id = String(params.id)
      const tenant = scopedStore(request, id, 'DASHBOARD_VIEW')
      return tenant instanceof Response ? tenant : HttpResponse.json(storeIndicators(tenant, id))
    }),
    http.get(route('/clusters'), ({ request }) => {
      const tenant = company(request, 'CLUSTER_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const records = tenant.clusters.filter(
        (item) =>
          matches(`${item.name} ${item.description}`, url) &&
          matchesParam(item.basis, 'basis', url),
      )
      return HttpResponse.json(
        page(
          records.map((item) => materializeCluster(tenant, item)),
          url,
        ),
      )
    }),
    http.get(route('/clusters/:id'), ({ request, params }) => {
      const tenant = company(request, 'CLUSTER_VIEW')
      if (tenant instanceof Response) return tenant
      const record = tenant.clusters.find((item) => item.id === params.id)
      return record
        ? HttpResponse.json(materializeCluster(tenant, record))
        : error(404, 'CLUSTER_NOT_FOUND', 'Cluster não encontrado.')
    }),
    http.post(route('/clusters'), ({ request }) => saveCluster(request)),
    http.patch(route('/clusters/:id'), ({ request, params }) =>
      saveCluster(request, String(params.id)),
    ),
    http.get(route('/products'), ({ request }) => {
      const tenant = company(request, 'PRODUCT_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const identifier = normalize(url.searchParams.get('identifier')?.trim() ?? '')
      return HttpResponse.json(
        page(
          tenant.products.filter(
            (item) =>
              matches(
                `${item.sku} ${item.ean ?? ''} ${item.name} ${item.category} ${item.brand} ${item.supplier}`,
                url,
              ) &&
              (!identifier || normalize(item.sku) === identifier || item.ean === identifier) &&
              matchesParam(item.imageId ? 'linked' : 'missing', 'image', url) &&
              statusMatches(activeStatus(item), url) &&
              matchesParam(item.category, 'category', url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/products/:id'), ({ request, params }) => {
      const tenant = company(request, 'PRODUCT_VIEW')
      if (tenant instanceof Response) return tenant
      const product = tenant.products.find((item) => item.id === params.id)
      return product
        ? HttpResponse.json(product)
        : error(404, 'PRODUCT_NOT_FOUND', 'Produto não encontrado.')
    }),
    http.post(route('/products'), ({ request }) => saveProduct(request)),
    http.patch(route('/products/:id'), ({ request, params }) =>
      saveProduct(request, String(params.id)),
    ),
    http.get(route('/fixtures'), ({ request }) => {
      const tenant = company(request, 'FIXTURE_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      return HttpResponse.json(
        page(
          tenant.fixtures.filter(
            (item) =>
              matches(`${item.code} ${item.name}`, url) &&
              statusMatches(activeStatus(item), url) &&
              matchesParam(item.type, 'type', url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/fixtures/:id'), ({ request, params }) => {
      const tenant = company(request, 'FIXTURE_VIEW')
      if (tenant instanceof Response) return tenant
      const fixture = tenant.fixtures.find((item) => item.id === params.id)
      return fixture
        ? HttpResponse.json(fixture)
        : error(404, 'FIXTURE_NOT_FOUND', 'Equipamento não encontrado.')
    }),
    http.post(route('/fixtures'), ({ request }) => saveFixture(request)),
    http.patch(route('/fixtures/:id'), ({ request, params }) =>
      saveFixture(request, String(params.id)),
    ),
  ]
}
