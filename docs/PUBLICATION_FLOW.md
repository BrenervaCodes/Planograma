# Fluxo de publicação proposto

Selecione versão aprovada, destinos por loja, bandeira, regional ou cluster, prioridade, data de publicação, vigência, prazo, instruções, anexos e opções de notificação. Consulte a compatibilidade por loja antes de confirmar.

A prévia deve retornar quantidade de lojas, versão, equipamentos, lacunas de sortimento, conflitos de vigência e impedimentos. O backend deve validar novamente ao publicar, já que os dados podem mudar após a prévia. Use chave de idempotência e indique os resultados por loja em operações assíncronas.

| Etapa                   | Contrato previsto                                                      |
| ----------------------- | ---------------------------------------------------------------------- |
| Avaliar compatibilidade | `POST /publications/preview` retorna bloqueios e avisos por loja       |
| Publicar ou agendar     | `POST /publications` retorna `201` ou `202` conforme o processamento   |
| Acompanhar              | `GET /publications/{id}` retorna estado geral e resultados por destino |
| Cancelar agendamento    | `POST /publications/{id}/cancel` valida a transição                    |

A lista atual consulta publicações simuladas e seus percentuais. O fluxo de criação, agendamento, substituição e execução está previsto para as fases de operação.
