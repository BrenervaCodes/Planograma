import { Badge } from '../../components/ui/controls'
import { importStatuses } from '../../contracts/imports'
import type { ImportStatus } from '../../contracts/imports'

const tones = {
  uploaded: 'neutral',
  validated: 'blue',
  processing: 'blue',
  completed: 'green',
  completed_with_errors: 'amber',
  failed: 'amber',
} as const

export function ImportStatusBadge({ status }: { status: ImportStatus }) {
  return <Badge tone={tones[status]}>{importStatuses[status]}</Badge>
}
