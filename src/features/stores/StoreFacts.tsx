import { Link } from 'react-router-dom'
import { number } from '../../app/config/locale'
import { Badge } from '../../components/ui/controls'
import type { Store } from '../../contracts/workspace'

export function StoreStatus({ active }: { active: boolean }) {
  return <Badge tone={active ? 'green' : 'neutral'}>{active ? 'Ativa' : 'Inativa'}</Badge>
}

export function StoreComparison({ stores }: { stores: Store[] }) {
  return (
    <div className="table-scroll">
      <table className="data-table">
        <thead>
          <tr>
            <th scope="col">Loja</th>
            <th scope="col">Localidade</th>
            <th scope="col">Regional</th>
            <th scope="col">Bandeira</th>
            <th scope="col">Formato</th>
            <th scope="col">Área de vendas</th>
            <th scope="col">Status</th>
          </tr>
        </thead>
        <tbody>
          {stores.map((store) => (
            <tr key={store.id}>
              <td>
                <Link className="record-link" to={`/lojas/${store.id}`}>
                  {store.name}
                </Link>
                <small className="table-secondary">{store.code}</small>
              </td>
              <td>
                {store.city} · {store.state}
              </td>
              <td>{store.region}</td>
              <td>{store.banner}</td>
              <td>{store.format}</td>
              <td>{number.format(store.salesArea)} m²</td>
              <td>
                <StoreStatus active={store.active} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
