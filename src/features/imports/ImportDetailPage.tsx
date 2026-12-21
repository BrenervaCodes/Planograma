import { useEffect, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, RefreshCw } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { formatDateTime, number } from '../../app/config/locale'
import { Busy, Button, Dialog, ErrorState, IconButton } from '../../components/ui/controls'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { importsApi } from '../../services/api/imports'
import { useMembership } from '../../stores/workspace'
import { refreshImportedProducts, useImportCache } from './import-cache'
import { ImportMappingPanel, ImportSample } from './ImportMappingPanel'
import { ImportStatusBadge } from './ImportStatusBadge'
import { ImportValidationPanel } from './ImportValidationPanel'

export default function ImportDetailPage() {
  const { id = '' } = useParams()
  const [editing, setEditing] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const cache = useImportCache()
  const { companyId } = cache.scope
  const membership = useMembership()
  const canMap = membership?.permissions.includes('IMPORT_CREATE')
  const canExecute =
    membership?.permissions.includes('IMPORT_EXECUTE') &&
    membership.permissions.includes('PRODUCT_EDIT')
  const query = useCompanyQuery(
    ['imports', 'job', id],
    (scope, signal) => importsApi.detail(scope, id, signal),
    false,
    ({ state }) => (state.data?.status === 'processing' ? 1200 : false),
  )
  const job = query.data
  const validation = job?.validation
  const validCount = (validation?.inserted ?? 0) + (validation?.updated ?? 0)
  const terminal = job?.result && job.finishedAt

  useEffect(() => {
    if (companyId && terminal) refreshImportedProducts(companyId)
  }, [companyId, terminal])

  const execution = useMutation({
    mutationFn: (revision: number) => importsApi.execute(cache.scope, id, revision),
  })
  const canEditJob =
    canMap &&
    (job?.status === 'uploaded' || job?.status === 'validated' || job?.status === 'failed')
  const showMapping = canEditJob && (!validation || editing)
  const canStart =
    canExecute && job?.status === 'validated' && validation && validCount > 0 && !showMapping

  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/importacoes">
        <ArrowLeft size={15} /> Importações
      </Link>
      {!job ? (
        query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : (
          <Busy />
        )
      ) : (
        <>
          <div className="page-heading import-heading">
            <div>
              <h1>{job.fileName}</h1>
              <div className="record-meta">
                <ImportStatusBadge status={job.status} />
                <span>
                  Produtos · {job.createdBy} · {formatDateTime(job.createdAt)}
                </span>
              </div>
            </div>
            <div className="page-heading__actions">
              <IconButton
                label="Atualizar importação"
                disabled={query.isFetching}
                onClick={() => void query.refetch()}
              >
                <RefreshCw size={16} />
              </IconButton>
              {canEditJob && validation && !showMapping && (
                <Button
                  onClick={() => {
                    execution.reset()
                    setEditing(true)
                  }}
                >
                  {job.status === 'failed' ? 'Revalidar arquivo' : 'Editar mapeamento'}
                </Button>
              )}
              {canStart && (
                <Button
                  variant="primary"
                  disabled={execution.isPending}
                  onClick={() => {
                    execution.reset()
                    setConfirming(true)
                  }}
                >
                  Importar linhas válidas
                </Button>
              )}
            </div>
          </div>
          {query.isError && <ErrorState error={query.error} retry={() => void query.refetch()} />}
          {job.failure && !showMapping && (
            <p className="alert" role="alert">
              {job.failure}
            </p>
          )}
          {job.status === 'processing' && (
            <section className="panel detail-panel">
              <Busy label="Processando a importação. O resultado ficará disponível aqui e no histórico." />
            </section>
          )}
          {job.result && (
            <p
              className={job.result.skipped ? 'import-notice save-message' : 'success save-message'}
              role="status"
            >
              {number.format(job.result.inserted)}{' '}
              {job.result.inserted === 1 ? 'inserido' : 'inseridos'} ·{' '}
              {number.format(job.result.updated)}{' '}
              {job.result.updated === 1 ? 'atualizado' : 'atualizados'} ·{' '}
              {number.format(job.result.skipped)}{' '}
              {job.result.skipped === 1 ? 'ignorado' : 'ignorados'}
              {job.finishedAt && <> · Finalizada em {formatDateTime(job.finishedAt)}</>}
            </p>
          )}
          {job.status === 'validated' && !showMapping && !validCount && (
            <p className="import-notice">
              Todas as linhas têm erros. Corrija o CSV e envie um novo arquivo ou revise o
              mapeamento.
            </p>
          )}
          {showMapping ? (
            <ImportMappingPanel
              job={job}
              key={validation?.revision ?? 0}
              done={() => setEditing(false)}
              cancel={validation ? () => setEditing(false) : undefined}
            />
          ) : validation ? (
            <ImportValidationPanel job={job} validation={validation} key={validation.revision} />
          ) : (
            <ImportSample job={job} />
          )}
          {confirming && validation && (
            <Dialog
              title="Confirmar importação"
              close={() => {
                if (!execution.isPending) setConfirming(false)
              }}
            >
              <p>
                Inserção de {number.format(validation.inserted)}{' '}
                {validation.inserted === 1 ? 'produto' : 'produtos'} e atualização de{' '}
                {number.format(validation.updated)} pelo SKU.
              </p>
              {validation.invalid > 0 && (
                <p>
                  O histórico conservará as linhas com erros. A importação vai ignorar{' '}
                  {number.format(validation.invalid)}{' '}
                  {validation.invalid === 1 ? 'linha inválida' : 'linhas inválidas'}.
                </p>
              )}
              {execution.isError && (
                <p className="alert" role="alert">
                  {execution.error.message}
                </p>
              )}
              <div className="form-actions">
                <Button disabled={execution.isPending} onClick={() => setConfirming(false)}>
                  Cancelar
                </Button>
                <Button
                  variant="primary"
                  disabled={execution.isPending}
                  onClick={() =>
                    execution.mutate(validation.revision, {
                      onSuccess: (updated) => {
                        if (cache.remember(updated)) setConfirming(false)
                      },
                    })
                  }
                >
                  {execution.isPending
                    ? 'Enviando…'
                    : `Confirmar ${number.format(validCount)} ${validCount === 1 ? 'linha' : 'linhas'}`}
                </Button>
              </div>
            </Dialog>
          )}
        </>
      )}
    </div>
  )
}
