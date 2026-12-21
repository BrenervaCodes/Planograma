import { useState } from 'react'
import { ArrowLeft, ArrowRight, Copy, Plus, Trash2 } from 'lucide-react'
import { Button } from '../../components/ui/controls'
import type { FixtureModule, FixtureShelf } from '../../contracts/fixture-geometry'
import { ModuleForm, ShelfForm } from '../equipment/GeometryFields'

export function EditorStructure({
  module,
  shelf,
  addShelf,
  duplicate,
  remove,
  move,
  applyModule,
  applyShelf,
  copy,
  paste,
  canPaste,
  issue,
}: {
  module: FixtureModule
  shelf?: FixtureShelf
  addShelf: () => void
  duplicate: () => void
  remove: () => void
  move: (direction: -1 | 1) => void
  applyModule: (module: FixtureModule) => void
  applyShelf: (shelf: FixtureShelf) => void
  copy: () => void
  paste: () => void
  canPaste: boolean
  issue?: string
}) {
  const [moduleFields, setModuleFields] = useState(module)
  const [shelfFields, setShelfFields] = useState(shelf)

  return (
    <section className="panel planogram-properties" aria-labelledby="editor-structure">
      <div className="panel-heading">
        <div>
          <h2 id="editor-structure">{shelf?.name ?? module.name}</h2>
          <p>{shelf ? module.name : `${module.shelves.length} prateleiras`}</p>
        </div>
      </div>
      <form
        className="store-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (shelfFields) applyShelf(shelfFields)
          else applyModule(moduleFields)
        }}
      >
        {issue && (
          <p className="alert" role="alert">
            {issue}
          </p>
        )}
        {shelfFields ? (
          <>
            <p className="form-hint">
              No desenho, ↑ e ↓ movem a prateleira 1 mm. Com Shift, movem 10 mm.
            </p>
            <ShelfForm
              shelf={shelfFields}
              change={(patch) => setShelfFields({ ...shelfFields, ...patch })}
            />
          </>
        ) : (
          <ModuleForm
            showPosition={false}
            module={moduleFields}
            change={(patch) => setModuleFields({ ...moduleFields, ...patch })}
          />
        )}
        <Button type="submit" variant="primary">
          Aplicar medidas
        </Button>
        <div className="planning-actions">
          {shelfFields ? (
            <>
              <Button onClick={copy}>Copiar produtos</Button>
              <Button onClick={paste} disabled={!canPaste}>
                Colar produtos
              </Button>
            </>
          ) : (
            <>
              <Button onClick={addShelf}>
                <Plus size={16} /> Adicionar prateleira
              </Button>
              <Button onClick={duplicate}>
                <Copy size={16} /> Duplicar gôndola
              </Button>
              <Button onClick={() => move(-1)}>
                <ArrowLeft size={16} /> Mover à esquerda
              </Button>
              <Button onClick={() => move(1)}>
                <ArrowRight size={16} /> Mover à direita
              </Button>
            </>
          )}
          <Button onClick={remove}>
            <Trash2 size={16} /> {shelf ? 'Excluir prateleira' : 'Excluir gôndola'}
          </Button>
        </div>
      </form>
    </section>
  )
}
