package app

import (
	"net/http"
	"strconv"
	"time"
	_ "time/tzdata" // America/Sao_Paulo disponível mesmo sem tzdata no sistema
)

// Painel. O mock (summarize em src/mocks/data.ts) usa séries ilustrativas; aqui
// todos os números vêm dos dados da empresa:
//   - lojas: lojas ativas no escopo;
//   - publicados: planogramas publicados no escopo;
//   - pendentes: publicações ativas dos planogramas do escopo;
//   - conformidade: média da taxa de execução nas lojas do escopo.
// As variações comparam o período com o período anterior de mesmo tamanho e
// ficam null quando não há base de comparação.

type dashboardMetric struct {
	Value float64  `json:"value"`
	Delta *float64 `json:"delta"`
}

type dashboardPoint struct {
	Label     string `json:"label"`
	Scheduled int    `json:"scheduled"`
	Completed int    `json:"completed"`
}

var monthAbbr = [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

func dayLabel(t time.Time) string {
	return strconv.Itoa(t.Day()) + " " + monthAbbr[t.Month()-1]
}

func saoPaulo() *time.Location {
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return loc
	}
	return time.UTC
}

func (a *API) getDashboard(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)

	days := 30
	switch query(r, "days") {
	case "7":
		days = 7
	case "90":
		days = 90
	}
	region, banner, cluster := query(r, "region"), query(r, "banner"), query(r, "cluster")
	category, owner := query(r, "category"), query(r, "owner")
	now := a.now()
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	previous := cutoff.Add(-time.Duration(days) * 24 * time.Hour)
	filtered := len(scope.StoreIDs) > 0 || region != "" || banner != "" || cluster != "" || category != "" || owner != ""

	// Lojas do escopo.
	stores := db.Table("stores").Where("company_id = ? AND active", scope.CompanyID)
	if region != "" {
		stores = stores.Where("region = ?", region)
	}
	if banner != "" {
		stores = stores.Where("banner = ?", banner)
	}
	if cluster != "" {
		stores = stores.Where("EXISTS (SELECT 1 FROM store_clusters sc WHERE sc.store_id = stores.id AND sc.cluster_id = ?)", cluster)
	}
	if len(scope.StoreIDs) > 0 {
		stores = stores.Where("id IN ?", scope.StoreIDs)
	}
	var storeIDs []string
	if err := stores.Pluck("id", &storeIDs).Error; err != nil {
		return internal("lojas do painel", err)
	}
	if storeIDs == nil {
		storeIDs = []string{}
	}

	// Planogramas do escopo.
	plans := db.Model(&planogramRow{}).Where("company_id = ?", scope.CompanyID).
		Where("EXISTS (SELECT 1 FROM planogram_stores ps WHERE ps.planogram_id = planograms.id AND ps.store_id IN ?)", nonEmpty(storeIDs))
	if owner != "" {
		plans = plans.Where("owner = ?", owner)
	}
	if category != "" {
		plans = plans.Where("category = ?", category)
	}
	var scoped []planogramRow
	if err := plans.Order("updated_at DESC, seq DESC").Find(&scoped).Error; err != nil {
		return internal("planogramas do painel", err)
	}
	distribution := map[string]int{"approved": 0, "draft": 0, "review": 0, "published": 0, "executed": 0}
	scopedIDs := make([]string, 0, len(scoped))
	publishedNow, publishedBefore := 0, 0
	var recentRows []planogramRow
	for _, p := range scoped {
		distribution[p.Status]++
		scopedIDs = append(scopedIDs, p.ID)
		if p.Status == "published" {
			if !p.UpdatedAt.Before(cutoff) {
				publishedNow++
			} else if !p.UpdatedAt.Before(previous) {
				publishedBefore++
			}
		}
		if !p.UpdatedAt.Before(cutoff) && len(recentRows) < 5 {
			recentRows = append(recentRows, p)
		}
	}
	recent, err := a.planogramsWithStores(ctx, recentRows)
	if err != nil {
		return err
	}

	var pending int64
	if err := db.Table("publications").Where("company_id = ? AND status = 'active' AND planogram_id IN ?", scope.CompanyID, nonEmpty(scopedIDs)).
		Count(&pending).Error; err != nil {
		return internal("publicações pendentes", err)
	}

	// Execuções das lojas do escopo: conformidade e evolução.
	var executions []struct {
		ExecutionRate float64
		DueAt         time.Time
		CompletedAt   *time.Time
	}
	if err := db.Table("executions").Select("execution_rate, due_at, completed_at").
		Where("company_id = ? AND store_id IN ?", scope.CompanyID, nonEmpty(storeIDs)).Scan(&executions).Error; err != nil {
		return internal("execuções do painel", err)
	}
	complianceNow, complianceBefore := average(executions, cutoff, now), average(executions, previous, cutoff)

	points := 12
	if days == 7 {
		points = 7
	}
	loc := saoPaulo()
	bucket := time.Duration(days) * 24 * time.Hour / time.Duration(points)
	trend := make([]dashboardPoint, points)
	for i := range trend {
		end := now.Add(-time.Duration(points-1-i) * bucket)
		start := end.Add(-bucket)
		point := dashboardPoint{Label: dayLabel(end.In(loc))}
		for _, e := range executions {
			if e.DueAt.After(start) && !e.DueAt.After(end) {
				point.Scheduled++
			}
			if e.CompletedAt != nil && e.CompletedAt.After(start) && !e.CompletedAt.After(end) {
				point.Completed++
			}
		}
		trend[i] = point
	}

	// Atividade recente do período. Com filtro, só a ligada aos planogramas do
	// escopo, como no mock.
	var activity []notificationRow
	actQ := db.Where("company_id = ? AND created_at >= ?", scope.CompanyID, cutoff)
	if filtered {
		targets := make([]string, len(scopedIDs))
		for i, id := range scopedIDs {
			targets[i] = "/planogramas/" + id
		}
		actQ = actQ.Where("target IN ?", nonEmpty(targets))
	}
	if err := actQ.Order("created_at DESC, seq DESC").Limit(4).Find(&activity).Error; err != nil {
		return internal("atividade do painel", err)
	}
	if activity == nil {
		activity = []notificationRow{}
	}

	attention, err := a.attention(r, scope.CompanyID, cutoff, now, distribution)
	if err != nil {
		return err
	}

	delta := func(current, before float64, base bool) *float64 {
		if !base {
			return nil
		}
		d := current - before
		return &d
	}
	return writeJSON(w, r, http.StatusOK, map[string]any{
		"updatedAt": now,
		"metrics": map[string]dashboardMetric{
			"stores":    {Value: float64(len(storeIDs))},
			"published": {Value: float64(distribution["published"]), Delta: delta(float64(publishedNow), float64(publishedBefore), publishedNow+publishedBefore > 0)},
			"pending":   {Value: float64(pending)},
			"compliance": {
				Value: roundTenth(complianceNow.value),
				Delta: delta(roundTenth(complianceNow.value), roundTenth(complianceBefore.value), complianceNow.count > 0 && complianceBefore.count > 0),
			},
		},
		"distribution": distribution,
		"trend":        trend,
		"recent":       recent,
		"activity":     activity,
		"attention":    attention,
	})
}

func (a *API) attention(r *http.Request, companyID string, cutoff, now time.Time, distribution map[string]int) (map[string]int, error) {
	db := a.db.WithContext(r.Context())
	count := func(q string, args ...any) (int, error) {
		var n int64
		if err := db.Raw(q, args...).Scan(&n).Error; err != nil {
			return 0, internal("indicador de atenção", err)
		}
		return int(n), nil
	}
	imports, err := count(`SELECT count(*) FROM imports WHERE company_id = ? AND status IN ('failed','completed_with_errors') AND updated_at >= ?`, companyID, cutoff)
	if err != nil {
		return nil, err
	}
	dueLimit := now.AddDate(0, 0, 14).Format("2006-01-02")
	projects, err := count(`SELECT count(*) FROM projects WHERE company_id = ? AND status IN ('planned','in_progress')
		AND due_date <> '' AND due_date <= ?`, companyID, dueLimit)
	if err != nil {
		return nil, err
	}
	noImage, err := count(`SELECT count(*) FROM products WHERE company_id = ? AND active AND image_id IS NULL`, companyID)
	if err != nil {
		return nil, err
	}
	noDimensions, err := count(`SELECT count(*) FROM products WHERE company_id = ? AND active AND width IS NULL`, companyID)
	if err != nil {
		return nil, err
	}
	// Categoria a revisar: ativa e sem nenhum produto ativo.
	categories, err := count(`SELECT count(*) FROM categories c WHERE c.company_id = ? AND c.active AND NOT EXISTS
		(SELECT 1 FROM products p WHERE p.company_id = c.company_id AND p.category = c.name AND p.active)`, companyID)
	if err != nil {
		return nil, err
	}
	return map[string]int{
		"Em desenvolvimento":         distribution["draft"],
		"Aguardando aprovação":       distribution["review"],
		"Importações com erros":      imports,
		"Projetos próximos do prazo": projects,
		"Produtos sem imagem":        noImage,
		"Produtos sem dimensões":     noDimensions,
		"Categorias a revisar":       categories,
	}, nil
}

type rateAverage struct {
	value float64
	count int
}

// average é a média da taxa de execução das execuções com prazo no intervalo.
func average(executions []struct {
	ExecutionRate float64
	DueAt         time.Time
	CompletedAt   *time.Time
}, from, to time.Time) rateAverage {
	var sum float64
	n := 0
	for _, e := range executions {
		if !e.DueAt.Before(from) && e.DueAt.Before(to) {
			sum += e.ExecutionRate
			n++
		}
	}
	if n == 0 {
		return rateAverage{}
	}
	return rateAverage{value: sum / float64(n), count: n}
}

func roundTenth(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

// nonEmpty evita `IN ()` vazio (erro de sintaxe no Postgres): uma lista vazia
// vira um valor que não casa com nada.
func nonEmpty(ids []string) []string {
	if len(ids) == 0 {
		return []string{"__nenhum__"}
	}
	return ids
}
