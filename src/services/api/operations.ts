import type {
  AssortmentItem,
  Cluster,
  ClusterFields,
  ClusterUpdate,
  Fixture,
  FixtureFields,
  Product,
  ProductWrite,
  StoreExecution,
  StoreFixture,
  StoreFixtureFields,
  StoreIndicators,
} from '../../contracts/operations'
import type { FixtureGeometry, FixtureGeometryWrite } from '../../contracts/fixture-geometry'
import type { ListFilters, Page } from '../../contracts/workspace'
import type { CompanyScope } from './client'
import { request } from './client'

const storePath = (id: string) => `/stores/${encodeURIComponent(id)}`

export const operationsApi = {
  storeFixtures: (
    scope: CompanyScope,
    id: string,
    filters: ListFilters & { geometry?: 'configured' },
    signal?: AbortSignal,
  ) =>
    request<Page<StoreFixture>>(`${storePath(id)}/fixtures`, {
      scope,
      params: { ...filters },
      signal,
    }),
  allocateFixture: (scope: CompanyScope, storeId: string, fields: StoreFixtureFields) =>
    request<StoreFixture>(`${storePath(storeId)}/fixtures`, {
      scope,
      method: 'POST',
      body: fields,
    }),
  updateStoreFixture: (
    scope: CompanyScope,
    storeId: string,
    assignmentId: string,
    fields: StoreFixtureFields & { revision: number },
  ) =>
    request<StoreFixture>(`${storePath(storeId)}/fixtures/${encodeURIComponent(assignmentId)}`, {
      scope,
      method: 'PATCH',
      body: fields,
    }),
  storeAssortment: (
    scope: CompanyScope,
    id: string,
    filters: ListFilters & { category?: string },
    signal?: AbortSignal,
  ) =>
    request<Page<AssortmentItem>>(`${storePath(id)}/assortment`, {
      scope,
      params: { ...filters },
      signal,
    }),
  storeExecutions: (scope: CompanyScope, id: string, filters: ListFilters, signal?: AbortSignal) =>
    request<Page<StoreExecution>>(`${storePath(id)}/executions`, {
      scope,
      params: { ...filters },
      signal,
    }),
  storeIndicators: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<StoreIndicators>(`${storePath(id)}/indicators`, { scope, signal }),
  clusters: (
    scope: CompanyScope,
    filters: ListFilters & { basis?: string },
    signal?: AbortSignal,
  ) => request<Page<Cluster>>('/clusters', { scope, params: { ...filters }, signal }),
  cluster: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Cluster>(`/clusters/${encodeURIComponent(id)}`, { scope, signal }),
  createCluster: (scope: CompanyScope, fields: ClusterFields) =>
    request<Cluster>('/clusters', { scope, method: 'POST', body: fields }),
  updateCluster: (scope: CompanyScope, id: string, fields: ClusterUpdate) =>
    request<Cluster>(`/clusters/${encodeURIComponent(id)}`, {
      scope,
      method: 'PATCH',
      body: fields,
    }),
  products: (
    scope: CompanyScope,
    filters: ListFilters & { category?: string; identifier?: string; image?: 'linked' | 'missing' },
    signal?: AbortSignal,
  ) => request<Page<Product>>('/products', { scope, params: { ...filters }, signal }),
  product: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Product>(`/products/${encodeURIComponent(id)}`, { scope, signal }),
  saveProduct: (scope: CompanyScope, fields: ProductWrite, id?: string) =>
    request<Product>(id ? `/products/${encodeURIComponent(id)}` : '/products', {
      scope,
      method: id ? 'PATCH' : 'POST',
      body: fields,
    }),
  fixtures: (scope: CompanyScope, filters: ListFilters & { type?: string }, signal?: AbortSignal) =>
    request<Page<Fixture>>('/fixtures', { scope, params: { ...filters }, signal }),
  fixture: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Fixture>(`/fixtures/${encodeURIComponent(id)}`, { scope, signal }),
  fixtureGeometry: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<FixtureGeometry>(`/fixtures/${encodeURIComponent(id)}/geometry`, { scope, signal }),
  saveFixtureGeometry: (scope: CompanyScope, id: string, fields: FixtureGeometryWrite) =>
    request<FixtureGeometry>(`/fixtures/${encodeURIComponent(id)}/geometry`, {
      scope,
      method: 'PATCH',
      body: fields,
    }),
  saveFixture: (scope: CompanyScope, fields: FixtureFields, id?: string) =>
    request<Fixture>(id ? `/fixtures/${encodeURIComponent(id)}` : '/fixtures', {
      scope,
      method: id ? 'PATCH' : 'POST',
      body: fields,
    }),
}
