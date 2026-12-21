import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Copy, Pencil, Trash2 } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Busy, Button, Dialog, ErrorState } from '../../components/ui/controls'
import type { Planogram } from '../../contracts/workspace'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { planningApi } from '../../services/api/planning'
import { useMembership, useWorkspace } from '../../stores/workspace'

type Action = 'duplicate' | 'reopen' | 'delete'

const labels: Record<Action, { title: string; submit: string }> = {
  duplicate: { title: 'Duplicar planograma', submit: 'Duplicar e abrir editor' },
  reopen: { title: 'Editar planograma aprovado', submit: 'Abrir nova revisão' },
  delete: { title: 'Excluir planograma', submit: 'Confirmar exclusão' },
}

export function PlanogramActions({
  planogram,
  back,
  canDuplicate,
}: {
  planogram: Planogram
  back: string
  canDuplicate: (storeId: string) => boolean
}) {
  const id = planogram.id
  const navigate = useNavigate()
  const session = useWorkspace((state) => state.session)
  const scope = useCompanyScope()
  const permissions = useMembership()?.permissions ?? []
  const query = useCompanyQuery(['draft', id], (context, signal) =>
    planningApi.draft(context, id, signal),
  )
  const [action, setAction] = useState<{ kind: Action; revision: number } | null>(null)
  const [name, setName] = useState('')
  const mutation = useMutation({
    mutationFn: async ({ kind, revision }: NonNullable<typeof action>) => {
      if (kind === 'delete') {
        await planningApi.deleteDraft(scope, id, revision)
        return null
      }
      return kind === 'duplicate'
        ? planningApi.duplicateDraft(scope, id, { name, revision })
        : planningApi.reopenDraft(scope, id, { revision })
    },
    onSuccess: (result) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      if (result) {
        queryClient.setQueryData(
          ['company', scope.companyId, 'draft', result.planogram.id, scope.storeIds ?? []],
          result,
        )
        navigate(`/planogramas/${result.planogram.id}/editor`, { replace: true })
      } else {
        queryClient.removeQueries({ queryKey: ['company', scope.companyId, 'draft', id] })
        queryClient.removeQueries({ queryKey: ['company', scope.companyId, 'planogram', id] })
        navigate(back, { replace: true, state: { message: 'Planograma excluído.' } })
      }
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
    },
    onError: () => {
      void query.refetch()
    },
  })

  if (!query.data)
    return query.isError ? (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    ) : (
      <Busy />
    )

  const { document, projectStatus, planogram: current } = query.data
  const canEdit = permissions.includes('PLANOGRAM_EDIT') && projectStatus !== 'archived'
  const canDelete =
    permissions.includes('PLANOGRAM_DELETE') &&
    projectStatus !== 'archived' &&
    (current.status === 'draft' || current.status === 'approved')
  const open = (kind: Action) => {
    mutation.reset()
    if (kind === 'duplicate') setName(`${current.name.slice(0, 111)} — cópia`)
    setAction({ kind, revision: document.revision })
  }
  const close = () => {
    if (!mutation.isPending) setAction(null)
  }

  return (
    <div className="planning-actions" aria-label="Ações do planograma">
      {canEdit && current.status === 'draft' ? (
        <Link to={`/planogramas/${id}/editor`} className="button button--primary">
          <Pencil size={16} /> Editar planograma
        </Link>
      ) : (
        <Link to={`/planogramas/${id}/editor`} className="button button--secondary">
          Ver disposição
        </Link>
      )}
      {canEdit && current.status === 'approved' && (
        <Button variant="primary" onClick={() => open('reopen')}>
          <Pencil size={16} /> Editar planograma
        </Button>
      )}
      {permissions.includes('PLANOGRAM_CREATE') && canDuplicate(document.storeId) && (
        <Button onClick={() => open('duplicate')}>
          <Copy size={16} /> Duplicar planograma
        </Button>
      )}
      {canDelete && (
        <Button onClick={() => open('delete')}>
          <Trash2 size={16} /> Excluir planograma
        </Button>
      )}
      {action && (
        <Dialog title={labels[action.kind].title} close={close}>
          <form
            className="store-form"
            onSubmit={(event) => {
              event.preventDefault()
              if (
                !mutation.isPending &&
                action.revision === document.revision &&
                (action.kind !== 'duplicate' || name.trim())
              )
                mutation.mutate(action)
            }}
          >
            {mutation.error && <ErrorState error={mutation.error} />}
            {action.kind === 'duplicate' && (
              <label>
                Nome da cópia
                <input
                  className="field-input"
                  value={name}
                  required
                  maxLength={120}
                  disabled={mutation.isPending}
                  onChange={(event) => setName(event.target.value)}
                />
              </label>
            )}
            {action.kind === 'reopen' && (
              <p>
                Uma nova versão do planograma volta para rascunho. A disposição aprovada fica no
                histórico de aprovações.
              </p>
            )}
            {action.kind === 'delete' && (
              <p>
                Excluir <strong>{current.name}</strong> da lista da loja? As decisões de aprovação
                ficam no histórico.
              </p>
            )}
            <div className="form-actions">
              <Button onClick={close} disabled={mutation.isPending}>
                Cancelar
              </Button>
              <Button
                variant="primary"
                type="submit"
                disabled={
                  mutation.isPending ||
                  action.revision !== document.revision ||
                  (action.kind === 'duplicate' && !name.trim())
                }
              >
                {mutation.isPending ? 'Aguarde…' : labels[action.kind].submit}
              </Button>
            </div>
          </form>
        </Dialog>
      )}
    </div>
  )
}
