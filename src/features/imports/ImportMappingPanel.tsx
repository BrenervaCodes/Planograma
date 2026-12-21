import { useId, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Button, Select } from '../../components/ui/controls'
import { mappingProblem, productImportFields, requiredImportFields } from '../../contracts/imports'
import type { ImportJob, ImportMapping, ProductImportField } from '../../contracts/imports'
import { importsApi } from '../../services/api/imports'
import { useMembership } from '../../stores/workspace'
import { useImportCache } from './import-cache'

const required = new Set<ProductImportField>(requiredImportFields)

export function ImportSample({ job }: { job: ImportJob }) {
  const heading = useId()
  return (
    <section className="panel detail-panel" aria-labelledby={heading}>
      <div className="panel-heading">
        <div>
          <h2 id={heading}>Prévia do CSV</h2>
          <p>Até cinco linhas do arquivo original, antes das conversões.</p>
        </div>
      </div>
      <div className="table-scroll import-sample">
        <table className="data-table">
          <thead>
            <tr>
              <th scope="col">Linha</th>
              {job.columns.map((name, index) => (
                <th scope="col" key={index}>
                  <span className="import-cell-text" title={name}>
                    {name || `Coluna ${index + 1}`}
                  </span>
                  <small className="table-secondary">Coluna {index + 1}</small>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {job.sample.map((row) => (
              <tr key={row.line}>
                <th scope="row">{row.line}</th>
                {job.columns.map((_, index) => (
                  <td key={index}>
                    <span className="import-cell-text" title={row.cells[index]}>
                      {row.cells[index] || '—'}
                    </span>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}

export function ImportMappingPanel({
  job,
  done,
  cancel,
}: {
  job: ImportJob
  done: () => void
  cancel?: () => void
}) {
  const [mapping, setMapping] = useState<ImportMapping>(() => job.mapping ?? job.suggestedMapping)
  const [message, setMessage] = useState('')
  const canCreateCategories = useMembership()?.permissions.includes('CATEGORY_MANAGE')
  const [createCategories, setCreateCategories] = useState(Boolean(job.createCategories))
  const cache = useImportCache()
  const mutation = useMutation({
    mutationFn: () =>
      importsApi.validate(
        cache.scope,
        job.id,
        mapping,
        Boolean(canCreateCategories && createCategories),
      ),
  })

  return (
    <>
      <ImportSample job={job} />
      <section className="panel detail-panel" aria-labelledby="mapping-title">
        <div className="panel-heading">
          <div>
            <h2 id="mapping-title">Mapeamento de colunas</h2>
            <p>Associe cada campo do produto à coluna correspondente do CSV.</p>
          </div>
        </div>
        <form
          className="store-form"
          onSubmit={(event) => {
            event.preventDefault()
            const problem = mappingProblem(mapping, job.columns.length)
            setMessage(problem ?? '')
            if (problem) return
            mutation.mutate(undefined, {
              onSuccess: (updated) => {
                if (cache.remember(updated)) done()
              },
            })
          }}
        >
          {(message || mutation.error) && (
            <p className="alert" role="alert">
              {message || mutation.error?.message}
            </p>
          )}
          <div className="store-form__grid import-mapping-grid">
            {(Object.keys(productImportFields) as ProductImportField[]).map((field) => (
              <label key={field}>
                <span>
                  {productImportFields[field]}{' '}
                  {required.has(field) && <small className="mapping-required">Obrigatório</small>}
                </span>
                <Select
                  aria-label={`Mapear ${productImportFields[field]}`}
                  value={mapping[field] ?? ''}
                  disabled={mutation.isPending}
                  onChange={(event) => {
                    const newMapping = { ...mapping }
                    if (event.target.value === '') delete newMapping[field]
                    else newMapping[field] = Number(event.target.value)
                    setMessage('')
                    mutation.reset()
                    setMapping(newMapping)
                  }}
                >
                  <option value="">Ignorar coluna</option>
                  {job.columns.map((header, index) => (
                    <option
                      value={index}
                      key={index}
                    >{`${index + 1}. ${header || 'Sem cabeçalho'}`}</option>
                  ))}
                </Select>
              </label>
            ))}
          </div>
          <p className="form-hint">Mapeie as três dimensões juntas, em milímetros.</p>
          {canCreateCategories && (
            <label className="check-label">
              <input
                type="checkbox"
                checked={createCategories}
                disabled={mutation.isPending}
                onChange={(event) => {
                  setCreateCategories(event.target.checked)
                  mutation.reset()
                }}
              />
              Cadastrar categorias novas do CSV
            </label>
          )}
          <div className="form-actions">
            {cancel && (
              <Button disabled={mutation.isPending} onClick={cancel}>
                Cancelar edição
              </Button>
            )}
            <Button variant="primary" type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? 'Validando…' : 'Validar linhas'}
            </Button>
          </div>
        </form>
      </section>
    </>
  )
}
