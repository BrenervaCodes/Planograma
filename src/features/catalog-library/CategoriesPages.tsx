import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Pencil, Plus } from 'lucide-react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import { formatDateTime, number } from '../../app/config/locale'
import { queryClient } from '../../app/providers/session'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, Button, ErrorState } from '../../components/ui/controls'
import type { Category, CategoryFields } from '../../contracts/catalog-library'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { useMembership, useWorkspace } from '../../stores/workspace'

const statuses = { active: 'Ativa', inactive: 'Inativa' }

function CategoryStatus({ active }: { active: boolean }) {
  return (
    <Badge tone={active ? 'green' : 'neutral'}>
      {active ? statuses.active : statuses.inactive}
    </Badge>
  )
}

export function CategoriesPage() {
  const canManage = useMembership()?.permissions.includes('CATEGORY_MANAGE')
  const controls = useListControls()
  const query = useCompanyQuery(
    ['categories', controls.filters],
    (scope, signal) => libraryApi.categories(scope, controls.filters, signal),
    false,
  )
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Categorias</h1>
          <p>Organize a classificação usada no catálogo, no sortimento e nos planogramas.</p>
        </div>
        {canManage && (
          <Link className="button button--primary" to="/categorias/nova">
            <Plus size={16} /> Nova categoria
          </Link>
        )}
      </div>
      <PagedTable
        label="Lista de categorias"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        columns={[
          {
            title: 'Categoria',
            cell: (row) => (
              <Link className="record-link" to={`/categorias/${row.id}`}>
                {row.name}
              </Link>
            ),
          },
          { title: 'Produtos vinculados', cell: (row) => number.format(row.productCount) },
          { title: 'Situação', cell: (row) => <CategoryStatus active={row.active} /> },
          { title: 'Atualizada em', cell: (row) => formatDateTime(row.updatedAt) },
        ]}
      >
        <ListToolbar controls={controls} options={statuses} />
      </PagedTable>
    </div>
  )
}

function CategoryForm({ record, close }: { record?: Category; close?: () => void }) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const [fields, setFields] = useState<CategoryFields>(() =>
    record
      ? { name: record.name, description: record.description, active: record.active }
      : { name: '', description: '', active: true },
  )
  const [message, setMessage] = useState('')
  const mutation = useMutation({
    mutationFn: (payload: CategoryFields) => libraryApi.saveCategory(scope, payload, record?.id),
  })

  return (
    <section className="panel detail-panel" aria-labelledby="category-fields-title">
      <div className="panel-heading">
        <h2 id="category-fields-title">Dados da categoria</h2>
      </div>
      <form
        className="store-form library-form"
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          const name = fields.name.trim()
          if (!name) {
            setMessage('Informe o nome da categoria.')
            return
          }
          setMessage('')
          mutation.mutate(
            { ...fields, name },
            {
              onSuccess: (category) => {
                const current = useWorkspace.getState()
                if (current.phase !== 'ready' || current.session !== session) return
                queryClient.setQueryData(
                  ['company', scope.companyId, 'category', category.id, []],
                  category,
                )
                void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
                close?.()
                navigate(`/categorias/${category.id}`, {
                  replace: true,
                  state: { categorySaved: true },
                })
              },
            },
          )
        }}
      >
        {(message || mutation.error) && (
          <p className="alert" role="alert">
            {message || mutation.error?.message}
          </p>
        )}
        <label>
          Nome da categoria
          <input
            className="field-input"
            maxLength={120}
            value={fields.name}
            aria-invalid={Boolean(message)}
            onChange={(event) => {
              setMessage('')
              setFields({ ...fields, name: event.target.value })
            }}
          />
        </label>
        <label>
          Descrição
          <textarea
            className="field-input"
            rows={3}
            maxLength={500}
            value={fields.description}
            onChange={(event) => setFields({ ...fields, description: event.target.value })}
          />
        </label>
        <label className="check-label">
          <input
            type="checkbox"
            checked={fields.active}
            onChange={(event) => setFields({ ...fields, active: event.target.checked })}
          />{' '}
          Categoria ativa
        </label>
        {record?.active && !fields.active && (
          <p className="form-hint">
            Os produtos já vinculados continuarão na categoria. Novos vínculos ficarão indisponíveis
            enquanto ela estiver inativa.
          </p>
        )}
        <div className="form-actions">
          {close ? (
            <Button disabled={mutation.isPending} onClick={close}>
              Cancelar
            </Button>
          ) : (
            <Link className="button button--secondary" to="/categorias">
              Cancelar
            </Link>
          )}
          <Button type="submit" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Salvando…' : 'Salvar categoria'}
          </Button>
        </div>
      </form>
    </section>
  )
}

export function CategoryPage() {
  const { id = '' } = useParams()
  const { state } = useLocation()
  const [editing, setEditing] = useState(false)
  const canManage = useMembership()?.permissions.includes('CATEGORY_MANAGE')
  const query = useCompanyQuery(
    ['category', id],
    (scope, signal) => libraryApi.category(scope, id, signal),
    false,
  )
  const category = query.data
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/categorias">
        <ArrowLeft size={15} /> Categorias
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !category ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{category.name}</h1>
              <div className="record-meta">
                <CategoryStatus active={category.active} />
                <span>
                  {number.format(category.productCount)}{' '}
                  {category.productCount === 1 ? 'produto vinculado' : 'produtos vinculados'}
                </span>
              </div>
            </div>
            {canManage && !editing && (
              <Button onClick={() => setEditing(true)}>
                <Pencil size={15} /> Editar categoria
              </Button>
            )}
          </div>
          {state?.categorySaved && !editing && (
            <p className="success save-message" role="status">
              Categoria salva com sucesso.
            </p>
          )}
          {editing && canManage ? (
            <CategoryForm record={category} close={() => setEditing(false)} />
          ) : (
            <section className="panel detail-panel">
              <div className="panel-heading">
                <h2>Dados da categoria</h2>
              </div>
              <dl className="detail-grid">
                <div>
                  <dt>Descrição</dt>
                  <dd className="library-wrap">{category.description || '—'}</dd>
                </div>
                <div>
                  <dt>Atualizada em</dt>
                  <dd>{formatDateTime(category.updatedAt)}</dd>
                </div>
              </dl>
            </section>
          )}
        </>
      )}
    </div>
  )
}

export function NewCategoryPage() {
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/categorias">
        <ArrowLeft size={15} /> Categorias
      </Link>
      <div className="page-heading">
        <h1>Nova categoria</h1>
      </div>
      <CategoryForm />
    </div>
  )
}
