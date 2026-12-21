import { Link } from 'react-router-dom'
import { Check, ChevronRight, Minus } from 'lucide-react'
import { roleLabels } from '../../app/config/navigation'
import type { Permission } from '../../contracts/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'

const groups: { title: string; items: [Permission, string][] }[] = [
  {
    title: 'Planogramação',
    items: [
      ['PLANOGRAM_VIEW', 'Consultar planogramas'],
      ['PLANOGRAM_CREATE', 'Criar planogramas'],
      ['PLANOGRAM_EDIT', 'Editar planogramas'],
      ['PLANOGRAM_DELETE', 'Excluir planogramas'],
      ['PLANOGRAM_EXPORT', 'Exportar planogramas em PDF'],
      ['PLANOGRAM_APPROVE', 'Aprovar ou devolver planogramas'],
    ],
  },
  {
    title: 'Lojas e equipamentos',
    items: [
      ['STORE_VIEW', 'Consultar lojas'],
      ['STORE_MANAGE', 'Gerenciar lojas'],
      ['FIXTURE_VIEW', 'Consultar equipamentos'],
      ['FIXTURE_MANAGE', 'Gerenciar equipamentos'],
    ],
  },
  {
    title: 'Importação de produtos',
    items: [
      ['PRODUCT_VIEW', 'Consultar produtos'],
      ['IMPORT_VIEW', 'Consultar histórico'],
      ['IMPORT_CREATE', 'Enviar arquivos CSV'],
      ['IMPORT_EXECUTE', 'Confirmar importações'],
    ],
  },
]

export function PermissionsPage() {
  const membership = useMembership()
  if (!membership) return null
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Perfis e permissões</h1>
          <p>
            Acessos recebidos para o perfil {roleLabels[membership.role]} em {membership.name}.
          </p>
        </div>
      </div>
      <div className="planning-actions approval-tabs">
        <Link to="/conta" className="button button--secondary">
          Minha conta
        </Link>
      </div>
      <div className="settings-grid">
        {groups.map((group) => (
          <section className="panel detail-panel" key={group.title}>
            <div className="panel-heading">
              <h2>{group.title}</h2>
            </div>
            <ul className="permission-list">
              {group.items.map(([key, label]) => {
                const allowed = membership.permissions.includes(key)
                return (
                  <li key={key}>
                    <span>{label}</span>
                    <span className={allowed ? 'permission-on' : 'permission-off'}>
                      {allowed ? <Check size={15} /> : <Minus size={15} />}
                      {allowed ? 'Concedido' : 'Sem acesso'}
                    </span>
                  </li>
                )
              })}
            </ul>
          </section>
        ))}
      </div>
    </div>
  )
}

export function AccountPage() {
  const user = useWorkspace((state) => state.session?.user)
  const membership = useMembership()
  if (!user || !membership) return null
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Minha conta</h1>
          <p>Dados da sessão e do seu workspace.</p>
        </div>
      </div>
      <section className="panel detail-panel">
        <div className="panel-heading">
          <h2>Dados pessoais</h2>
        </div>
        <dl className="detail-grid">
          <div>
            <dt>Nome</dt>
            <dd>{user.name}</dd>
          </div>
          <div>
            <dt>E-mail</dt>
            <dd>{user.email}</dd>
          </div>
          <div>
            <dt>Perfil</dt>
            <dd>{roleLabels[membership.role]}</dd>
          </div>
          <div>
            <dt>Empresa ativa</dt>
            <dd>{membership.name}</dd>
          </div>
        </dl>
      </section>
      <Link className="button button--secondary" to="/selecionar-empresa">
        Selecionar empresa <ChevronRight size={16} />
      </Link>
    </div>
  )
}
