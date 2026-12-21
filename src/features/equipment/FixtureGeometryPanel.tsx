import { Link } from 'react-router-dom'
import { decimal, formatDimensions, number } from '../../app/config/locale'
import { Badge, Busy, ErrorState } from '../../components/ui/controls'
import type { FixtureGeometry, FixtureModule } from '../../contracts/fixture-geometry'
import { geometryError, shelfCount } from '../../engine/fixture-geometry'
import { useFixtureGeometry } from './use-fixture-geometry'

const percent = (value: number, extent: number) => `${(value / extent) * 100}%`

export function FixtureDrawing({
  dimensions,
  modules,
  moduleId,
  shelfId,
}: Pick<FixtureGeometry, 'dimensions' | 'modules'> & { moduleId?: string; shelfId?: string }) {
  return (
    <figure className="fixture-drawing">
      <div className="fixture-drawing__frame" aria-hidden="true">
        <div
          className="fixture-drawing__canvas"
          style={{
            aspectRatio: dimensions.width / dimensions.height,
            width: `min(100%, ${(300 * dimensions.width) / dimensions.height}px)`,
          }}
        >
          {modules.map((module) => (
            <div
              className="fixture-drawing__module"
              data-selected={module.id === moduleId}
              key={module.id}
              title={module.name}
              style={{
                left: percent(module.x, dimensions.width),
                width: percent(module.width, dimensions.width),
                height: percent(module.height, dimensions.height),
              }}
            >
              {module.shelves.map((shelf) => (
                <div
                  className="fixture-drawing__shelf"
                  data-selected={shelf.id === shelfId}
                  key={shelf.id}
                  title={shelf.name}
                  style={{
                    left: percent(shelf.x, module.width),
                    bottom: percent(shelf.elevation, module.height),
                    width: percent(shelf.width, module.width),
                    height: percent(shelf.thickness, module.height),
                  }}
                />
              ))}
            </div>
          ))}
        </div>
      </div>
      <figcaption>
        Vista frontal · {decimal.format(dimensions.width)} × {decimal.format(dimensions.height)} mm
      </figcaption>
    </figure>
  )
}

function ModuleDetails({ module }: { module: FixtureModule }) {
  return (
    <details className="fixture-module-details">
      <summary>
        {module.name} · {formatDimensions(module)}
      </summary>
      <p>Posição horizontal de {decimal.format(module.x)} mm.</p>
      {module.shelves.length ? (
        <ul>
          {module.shelves.map((shelf) => (
            <li key={shelf.id}>
              <strong>{shelf.name}</strong> · {decimal.format(shelf.elevation)} mm da base
              {' · '}
              {formatDimensions({
                width: shelf.width,
                height: shelf.thickness,
                depth: shelf.depth,
              })}
              {' · '}posição horizontal de {decimal.format(shelf.x)} mm
              {shelf.capacityKg !== null && ` · ${decimal.format(shelf.capacityKg)} kg`}
            </li>
          ))}
        </ul>
      ) : (
        <p>Sem prateleiras.</p>
      )}
    </details>
  )
}

export function FixtureGeometryPanel({ id, canEdit }: { id: string; canEdit: boolean }) {
  const query = useFixtureGeometry(id)
  const geometry = query.data
  const invalid = geometry && geometryError(geometry.dimensions, geometry.modules)
  return (
    <section
      className="panel detail-panel fixture-geometry-panel"
      aria-labelledby="geometry-heading"
    >
      <div className="panel-heading">
        <div>
          <h2 id="geometry-heading">Geometria do equipamento</h2>
          {geometry && (
            <p>
              {number.format(geometry.modules.length)} módulos ·{' '}
              {number.format(shelfCount(geometry.modules))} prateleiras
            </p>
          )}
        </div>
        {canEdit && (
          <Link className="button button--secondary" to={`/equipamentos/${id}/geometria`}>
            Configurar geometria
          </Link>
        )}
      </div>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !geometry ? (
        <Busy />
      ) : (
        <>
          <div className="fixture-geometry-status">
            <Badge tone={geometry.configured ? 'green' : 'neutral'}>
              {geometry.configured ? 'Configurada' : 'Geometria inicial'}
            </Badge>
          </div>
          {invalid ? <ErrorState error={new Error(invalid)} /> : <FixtureDrawing {...geometry} />}
          {geometry.modules.map((module) => (
            <ModuleDetails key={module.id} module={module} />
          ))}
        </>
      )}
    </section>
  )
}
