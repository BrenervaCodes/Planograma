import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import { Bell, Check, CheckCheck } from 'lucide-react'
import { formatRelative } from '../../app/config/locale'
import { queryClient } from '../../app/providers/session'
import { isActivityTarget } from '../../app/router/activity-target'
import {
  Busy,
  Button,
  EmptyState,
  ErrorState,
  IconButton,
  Select,
} from '../../components/ui/controls'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useWorkspace } from '../../stores/workspace'

export default function NotificationsPage() {
  const [unread, setUnread] = useState(false)
  const navigate = useNavigate()
  const scope = useCompanyScope(false)
  const query = useCompanyQuery(['notifications'], workspaceApi.notifications, false)
  const mutation = useMutation({
    mutationFn: ({ id }: { id?: string; target?: string }) =>
      id ? workspaceApi.readNotification(scope, id) : workspaceApi.readAllNotifications(scope),
    onSuccess: (_, { target }) => {
      void queryClient.invalidateQueries({
        queryKey: ['company', scope.companyId, 'notifications'],
      })
      if (
        useWorkspace.getState().session?.activeCompanyId === scope.companyId &&
        isActivityTarget(target)
      )
        navigate(target)
    },
  })
  const rows = query.data?.filter((record) => !unread || !record.read)
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Notificações</h1>
          <p>Acompanhe as atualizações da empresa selecionada.</p>
        </div>
        <Button
          disabled={mutation.isPending || !query.data?.some((item) => !item.read)}
          onClick={() => mutation.mutate({})}
        >
          <CheckCheck size={16} /> Marcar todas como lidas
        </Button>
      </div>
      <section className="panel list-panel" aria-label="Notificações da empresa">
        <div className="list-toolbar">
          <Select
            aria-label="Filtrar notificações"
            value={unread ? 'unread' : 'all'}
            onChange={(event) => setUnread(event.target.value === 'unread')}
          >
            <option value="all">Todas</option>
            <option value="unread">Não lidas</option>
          </Select>
        </div>
        {mutation.isError && <ErrorState error={mutation.error} />}
        {query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : !rows ? (
          <Busy />
        ) : rows.length ? (
          <ul className="notification-list">
            {rows.map((item) => (
              <li key={item.id}>
                <span className="activity-icon activity-icon--published">
                  <Bell size={16} />
                </span>
                <div>
                  <strong>
                    {item.title}
                    {!item.read && <i className="active-dot" title="Não lida" />}
                  </strong>
                  <p>{item.description}</p>
                  <time dateTime={item.createdAt}>{formatRelative(item.createdAt)}</time>
                </div>
                {isActivityTarget(item.target) && (
                  <Button
                    variant="ghost"
                    disabled={mutation.isPending}
                    onClick={() => mutation.mutate({ id: item.id, target: item.target })}
                  >
                    Abrir
                  </Button>
                )}
                {!item.read && (
                  <IconButton
                    label={`Marcar como lida: ${item.title}`}
                    disabled={mutation.isPending}
                    onClick={() => mutation.mutate({ id: item.id })}
                  >
                    <Check size={17} />
                  </IconButton>
                )}
              </li>
            ))}
          </ul>
        ) : (
          <EmptyState>Não há notificações para este filtro.</EmptyState>
        )}
      </section>
    </div>
  )
}
