import type { FixtureModule, FixtureShelf } from '../../contracts/fixture-geometry'

const moduleMeasures = [
  ['x', 'Posição horizontal (mm)'],
  ['width', 'Largura do módulo (mm)'],
  ['height', 'Altura do módulo (mm)'],
  ['depth', 'Profundidade do módulo (mm)'],
] as const

const shelfMeasures = [
  ['x', 'Posição horizontal da prateleira (mm)'],
  ['elevation', 'Altura a partir da base (mm)'],
  ['width', 'Largura da prateleira (mm)'],
  ['depth', 'Profundidade da prateleira (mm)'],
  ['thickness', 'Espessura (mm)'],
] as const

export function Measure({
  label,
  value,
  change,
  min = 0.01,
}: {
  label: string
  value: number | null
  change: (value: number) => void
  min?: number
}) {
  return (
    <label>
      {label}
      <input
        className="field-input"
        type="number"
        min={min}
        max={30000}
        step={0.01}
        value={value !== null && Number.isFinite(value) ? value : ''}
        onChange={(event) => change(event.currentTarget.valueAsNumber)}
      />
    </label>
  )
}

export function ModuleForm({
  module,
  change,
  showPosition = true,
}: {
  module: FixtureModule
  change: (patch: Partial<FixtureModule>) => void
  showPosition?: boolean
}) {
  return (
    <div className="store-form__grid">
      <label>
        Nome do módulo
        <input
          className="field-input"
          value={module.name}
          maxLength={80}
          onChange={(e) => change({ name: e.target.value })}
        />
      </label>
      {moduleMeasures
        .filter(([key]) => showPosition || key !== 'x')
        .map(([key, label]) => (
          <Measure
            key={key}
            label={label}
            value={module[key]}
            min={key === 'x' ? 0 : 0.01}
            change={(value) => {
              if (key === 'width' || key === 'depth') {
                // Keep shelves that matched the full module size fitted during a resize.
                change({
                  [key]: value,
                  shelves: module.shelves.map((shelf) =>
                    Object.is(shelf[key], module[key]) && (key === 'depth' || shelf.x === 0)
                      ? { ...shelf, [key]: value }
                      : shelf,
                  ),
                })
              } else change({ [key]: value })
            }}
          />
        ))}
    </div>
  )
}

export function ShelfForm({
  shelf,
  change,
}: {
  shelf: FixtureShelf
  change: (patch: Partial<FixtureShelf>) => void
}) {
  return (
    <div className="store-form__grid">
      <label>
        Nome da prateleira
        <input
          className="field-input"
          value={shelf.name}
          maxLength={80}
          onChange={(e) => change({ name: e.target.value })}
        />
      </label>
      {shelfMeasures.map(([key, label]) => (
        <Measure
          key={key}
          label={label}
          value={shelf[key]}
          min={key === 'x' || key === 'elevation' ? 0 : 0.01}
          change={(value) => change({ [key]: value })}
        />
      ))}
      <Measure
        label="Capacidade (kg, opcional)"
        value={shelf.capacityKg}
        change={(value) => change({ capacityKg: Number.isNaN(value) ? null : value })}
      />
    </div>
  )
}
