import type { PlanogramStatus } from '../../contracts/workspace'

export const statusLabels = {
  published: 'Publicado',
  review: 'Em aprovação',
  approved: 'Aprovado',
  draft: 'Em edição',
  executed: 'Executado',
} satisfies Record<PlanogramStatus, string>
