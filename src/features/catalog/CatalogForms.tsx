import { useMutation } from '@tanstack/react-query'
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm, useWatch } from 'react-hook-form'
import type { UseFormRegisterReturn } from 'react-hook-form'
import { Link, useNavigate } from 'react-router-dom'
import type { z } from 'zod'
import { queryClient } from '../../app/providers/session'
import { Button, Select } from '../../components/ui/controls'
import { fixtureTypes, productUnits } from '../../contracts/operations'
import type {
  Dimensions,
  Fixture,
  FixtureFields,
  Product,
  ProductFields,
} from '../../contracts/operations'
import { fixtureFieldsSchema, productEditorSchema } from '../../contracts/catalog-validation'
import { useCompanyScope } from '../../hooks/use-company-query'
import { operationsApi } from '../../services/api/operations'
import { useWorkspace } from '../../stores/workspace'

type ProductInput = z.input<typeof productEditorSchema>
const axes = [
  ['width', 'Largura (mm)'],
  ['height', 'Altura (mm)'],
  ['depth', 'Profundidade (mm)'],
] as const
const emptyDimensions = { width: 0, height: 0, depth: 0 }

function FormError({ message }: { message?: string }) {
  return message ? (
    <span className="form-error" role="alert">
      {message}
    </span>
  ) : null
}

function DimensionInputs({
  register,
  errors,
}: {
  register: (
    name: `dimensions.${keyof Dimensions}`,
    options: { valueAsNumber: true },
  ) => UseFormRegisterReturn
  errors: { dimensions?: Partial<Record<keyof Dimensions, { message?: string }>> }
}) {
  return (
    <div className="store-form__grid">
      {axes.map(([key, title]) => (
        <label key={key}>
          {title}
          <input
            type="number"
            min="0.01"
            step="0.01"
            className="field-input"
            aria-invalid={Boolean(errors.dimensions?.[key])}
            {...register(`dimensions.${key}`, { valueAsNumber: true })}
          />
          <FormError message={errors.dimensions?.[key]?.message} />
        </label>
      ))}
    </div>
  )
}

export function ProductForm({
  product,
  categories,
  close,
}: {
  product?: Product
  categories: string[]
  close?: () => void
}) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const {
    control,
    register,
    handleSubmit,
    setValue,
    formState: { errors },
  } = useForm<ProductInput, unknown, ProductFields>({
    resolver: zodResolver(productEditorSchema),
    defaultValues: product
      ? { ...product, ean: product.ean ?? '' }
      : {
          sku: '',
          name: '',
          ean: '',
          category: '',
          brand: '',
          supplier: '',
          unit: 'un',
          dimensions: null,
          imageId: null,
          active: true,
        },
  })
  const dimensions = useWatch({ control, name: 'dimensions' })
  const mutation = useMutation({
    mutationFn: (fields: ProductFields) =>
      operationsApi.saveProduct(scope, { ...fields, imageId: undefined }, product?.id),
  })
  const save = (fields: ProductFields) =>
    mutation.mutate(fields, {
      onSuccess: (record) => {
        const current = useWorkspace.getState()
        if (current.phase !== 'ready' || current.session !== session) return
        queryClient.setQueryData(['company', scope.companyId, 'product', record.id, []], record)
        void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
        close?.()
        navigate(`/produtos/${record.id}`, {
          replace: true,
          state: { saved: 'Produto salvo com sucesso.' },
        })
      },
    })
  return (
    <section className="panel detail-panel" aria-labelledby="product-fields-title">
      <div className="panel-heading">
        <h2 id="product-fields-title">Dados do produto</h2>
      </div>
      <form className="store-form" noValidate onSubmit={handleSubmit(save)}>
        {mutation.isError && (
          <p className="alert" role="alert">
            {mutation.error.message}
          </p>
        )}
        <div className="store-form__grid">
          {(
            [
              ['name', 'Nome do produto'],
              ['sku', 'SKU'],
              ['ean', 'Código de barras (GTIN)'],
              ['brand', 'Marca'],
              ['supplier', 'Fornecedor'],
            ] as const
          ).map(([key, label]) => (
            <label key={key}>
              {label}
              <input
                className="field-input"
                maxLength={key === 'sku' ? 40 : key === 'ean' ? 14 : 120}
                inputMode={key === 'ean' ? 'numeric' : undefined}
                aria-invalid={Boolean(errors[key])}
                {...register(key)}
              />
              <FormError message={errors[key]?.message} />
            </label>
          ))}
          <label>
            Categoria
            <Select {...register('category')} aria-invalid={Boolean(errors.category)}>
              <option value="">Selecione uma categoria</option>
              {product && !categories.includes(product.category) && (
                <option value={product.category}>{product.category} (inativa)</option>
              )}
              {categories.map((category) => (
                <option key={category}>{category}</option>
              ))}
            </Select>
            <FormError message={errors.category?.message} />
          </label>
          <label>
            Unidade
            <Select {...register('unit')}>
              {Object.entries(productUnits).map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </Select>
          </label>
        </div>
        <label className="check-label">
          <input
            type="checkbox"
            checked={dimensions !== null}
            onChange={(event) =>
              setValue('dimensions', event.target.checked ? emptyDimensions : null, {
                shouldDirty: true,
              })
            }
          />{' '}
          Informar dimensões da embalagem
        </label>
        {dimensions && <DimensionInputs register={register} errors={errors} />}
        <label className="check-label">
          <input type="checkbox" {...register('active')} /> Produto ativo
        </label>
        <div className="form-actions">
          {close ? (
            <Button onClick={close} disabled={mutation.isPending}>
              Cancelar
            </Button>
          ) : (
            <Link className="button button--secondary" to="/produtos">
              Cancelar
            </Link>
          )}
          <Button type="submit" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Salvando…' : 'Salvar produto'}
          </Button>
        </div>
      </form>
    </section>
  )
}

export function FixtureForm({ fixture, close }: { fixture?: Fixture; close?: () => void }) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<FixtureFields>({
    resolver: zodResolver(fixtureFieldsSchema),
    defaultValues: fixture ?? {
      name: '',
      code: '',
      type: 'gondola',
      dimensions: emptyDimensions,
      shelfCount: 1,
      active: true,
    },
  })
  const mutation = useMutation({
    mutationFn: (fields: FixtureFields) => operationsApi.saveFixture(scope, fields, fixture?.id),
  })
  const save = (fields: FixtureFields) =>
    mutation.mutate(fields, {
      onSuccess: (record) => {
        const current = useWorkspace.getState()
        if (current.phase !== 'ready' || current.session !== session) return
        queryClient.setQueryData(['company', scope.companyId, 'fixture', record.id, []], record)
        void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
        close?.()
        navigate(`/equipamentos/${record.id}`, {
          replace: true,
          state: { saved: 'Equipamento salvo com sucesso.' },
        })
      },
    })
  return (
    <section className="panel detail-panel" aria-labelledby="fixture-fields-title">
      <div className="panel-heading">
        <h2 id="fixture-fields-title">Dados do equipamento</h2>
      </div>
      <form className="store-form" noValidate onSubmit={handleSubmit(save)}>
        {mutation.isError && (
          <p className="alert" role="alert">
            {mutation.error.message}
          </p>
        )}
        <div className="store-form__grid">
          <label>
            Nome do equipamento
            <input
              className="field-input"
              maxLength={120}
              aria-invalid={Boolean(errors.name)}
              {...register('name')}
            />
            <FormError message={errors.name?.message} />
          </label>
          <label>
            Código do equipamento
            <input
              className="field-input"
              maxLength={30}
              aria-invalid={Boolean(errors.code)}
              {...register('code')}
            />
            <FormError message={errors.code?.message} />
          </label>
          <label>
            Tipo
            <Select {...register('type')}>
              {Object.entries(fixtureTypes).map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </Select>
          </label>
        </div>
        <DimensionInputs register={register} errors={errors} />
        <div className="store-form__grid">
          <label>
            Prateleiras
            <input
              type="number"
              min={0}
              max={200}
              className="field-input"
              readOnly={fixture?.geometryConfigured}
              aria-invalid={Boolean(errors.shelfCount)}
              {...register('shelfCount', { valueAsNumber: true })}
            />
            <FormError message={errors.shelfCount?.message} />
            {fixture?.geometryConfigured && (
              <span className="form-hint">Quantidade calculada pela geometria.</span>
            )}
          </label>
        </div>
        <label className="check-label">
          <input type="checkbox" {...register('active')} /> Equipamento ativo
        </label>
        <div className="form-actions">
          {close ? (
            <Button onClick={close} disabled={mutation.isPending}>
              Cancelar
            </Button>
          ) : (
            <Link className="button button--secondary" to="/equipamentos">
              Cancelar
            </Link>
          )}
          <Button type="submit" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Salvando…' : 'Salvar equipamento'}
          </Button>
        </div>
      </form>
    </section>
  )
}
