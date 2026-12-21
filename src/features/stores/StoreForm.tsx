import { useMutation } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { queryClient } from '../../app/providers/session'
import { Button } from '../../components/ui/controls'
import type { Store, StoreFields } from '../../contracts/workspace'
import { useCompanyScope } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useWorkspace } from '../../stores/workspace'

const fields = [
  { name: 'code', label: 'Código no ERP' },
  { name: 'name', label: 'Nome da loja' },
  { name: 'banner', label: 'Bandeira' },
  { name: 'region', label: 'Regional' },
  { name: 'city', label: 'Cidade' },
  { name: 'state', label: 'UF' },
  { name: 'format', label: 'Formato' },
  { name: 'salesArea', label: 'Área de vendas (m²)' },
  { name: 'owner', label: 'Responsável' },
] as const
const blank: StoreFields = {
  code: '',
  name: '',
  banner: '',
  region: '',
  city: '',
  state: '',
  format: 'Supermercado',
  salesArea: 0,
  owner: '',
  active: true,
  notes: '',
}

export function StoreForm({
  record,
  close,
  saved,
}: {
  record: Store | null
  close: () => void
  saved: () => void
}) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const id = record?.id
  const defaultValues = record ? { ...record, id: undefined, clusterIds: undefined } : blank
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<StoreFields>({ defaultValues, shouldFocusError: true })
  const mutation = useMutation({
    mutationFn: (data: StoreFields) => {
      const details: StoreFields = { ...data, state: data.state.trim().toUpperCase() }
      return workspaceApi.saveStore(scope, details, id)
    },
  })

  return (
    <section className="panel store-editor" aria-labelledby="store-editor-title">
      <div className="panel-heading">
        <h2 id="store-editor-title">{record ? 'Editar loja' : 'Cadastrar loja'}</h2>
      </div>
      <form
        className="store-form"
        onSubmit={handleSubmit(async (data) => {
          try {
            await mutation.mutateAsync(data)
            const current = useWorkspace.getState()
            if (current.phase !== 'ready' || current.session !== session) return
            void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
            saved()
          } catch {
            /* A mutação mantém a mensagem para o formulário. */
          }
        })}
      >
        {mutation.isError && (
          <p className="alert" role="alert">
            {mutation.error.message}
          </p>
        )}
        <div className="store-form__grid">
          {fields.map(({ name, label }) => (
            <label key={name}>
              {label}
              <input
                className="field-input"
                type={name === 'salesArea' ? 'number' : 'text'}
                step={name === 'salesArea' ? '.01' : undefined}
                maxLength={name === 'state' ? 2 : name === 'code' ? 30 : 120}
                aria-invalid={Boolean(errors[name])}
                {...register(
                  name,
                  name === 'salesArea'
                    ? {
                        required: 'Preencha este campo.',
                        valueAsNumber: true,
                        min: { value: 0.01, message: 'Informe uma área positiva.' },
                      }
                    : {
                        required: 'Preencha este campo.',
                        pattern:
                          name === 'state'
                            ? { value: /^[a-zA-Z]{2}$/, message: 'Informe uma UF de duas letras.' }
                            : undefined,
                        minLength:
                          name === 'name'
                            ? { value: 2, message: 'Informe ao menos dois caracteres.' }
                            : undefined,
                      },
                )}
              />
              {errors[name] && (
                <span className="form-error" role="alert">
                  {errors[name]?.message}
                </span>
              )}
            </label>
          ))}
        </div>
        <label>
          Características comerciais
          <textarea rows={2} maxLength={500} className="field-input" {...register('notes')} />
        </label>
        <label className="check-label">
          <input type="checkbox" {...register('active')} /> Loja ativa
        </label>
        <div className="form-actions">
          <Button onClick={close} disabled={mutation.isPending}>
            Cancelar
          </Button>
          <Button variant="primary" type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? 'Salvando…' : 'Salvar loja'}
          </Button>
        </div>
      </form>
    </section>
  )
}
