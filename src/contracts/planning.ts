import type { FixtureGeometry } from './fixture-geometry'
import type { Dimensions } from './operations'
import type { Planogram } from './workspace'

export const projectStatuses = {
  planned: 'Planejado',
  in_progress: 'Em andamento',
  completed: 'Concluído',
  archived: 'Arquivado',
} as const

export const projectPriorities = { low: 'Baixa', normal: 'Normal', high: 'Alta' } as const
export const maxPlacements = 500
export const maxPlacementCount = 100
export const draftViewPermissions = ['PLANOGRAM_VIEW', 'STORE_VIEW', 'PRODUCT_VIEW'] as const

export interface ProjectFields {
  name: string
  description: string
  objective: string
  category: string
  storeIds: string[]
  clusterIds: string[]
  owners: string[]
  priority: keyof typeof projectPriorities
  status: keyof typeof projectStatuses
  startDate: string
  dueDate: string
}

export interface Project extends ProjectFields {
  id: string
  revision: number
  updatedAt: string
}

interface DraftTarget {
  name: string
  projectId?: string
  storeId: string
}

export type DraftOrigin =
  { kind: 'blank' } | { kind: 'copy'; storeId: string; planogramId: string; revision: number }

export type DraftCreate = DraftTarget &
  (
    | { category: string; origin: DraftOrigin; assignmentId?: never }
    | { assignmentId: string; category?: never; origin?: never }
  )

export interface PlanogramReference {
  id: string
  name: string
  code: string
  updatedAt: string
  revision: number
}

export type DraftGeometry = Pick<FixtureGeometry, 'dimensions' | 'modules'>

export interface DraftEquipment {
  fixtureId?: string
  assignmentId?: string
  name: string
  aisle?: string
  position?: string
  geometry: Pick<FixtureGeometry, 'revision' | 'dimensions' | 'modules'>
}

export interface PlacementFields {
  id: string
  productId: string
  shelfId: string
  x: number
  rotation: 0 | 90
  facings: number
  rows: number
  stacks: number
}

export interface Placement extends PlacementFields {
  product: { sku: string; name: string; dimensions: Dimensions }
}

export type DraftPlacementWrite = PlacementFields & { copiedFrom?: string }

export interface DraftRevision {
  revision: number
}

export interface DraftDuplicate extends DraftRevision {
  name: string
}

export interface DraftWrite {
  revision: number
  placements: DraftPlacementWrite[]
  geometry?: DraftGeometry
}

export interface DraftDocument {
  schemaVersion: 1
  units: 'mm'
  revision: number
  storeId: string
  equipment: DraftEquipment
  placements: Placement[]
  source?: Extract<DraftOrigin, { kind: 'copy' }>
}

export interface PlanogramDraft {
  planogram: Planogram
  projectStatus?: Project['status']
  document: DraftDocument
}
