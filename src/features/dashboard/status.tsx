import type { PlanogramStatus } from '../../contracts/workspace'
import { Badge } from '../../components/ui/controls'
import { statusLabels } from './labels'
const tones = {
  published: 'green',
  review: 'amber',
  approved: 'green',
  draft: 'neutral',
  executed: 'blue',
} as const

export function PlanogramBadge({ status }: { status: PlanogramStatus }) {
  return <Badge tone={tones[status]}>{statusLabels[status]}</Badge>
}
