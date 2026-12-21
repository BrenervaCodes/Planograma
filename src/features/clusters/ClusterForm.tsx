import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Search } from 'lucide-react'
import { useForm, useWatch } from 'react-hook-form'
import { Link, useNavigate } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Busy, Button, EmptyState, ErrorState, Select } from '../../components/ui/controls'
import { clusterBases } from '../../contracts/operations'
import type { Cluster, ClusterFields } from '../../contracts/operations'
import type { Store } from '../../contracts/workspace'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { ApiError } from '../../services/api/client'
import { operationsApi } from '../../services/api/operations'
import { workspaceApi } from '../../services/api/workspace'
import { useWorkspace } from '../../stores/workspace'
import { StoreStatus } from '../stores/StoreFacts'

const defaults: ClusterFields = { name: '', description: '', basis: 'custom', storeIds: [] }
const searchKey = (text: string) =>
  text
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLocaleLowerCase('pt-BR')

function StorePicker({
  stores,
  selected,
  change,
  disabled,
}: {
  stores: Store[]
  selected: string[]
  change: (ids: string[]) => void
  disabled: boolean
}) {
  const [search, setSearch] = useState('')
  const [region, setRegion] = useState('')
  const [linkedOnly, setLinkedOnly] = useState(false)
  const selectedIds = new Set(selected)
  const regions = [...new Set(stores.map((store) => store.region))].sort()
  const visible = stores.filter(
    (store) =>
      (!region || store.region === region) &&
      (!linkedOnly || selectedIds.has(store.id)) &&
      searchKey(`${store.name} ${store.code} ${store.city} ${store.banner}`).includes(
        searchKey(search.trim()),
      ),
  )
  const visibleIds = visible.map((store) => store.id)
  const allVisible = visibleIds.length > 0 && visibleIds.every((id) => selectedIds.has(id))
  function toggleVisible() {
    if (allVisible) {
      const removing = new Set(visibleIds)
      change(selected.filter((id) => !removing.has(id)))
    } else change([...new Set([...selected, ...visibleIds])])
  }
  return (
    <fieldset className="panel cluster-picker" disabled={disabled}>
      <legend>Lojas vinculadas</legend>
      <div className="cluster-picker__tools">
        <label className="input-with-icon">
          <Search size={15} />
          <input
            type="search"
            aria-label="Buscar lojas para vincular"
            placeholder="Buscar loja, cidade ou código…"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
        </label>
        <Select
          aria-label="Regional das lojas para vincular"
          value={region}
          onChange={(event) => setRegion(event.target.value)}
        >
          <option value="">Todas as regionais</option>
          {regions.map((item) => (
            <option key={item}>{item}</option>
          ))}
        </Select>
        <label className="check-label">
          <input
            type="checkbox"
            checked={linkedOnly}
            onChange={(event) => setLinkedOnly(event.target.checked)}
          />{' '}
          Só vinculadas
        </label>
      </div>
      <div className="cluster-picker__summary">
        <span role="status">
          {selected.length} {selected.length === 1 ? 'loja vinculada' : 'lojas vinculadas'}
        </span>
        <Button variant="ghost" disabled={!visibleIds.length} onClick={toggleVisible}>
          {allVisible ? 'Desmarcar lojas visíveis' : 'Marcar lojas visíveis'}
        </Button>
      </div>
      {visible.length ? (
        <ul className="cluster-picker__list">
          {visible.map((store) => (
            <li key={store.id}>
              <label>
                <input
                  type="checkbox"
                  checked={selectedIds.has(store.id)}
                  onChange={(event) =>
                    change(
                      event.target.checked
                        ? [...selected, store.id]
                        : selected.filter((id) => id !== store.id),
                    )
                  }
                />
                <span className="picker-store">
                  <strong>{store.name}</strong>
                  <small>
                    {store.code} · {store.city}, {store.state} · {store.region}
                  </small>
                </span>
                <StoreStatus active={store.active} />
              </label>
            </li>
          ))}
        </ul>
      ) : (
        <EmptyState>Nenhuma loja encontrada para este filtro.</EmptyState>
      )}
    </fieldset>
  )
}

export function ClusterForm({ cluster, reload }: { cluster?: Cluster; reload?: () => void }) {
  const navigate = useNavigate()
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const {
    register,
    control,
    setValue,
    handleSubmit,
    formState: { errors },
  } = useForm<ClusterFields>({
    defaultValues: cluster
      ? {
          name: cluster.name,
          description: cluster.description,
          basis: cluster.basis,
          storeIds: cluster.storeIds,
        }
      : defaults,
  })
  const selected = useWatch({ control, name: 'storeIds' })
  const mutation = useMutation({
    mutationFn: (fields: ClusterFields) =>
      cluster
        ? operationsApi.updateCluster(scope, cluster.id, { ...fields, revision: cluster.revision })
        : operationsApi.createCluster(scope, fields),
  })
  const save = (fields: ClusterFields) =>
    mutation.mutate(fields, {
      onSuccess: (record) => {
        const current = useWorkspace.getState()
        if (current.phase !== 'ready' || current.session !== session) return
        queryClient.setQueryData(['company', scope.companyId, 'cluster', record.id, []], record)
        void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
        navigate(`/clusters/${record.id}`, { replace: true, state: { clusterSaved: true } })
      },
    })
  const conflict = mutation.error instanceof ApiError && mutation.error.code === 'STALE_CLUSTER'
  const back = cluster ? `/clusters/${cluster.id}` : '/clusters'
  return (
    <form className="cluster-form" onSubmit={handleSubmit(save)}>
      {mutation.isError && (
        <div className="cluster-error">
          <p className="alert" role="alert">
            {mutation.error.message}
          </p>
          {conflict && reload && <Button onClick={reload}>Carregar versão atual</Button>}
        </div>
      )}
      <div className="cluster-form__columns">
        <section className="panel cluster-fields" aria-labelledby="cluster-fields-title">
          <div className="panel-heading">
            <h2 id="cluster-fields-title">Dados do cluster</h2>
          </div>
          <div className="store-form">
            <label>
              Nome do cluster
              <input
                className="field-input"
                maxLength={100}
                aria-invalid={Boolean(errors.name)}
                {...register('name', {
                  validate: (value) =>
                    value.trim().length >= 2 || 'Informe ao menos dois caracteres.',
                })}
              />
              {errors.name && (
                <span className="form-error" role="alert">
                  {errors.name.message}
                </span>
              )}
            </label>
            <label>
              Critério de agrupamento
              <Select {...register('basis')}>
                {Object.entries(clusterBases).map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </Select>
            </label>
            <label>
              Descrição
              <textarea
                className="field-input"
                rows={4}
                maxLength={500}
                {...register('description')}
              />
            </label>
          </div>
        </section>
        {context.isError ? (
          <ErrorState error={context.error} retry={() => void context.refetch()} />
        ) : !context.data ? (
          <Busy />
        ) : (
          <StorePicker
            stores={context.data.stores}
            selected={selected}
            change={(ids) => setValue('storeIds', ids, { shouldDirty: true })}
            disabled={mutation.isPending}
          />
        )}
      </div>
      <div className="form-actions">
        <Link className="button button--secondary" to={back}>
          Cancelar
        </Link>
        <Button
          type="submit"
          variant="primary"
          disabled={!context.data || mutation.isPending || conflict}
        >
          {mutation.isPending ? 'Salvando…' : 'Salvar cluster'}
        </Button>
      </div>
    </form>
  )
}
