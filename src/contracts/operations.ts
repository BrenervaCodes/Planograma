export const clusterBases = {
  size: 'Porte',
  region: 'Região',
  banner: 'Bandeira',
  sales: 'Volume de vendas',
  format: 'Formato',
  assortment: 'Sortimento',
  profile: 'Perfil comercial',
  fixtures: 'Quantidade de equipamentos',
  custom: 'Personalizado',
} as const

export type ClusterBasis = keyof typeof clusterBases

export interface ClusterFields {
  name: string
  description: string
  basis: ClusterBasis
  storeIds: string[]
}

export interface Cluster extends ClusterFields {
  id: string
  revision: number
  updatedAt: string
}

export type ClusterUpdate = ClusterFields & { revision: number }

export const productUnits = { un: 'Unidade', kg: 'Quilograma', l: 'Litro' } as const
export type ProductUnit = keyof typeof productUnits

export interface Dimensions {
  width: number
  height: number
  depth: number
}

export interface ProductFields {
  sku: string
  ean: string | null
  name: string
  category: string
  brand: string
  supplier: string
  unit: ProductUnit
  dimensions: Dimensions | null
  imageId: string | null
  active: boolean
}

export interface Product extends ProductFields {
  id: string
  updatedAt: string
}

export type ProductWrite = Omit<ProductFields, 'imageId'> & { imageId?: string | null }

export interface AssortmentItem {
  productId: string
  sku: string
  name: string
  category: string
  unit: ProductUnit
  stock: number
  price: number
  active: boolean
}

export const fixtureTypes = {
  gondola: 'Gôndola',
  endcap: 'Ponta de gôndola',
  cooler: 'Refrigerador',
  freezer: 'Congelador',
  display: 'Expositor',
} as const

export type FixtureType = keyof typeof fixtureTypes

export interface FixtureFields {
  code: string
  name: string
  type: FixtureType
  dimensions: Dimensions
  shelfCount: number
  active: boolean
}

export interface Fixture extends FixtureFields {
  id: string
  updatedAt: string
  geometryConfigured?: boolean
}

export interface StoreFixture extends Fixture {
  assignmentId: string
  assignmentRevision: number
  assignmentActive: boolean
  modelActive: boolean
  aisle: string
  position: string
  category: string
}

export interface StoreFixtureFields {
  fixtureId: string
  aisle: string
  position: string
  category: string
  active: boolean
}

export const executionStatuses = {
  pending: 'Pendente',
  in_progress: 'Em andamento',
  done: 'Concluída',
} as const

export interface StoreExecution {
  id: string
  publicationId: string
  planogramId: string
  planogram: string
  status: keyof typeof executionStatuses
  dueAt: string
  executionRate: number
  completedAt: string | null
}

export interface StoreIndicators {
  updatedAt: string
  activeSkus: number
  fixtures: number
  linkedPlanograms: number
  publications: number
  pendingExecutions: number
  completedExecutions: number
  executionRate: number | null
}
