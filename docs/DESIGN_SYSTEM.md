# Design system

O tema operacional usa superfícies claras, navegação verde-escura e Inter servida localmente. `src/styles/tokens.css` define as cores, tipografia, dimensões e estados globais. Os breakpoints preservam o menu fixo no desktop e o recolhem atrás de um acionador no celular.

`components/ui` concentra botões, links com ação, botões de ícone com nomes acessíveis, selects nativos, badges com texto, disclosure, diálogo nativo, feedback e estados vazios. `components/tables` oferece barra de busca, filtros e paginação. Skeletons aparecem no carregamento do painel, `progress` representa o andamento e estados de formulário são anunciáveis.

Use rótulos visíveis, foco de alto contraste, feedback junto da ação e texto nos estados, além da cor. Use diálogo quando o foco precisar ficar contido, e formulário inline onde a edição puder ocorrer no próprio fluxo. Em telas estreitas, mantenha as ações acessíveis e permita rolagem horizontal dentro da tabela.

Formatação pt-BR e fuso padrão de São Paulo estão em `app/config/locale.ts`. Ao suportar mais localidades, substitua os formatadores padrão pelo contexto do usuário e mova textos para catálogos de tradução. Abas complexas, drawers especializados e combobox virtualizado acompanham os módulos que precisarem desses controles.
