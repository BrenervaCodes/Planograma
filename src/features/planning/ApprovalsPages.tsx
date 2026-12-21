import { useMemo, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Check, Undo2 } from 'lucide-react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { formatDateTime } from '../../app/config/locale'
import { queryClient } from '../../app/providers/session'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, Button, ErrorState } from '../../components/ui/controls'
import { approvalStatusLabels } from '../../contracts/approvals'
import type {
  Approval,
  ApprovalDecision,
  ApprovalDetail,
  ApprovalQueue,
} from '../../contracts/approvals'
import { shelfIndex } from '../../engine/planogram'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { approvalsApi } from '../../services/api/approvals'
import { workspaceApi } from '../../services/api/workspace'
import { useWorkspace } from '../../stores/workspace'
import { EditorInspector } from './EditorPanels'
import { PlanogramStage } from './PlanogramStage'

const queueLinks = {
  pending: '/aprovacoes',
  completed: '/aprovacoes?fila=concluidas',
} satisfies Record<ApprovalQueue, string>

function ApprovalBadge({ status }: { status: Approval['status'] }) {
  return (
    <Badge tone={status === 'approved' ? 'green' : status === 'pending' ? 'amber' : 'neutral'}>
      {approvalStatusLabels[status]}
    </Badge>
  )
}

function QueueTable({ queue }: { queue: ApprovalQueue }) {
  const controls = useListControls()
  const filters = { ...controls.filters, status: queue }
  const query = useCompanyQuery(['approvals', filters], (scope, signal) =>
    approvalsApi.list(scope, filters, signal),
  )
  return (
    <PagedTable
      label={queue === 'pending' ? 'Aprovações pendentes' : 'Aprovações concluídas'}
      query={query}
      rowKey={(row) => row.id}
      onPageChange={controls.setPage}
      empty={
        queue === 'pending'
          ? 'Nenhum planograma aguardando aprovação.'
          : 'Nenhuma decisão registrada.'
      }
      columns={[
        {
          title: 'Planograma',
          cell: (row) => (
            <Link className="record-link" to={`/aprovacoes/${row.id}`}>
              {row.name}
            </Link>
          ),
        },
        { title: 'Loja', cell: (row) => row.storeName },
        { title: 'Enviado por', cell: (row) => row.submittedBy },
        {
          title: queue === 'pending' ? 'Envio' : 'Decisão',
          cell: (row) => formatDateTime(row.decidedAt ?? row.submittedAt),
        },
        { title: 'Status', cell: (row) => <ApprovalBadge status={row.status} /> },
      ]}
    >
      <ListToolbar controls={controls} />
    </PagedTable>
  )
}

export function ApprovalsPage() {
  const [params] = useSearchParams()
  const queue = params.get('fila') === 'concluidas' ? 'completed' : 'pending'
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Aprovações</h1>
          <p>Revise os planogramas enviados e consulte as decisões.</p>
        </div>
      </div>
      <nav className="planning-actions approval-tabs" aria-label="Filas de aprovação">
        <Link
          className={`button button--${queue === 'pending' ? 'primary' : 'secondary'}`}
          aria-current={queue === 'pending' ? 'page' : undefined}
          to={queueLinks.pending}
        >
          Pendentes
        </Link>
        <Link
          className={`button button--${queue === 'completed' ? 'primary' : 'secondary'}`}
          aria-current={queue === 'completed' ? 'page' : undefined}
          to={queueLinks.completed}
        >
          Concluídas
        </Link>
      </nav>
      <QueueTable key={queue} queue={queue} />
    </div>
  )
}

function DecisionForm({
  approval,
  saved,
}: {
  approval: Approval
  saved: (record: ApprovalDetail) => void
}) {
  const scope = useCompanyScope()
  const session = useWorkspace((state) => state.session)
  const [comment, setComment] = useState('')
  const [error, setError] = useState('')
  const mutation = useMutation({
    mutationFn: (fields: ApprovalDecision) => approvalsApi.decide(scope, approval.id, fields),
    onSuccess: (record) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      saved(record)
      queryClient.setQueryData(
        ['company', scope.companyId, 'approval', record.id, scope.storeIds ?? []],
        record,
      )
      queryClient.removeQueries({
        queryKey: ['company', scope.companyId, 'draft', record.planogramId],
        type: 'inactive',
      })
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
    },
  })
  function decide(decision: ApprovalDecision['decision']) {
    if (mutation.isPending) return
    if (decision === 'returned' && !comment.trim()) {
      setError('Informe o motivo para devolver o planograma.')
      return
    }
    setError('')
    mutation.mutate({ decision, comment })
  }
  return (
    <section className="panel detail-panel" aria-labelledby="approval-decision">
      <div className="panel-heading">
        <h2 id="approval-decision">Decisão</h2>
      </div>
      <div className="store-form">
        {mutation.error && <ErrorState error={mutation.error} />}
        {error && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        <label>
          Observação da decisão
          <textarea
            className="field-input approval-comment"
            rows={3}
            maxLength={500}
            value={comment}
            aria-invalid={Boolean(error)}
            onChange={(event) => {
              setComment(event.target.value)
              if (error) setError('')
            }}
          />
        </label>
        <div className="planning-actions">
          <Button
            variant="primary"
            disabled={mutation.isPending}
            onClick={() => decide('approved')}
          >
            <Check size={16} /> Aprovar
          </Button>
          <Button disabled={mutation.isPending} onClick={() => decide('returned')}>
            <Undo2 size={16} /> Devolver para ajustes
          </Button>
        </div>
      </div>
    </section>
  )
}

function ApprovalPreview({ document }: Pick<ApprovalDetail, 'document'>) {
  const [selectedId, setSelected] = useState('')
  const shelves = useMemo(
    () => shelfIndex(document.equipment.geometry.modules),
    [document.equipment],
  )
  return (
    <div className="approval-preview">
      <PlanogramStage
        equipment={document.equipment}
        placements={document.placements}
        shelves={shelves}
        selected={selectedId}
        zoom={100}
        editable={false}
        select={setSelected}
      />
      <EditorInspector
        placements={document.placements}
        selected={document.placements.find((item) => item.id === selectedId)}
        shelves={shelves}
        editable={false}
        select={setSelected}
      />
    </div>
  )
}

function ApprovalPlanogramLink({ id }: { id: string }) {
  const planogram = useCompanyQuery(['planogram', id], (scope, signal) =>
    workspaceApi.planogram(scope, id, signal),
  )
  return (
    planogram.isSuccess && (
      <Link className="button button--secondary" to={`/planogramas/${id}`}>
        Abrir planograma
      </Link>
    )
  )
}

export function ApprovalPage() {
  const { id = '' } = useParams()
  const query = useCompanyQuery(['approval', id], (scope, signal) =>
    approvalsApi.detail(scope, id, signal),
  )
  const [message, setMessage] = useState('')
  const approval = query.data
  return (
    <div className="page-container">
      <Link
        to={approval && approval.status !== 'pending' ? queueLinks.completed : queueLinks.pending}
        className="panel-link detail-back"
      >
        <ArrowLeft size={15} /> Aprovações
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !approval ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{approval.name}</h1>
              <p>
                {approval.code} · {approval.storeName}
              </p>
            </div>
            <div className="planning-actions">
              <ApprovalBadge status={approval.status} />
              <ApprovalPlanogramLink id={approval.planogramId} />
            </div>
          </div>
          {message && (
            <p className="success save-message" role="status">
              {message}
            </p>
          )}
          <section className="panel detail-panel">
            <div className="panel-heading">
              <h2>Solicitação</h2>
            </div>
            <dl className="detail-grid">
              <div>
                <dt>Enviado por</dt>
                <dd>{approval.submittedBy}</dd>
              </div>
              <div>
                <dt>Enviado em</dt>
                <dd>{formatDateTime(approval.submittedAt)}</dd>
              </div>
              <div>
                <dt>Revisão enviada</dt>
                <dd>{approval.draftRevision}</dd>
              </div>
              {approval.decidedAt && (
                <>
                  <div>
                    <dt>Decidido por</dt>
                    <dd>{approval.decidedBy}</dd>
                  </div>
                  <div>
                    <dt>Decisão em</dt>
                    <dd>{formatDateTime(approval.decidedAt)}</dd>
                  </div>
                </>
              )}
              {approval.comment && (
                <div>
                  <dt>Observação</dt>
                  <dd>{approval.comment}</dd>
                </div>
              )}
            </dl>
          </section>
          <ApprovalPreview document={approval.document} />
          {approval.status === 'pending' && (
            <DecisionForm
              approval={approval}
              saved={(record) =>
                setMessage(
                  record.status === 'approved'
                    ? 'Planograma aprovado.'
                    : 'Planograma devolvido para ajustes.',
                )
              }
            />
          )}
        </>
      )}
    </div>
  )
}
