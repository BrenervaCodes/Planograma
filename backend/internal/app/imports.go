package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"planograma/backend/internal/domain/derr"
)

// imports: importação de produtos por CSV. Referência: src/mocks/imports/
// (handlers.ts e model.ts), docs/IMPORT_FLOW.md.
//
// O envio lê o arquivo e guarda as linhas no job; a validação grava a revisão e
// o resultado por linha (coluna checked); a execução agenda o job, e
// runImportWorker grava no catálogo depois de ImportDelay. Na gravação, as
// linhas são validadas de novo contra o catálogo atual: se o resultado mudou
// desde a revisão confirmada, o job falha e pede nova validação, como no mock.

const (
	// importPollInterval é a frequência com que o worker procura jobs vencidos.
	importPollInterval = 200 * time.Millisecond
	// importMaxBody é o limite do multipart: o arquivo mais os outros campos.
	importMaxBody = csvUploadLimit + 1<<20

	importCatalogChanged = "O catálogo mudou após a validação. Revise o mapeamento e valide o arquivo novamente."
	// importWriteFailed não existe no mock: é a saída para uma falha inesperada
	// na gravação, para o job não ficar em processamento para sempre.
	importWriteFailed = "Não foi possível gravar a importação. Valide o arquivo novamente."
)

func (a *API) importRoutes() []Route {
	upload := post("/imports", perms(PermImportView, PermImportCreate), a.createImport)
	upload.MaxBody = importMaxBody
	return []Route{
		get("/imports", perms(PermImportView), a.listImports),
		upload,
		get("/imports/{id}", perms(PermImportView), a.getImport),
		post("/imports/{id}/validate", perms(PermImportView, PermImportCreate), a.validateImport),
		get("/imports/{id}/rows", perms(PermImportView), a.importRows),
		post("/imports/{id}/execute", perms(PermImportView, PermImportExecute, PermProductEdit), a.executeImport),
	}
}

// ---------------------------------------------------------------- modelo

type importResult struct {
	Inserted int `json:"inserted"`
	Updated  int `json:"updated"`
	Skipped  int `json:"skipped"`
}

type importValidation struct {
	Revision int `json:"revision"`
	Inserted int `json:"inserted"`
	Updated  int `json:"updated"`
	Invalid  int `json:"invalid"`
}

// importJobRow é a linha de imports. rows e checked são pesados: só os handlers
// que precisam deles os carregam (ver importJobColumns).
type importJobRow struct {
	ID               string
	CompanyID        string
	Type             string
	FileName         string
	Status           string
	CreatedBy        string
	Total            int
	Result           JSON[*importResult]
	Options          JSON[csvOptions]
	Columns          JSON[[]string]
	Sample           JSON[[]csvSample]
	SuggestedMapping JSON[importMapping]
	Mapping          JSON[importMapping]
	Validation       JSON[*importValidation]
	Failure          *string
	CreateCategories bool
	Rows             JSON[[]csvSample]
	Checked          JSON[[]importChecked]
	DueAt            *time.Time
	Seq              int64 `gorm:"->"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
	FinishedAt       *time.Time
}

func (importJobRow) TableName() string { return "imports" }

var importSummaryColumns = []string{
	"id", "type", "file_name", "status", "created_by", "total", "result", "created_at", "updated_at", "finished_at",
}

var importJobColumns = append(append([]string(nil), importSummaryColumns...),
	"company_id", "options", "columns", "sample", "suggested_mapping", "mapping", "validation", "failure",
	"create_categories", "due_at")

// importValidateColumns: a validação relê as linhas do arquivo, mas não precisa
// da validação anterior (checked).
var importValidateColumns = append(append([]string(nil), importJobColumns...), "rows")

// ImportSummary é o ImportSummary do contrato (histórico).
type ImportSummary struct {
	ID         string        `json:"id"`
	Type       string        `json:"type"`
	FileName   string        `json:"fileName"`
	Status     string        `json:"status"`
	CreatedBy  string        `json:"createdBy"`
	CreatedAt  time.Time     `json:"createdAt"`
	UpdatedAt  time.Time     `json:"updatedAt"`
	FinishedAt *time.Time    `json:"finishedAt"`
	Total      int           `json:"total"`
	Result     *importResult `json:"result"`
}

// ImportJob é o ImportJob do contrato. createCategories só aparece depois da
// primeira validação, como no mock.
type ImportJob struct {
	ImportSummary
	Options          csvOptions        `json:"options"`
	Columns          []string          `json:"columns"`
	Sample           []csvSample       `json:"sample"`
	SuggestedMapping importMapping     `json:"suggestedMapping"`
	Mapping          importMapping     `json:"mapping"`
	Validation       *importValidation `json:"validation"`
	Failure          *string           `json:"failure"`
	CreateCategories *bool             `json:"createCategories,omitempty"`
}

func (r importJobRow) summary() ImportSummary {
	return ImportSummary{
		ID: r.ID, Type: r.Type, FileName: r.FileName, Status: r.Status, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FinishedAt: r.FinishedAt, Total: r.Total,
		Result: r.Result.V,
	}
}

func (r importJobRow) job() ImportJob {
	job := ImportJob{
		ImportSummary: r.summary(), Options: r.Options.V, Columns: nonNil(r.Columns.V),
		Sample: r.Sample.V, SuggestedMapping: r.SuggestedMapping.V, Mapping: r.Mapping.V,
		Validation: r.Validation.V, Failure: r.Failure,
	}
	if job.Sample == nil {
		job.Sample = []csvSample{}
	}
	if job.SuggestedMapping == nil {
		job.SuggestedMapping = importMapping{}
	}
	if r.Mapping.V != nil {
		createCategories := r.CreateCategories
		job.CreateCategories = &createCategories
	}
	return job
}

// importNow é o relógio da API na precisão do Postgres (microssegundos): o job
// devolvido na escrita é igual ao lido depois.
func (a *API) importNow() time.Time {
	return a.now().Truncate(time.Microsecond)
}

// importBodyTooLarge diz se a leitura do corpo parou no limite da rota (413).
func importBodyTooLarge(err error) bool {
	var de *derr.Error
	return errors.As(err, &de) && de.Kind == derr.KindPayloadTooLarge
}

func errImportNotFound() *Error {
	return errNotFound("IMPORT_NOT_FOUND", "Importação não encontrada.")
}

func errCategoryForbidden() *Error {
	return Fail(http.StatusForbidden, "FORBIDDEN", "Você não tem permissão para cadastrar categorias.")
}

// findImport busca o job da empresa com as colunas pedidas. lock trava a linha
// até o fim da transação (validação e execução não correm juntas).
func findImport(db *gorm.DB, companyID, id string, columns []string, lock bool) (importJobRow, error) {
	q := db.Model(&importJobRow{}).Where("company_id = ? AND id = ?", companyID, id)
	if columns != nil {
		q = q.Select(columns)
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []importJobRow
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		return importJobRow{}, internal("buscar importação", err)
	}
	if len(rows) == 0 {
		return importJobRow{}, errImportNotFound()
	}
	return rows[0], nil
}

// importCatalog lê os produtos e as categorias da empresa, na ordem das listas.
func importCatalog(db *gorm.DB, companyID string) ([]productRow, []categoryRow, error) {
	var products []productRow
	if err := db.Where("company_id = ?", companyID).Order("seq DESC").Find(&products).Error; err != nil {
		return nil, nil, internal("listar produtos", err)
	}
	var categories []categoryRow
	if err := db.Where("company_id = ?", companyID).Order("seq DESC").Find(&categories).Error; err != nil {
		return nil, nil, internal("listar categorias", err)
	}
	return products, categories, nil
}

// ---------------------------------------------------------------- consulta

func (a *API) listImports(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&importJobRow{}).Select(importSummaryColumns).
		Where("company_id = ?", scope.CompanyID)
	if status := r.URL.Query().Get("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	q = whereSearch(q, query(r, "search"), "file_name", "created_by")
	page, err := listPage[importJobRow](q, "seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items := make([]ImportSummary, len(page.Items))
	for i, row := range page.Items {
		items[i] = row.summary()
	}
	return writeJSON(w, r, http.StatusOK, Page[ImportSummary]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getImport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	job, err := findImport(a.db.WithContext(ctx), scopeFrom(ctx).CompanyID, chi.URLParam(r, "id"), importJobColumns, false)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, job.job())
}

// importRows é a revisão paginada da validação. A revisão pedida precisa ser a
// atual, para a interface não misturar duas validações.
func (a *API) importRows(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	job, err := findImport(a.db.WithContext(ctx), scopeFrom(ctx).CompanyID, chi.URLParam(r, "id"),
		[]string{"id", "validation", "checked"}, false)
	if err != nil {
		return err
	}
	params := r.URL.Query()
	revision := 0.0 // Number(null), quando o parâmetro falta
	if params.Has("revision") {
		revision = importJSNumber(params.Get("revision"))
	}
	if job.Validation.V == nil || revision != float64(job.Validation.V.Revision) {
		return errConflict("STALE_IMPORT_VALIDATION", "Abra a validação mais recente para consultar as linhas.")
	}
	status := params.Get("status")
	search := query(r, "search")
	rows := []ImportRow{}
	for _, checked := range job.Checked.V {
		row := checked.View
		kind := "valid"
		if row.Action == "invalid" {
			kind = "invalid"
		}
		if (status == "" || status == kind) &&
			matchesSearch(search, row.SKU, row.Name, row.Category, strconv.Itoa(row.Line)) {
			rows = append(rows, row)
		}
	}
	return writeJSON(w, r, http.StatusOK, paginate(rows, pageParams(r)))
}

var importDecimalLiteral = regexp.MustCompile(`^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$`)

// importJSNumber é o Number(texto) do JavaScript, que o mock aplica ao parâmetro
// revision: aceita espaços nas pontas, notação científica e prefixos 0x, 0o e
// 0b; vazio é 0 e o resto é NaN.
func importJSNumber(text string) float64 {
	text = importTrim(text)
	switch text {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(text) > 2 && text[0] == '0' {
		base := 0
		switch text[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			value, err := strconv.ParseUint(text[2:], base, 64)
			if err != nil {
				return math.NaN()
			}
			return float64(value)
		}
	}
	if !importDecimalLiteral.MatchString(text) {
		return math.NaN()
	}
	value, _ := strconv.ParseFloat(text, 64)
	return value
}

// ---------------------------------------------------------------- envio

// importForm são os campos do multipart como o mock os lê com form.get(): vale a
// primeira ocorrência de cada nome. Campo de texto enviado como arquivo (ou o
// contrário) é guardado como ausente.
type importForm struct {
	file                               []byte
	fileName                           string
	fileSize                           int64
	hasFile                            bool
	kind, delimiter, decimal, encoding *string
}

var (
	errImportBodyTooLarge = errors.New("multipart acima do limite")
	// errImportUnreadable: o corpo não é um multipart legível. O mock responde
	// 415, como para arquivo ausente.
	errImportUnreadable = errors.New("multipart ilegível")
)

// readImportForm lê o multipart inteiro.
func readImportForm(r *http.Request) (*importForm, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, errImportUnreadable
	}
	form := &importForm{}
	seen := map[string]bool{}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return form, nil
		}
		if err != nil {
			return importFormFailure(err)
		}
		name := part.FormName()
		first := !seen[name]
		seen[name] = true
		isFile := part.FileName() != ""
		switch {
		case first && name == "file" && isFile:
			form.hasFile, form.fileName = true, part.FileName()
			form.file, form.fileSize, err = readImportFile(part)
		case first && !isFile && (name == "type" || name == "delimiter" || name == "decimal" || name == "encoding"):
			var data []byte
			data, err = io.ReadAll(part)
			value := string(data)
			switch name {
			case "type":
				form.kind = &value
			case "delimiter":
				form.delimiter = &value
			case "decimal":
				form.decimal = &value
			case "encoding":
				form.encoding = &value
			}
		default:
			_, err = io.Copy(io.Discard, part)
		}
		if err != nil {
			return importFormFailure(err)
		}
	}
}

func importFormFailure(err error) (*importForm, error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, errImportBodyTooLarge
	}
	return nil, errImportUnreadable
}

// readImportFile guarda até o limite e conta o resto, para responder 413 com o
// tamanho real.
func readImportFile(part *multipart.Part) ([]byte, int64, error) {
	data, err := io.ReadAll(io.LimitReader(part, csvUploadLimit+1))
	if err != nil {
		return nil, 0, err
	}
	rest, err := io.Copy(io.Discard, part)
	if err != nil {
		return nil, 0, err
	}
	return data, int64(len(data)) + rest, nil
}

func (a *API) createImport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	createdBy := scope.Principal.Name
	if createdBy == "" {
		createdBy = "Usuário"
	}
	tooLarge := Fail(http.StatusRequestEntityTooLarge, "IMPORT_FILE_TOO_LARGE", "O CSV pode ter até 5 MB neste fluxo.")
	form, err := readImportForm(r)
	if errors.Is(err, errImportBodyTooLarge) {
		return tooLarge.WithCause(err)
	}
	// O nome vai para file_name (até 255 caracteres). Navegadores não enviam
	// nomes maiores; o mock não tem esse limite.
	if err != nil || !form.hasFile || form.kind == nil || *form.kind != "products" ||
		!strings.HasSuffix(strings.ToLower(form.fileName), ".csv") || utf8.RuneCountInString(form.fileName) > 255 {
		return Fail(http.StatusUnsupportedMediaType, "UNSUPPORTED_IMPORT_FILE", "Selecione um arquivo CSV para importar produtos.")
	}
	if form.fileSize > csvUploadLimit {
		return tooLarge
	}
	var options csvOptions
	if form.delimiter != nil && form.decimal != nil && form.encoding != nil {
		options = csvOptions{Delimiter: *form.delimiter, Decimal: *form.decimal, Encoding: *form.encoding}
	}
	if !options.valid() {
		return errInvalid("INVALID_CSV_OPTIONS", "Revise a codificação, o separador de colunas e o separador decimal.")
	}
	columns, rows, err := readCSV(form.file, options)
	if err != nil {
		var invalid *csvFormatError
		if errors.As(err, &invalid) {
			return errInvalid("INVALID_CSV", invalid.message)
		}
		return internal("ler CSV", err)
	}

	now := a.importNow()
	sample := rows[:min(5, len(rows))]
	job := importJobRow{
		ID: newID(), CompanyID: scope.CompanyID, Type: "products", FileName: form.fileName, Status: "uploaded",
		CreatedBy: createdBy, Total: len(rows), Options: NewJSON(options), Columns: NewJSON(columns),
		Sample: NewJSON(sample), SuggestedMapping: NewJSON(suggestImportMapping(columns)),
		Rows: NewJSON(rows), CreatedAt: now, UpdatedAt: now,
	}
	if err := a.db.WithContext(ctx).Create(&job).Error; err != nil {
		return internal("criar importação", err)
	}
	return writeJSON(w, r, http.StatusCreated, job.job())
}

// ---------------------------------------------------------------- validação

func (a *API) validateImport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	var body struct {
		Mapping          json.RawMessage `json:"mapping"`
		CreateCategories json.RawMessage `json:"createCategories"`
	}
	bodyErr := decode(r, &body)
	var mapping importMapping
	createCategories, valid := false, bodyErr == nil
	if valid {
		mapping, valid = parseImportMapping(body.Mapping)
	}
	if valid && len(body.CreateCategories) > 0 {
		valid = !isJSONNull(body.CreateCategories) && json.Unmarshal(body.CreateCategories, &createCategories) == nil
	}

	var saved ImportJob
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		job, err := findImport(tx, scope.CompanyID, chi.URLParam(r, "id"), importValidateColumns, true)
		if err != nil {
			return err
		}
		if bodyErr != nil {
			return invalidBody(bodyErr, "INVALID_IMPORT_MAPPING", "Revise o mapeamento do arquivo.")
		}
		if !valid {
			return errInvalid("INVALID_IMPORT_MAPPING", "Revise o mapeamento do arquivo.")
		}
		if job.Status != "uploaded" && job.Status != "validated" && job.Status != "failed" {
			return errConflict("IMPORT_NOT_EDITABLE", "A importação já foi enviada para processamento.")
		}
		if createCategories && !scope.Can(PermCategoryManage) {
			return errCategoryForbidden()
		}
		if problem := importMappingProblem(mapping, len(job.Columns.V)); problem != "" {
			return errInvalid("INVALID_IMPORT_MAPPING", problem)
		}

		products, categories, err := importCatalog(tx, scope.CompanyID)
		if err != nil {
			return err
		}
		checked := validateImportRows(importValidationInput{
			rows: job.Rows.V, columns: job.Columns.V, mapping: mapping, options: job.Options.V,
			products: products, categories: categories, createCategories: createCategories,
		})
		revision := 1
		if job.Validation.V != nil {
			revision = job.Validation.V.Revision + 1
		}
		validation := &importValidation{Revision: revision}
		validation.Inserted, validation.Updated, validation.Invalid = importValidationCounts(checked)
		now := a.importNow()
		if err := tx.Model(&importJobRow{}).Where("id = ?", job.ID).UpdateColumns(map[string]any{
			"checked": NewJSON(checked), "validation": NewJSON(validation), "mapping": NewJSON(mapping),
			"create_categories": createCategories, "status": "validated", "updated_at": now,
			"finished_at": nil, "failure": nil, "result": nil,
		}).Error; err != nil {
			return internal("gravar validação", err)
		}
		job.Validation, job.Mapping, job.CreateCategories = NewJSON(validation), NewJSON(mapping), createCategories
		job.Status, job.UpdatedAt, job.FinishedAt, job.Failure = "validated", now, nil, nil
		job.Result = JSON[*importResult]{}
		saved = job.job()
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, saved)
}

// ---------------------------------------------------------------- execução

// executeImport agenda a gravação da revisão confirmada. Repetir o pedido para a
// mesma revisão devolve o job em andamento (202) ou concluído (200).
func (a *API) executeImport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	var body struct {
		Revision json.RawMessage `json:"revision"`
	}
	bodyErr := decode(r, &body)
	revision, validRevision := 0.0, false
	if bodyErr == nil {
		revision, validRevision = jsonSafeInteger(body.Revision)
		validRevision = validRevision && revision >= 1
	} else if !importBodyTooLarge(bodyErr) {
		bodyErr = nil // corpo ilegível equivale a revisão ausente, como no mock
	}

	status := http.StatusAccepted
	var saved ImportJob
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		job, err := findImport(tx, scope.CompanyID, chi.URLParam(r, "id"), importJobColumns, true)
		if err != nil {
			return err
		}
		if bodyErr != nil {
			return bodyErr
		}
		validation := job.Validation.V
		if !validRevision || validation == nil || float64(validation.Revision) != revision {
			return errConflict("STALE_IMPORT_VALIDATION", "Valide a versão atual do mapeamento antes de importar.")
		}
		switch job.Status {
		case "processing":
			saved = job.job()
			return nil
		case "completed", "completed_with_errors":
			status, saved = http.StatusOK, job.job()
			return nil
		case "validated":
		default:
			return errConflict("IMPORT_NOT_READY", "Valide o arquivo antes de iniciar a importação.")
		}
		if job.CreateCategories && !scope.Can(PermCategoryManage) {
			return errCategoryForbidden()
		}
		if validation.Inserted+validation.Updated == 0 {
			return errInvalid("IMPORT_NO_VALID_ROWS", "O arquivo não tem linhas válidas para importar.")
		}
		now := a.importNow()
		due := now.Add(a.opts.ImportDelay)
		if err := tx.Model(&importJobRow{}).Where("id = ?", job.ID).UpdateColumns(map[string]any{
			"status": "processing", "updated_at": now, "due_at": due,
		}).Error; err != nil {
			return internal("agendar importação", err)
		}
		job.Status, job.UpdatedAt, job.DueAt = "processing", now, &due
		saved = job.job()
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, status, saved)
}

// ---------------------------------------------------------------- gravação

// runImportWorker processa as importações agendadas (status processing) cujo
// prazo venceu. Vários processos podem rodar o worker: cada job é travado com
// FOR UPDATE SKIP LOCKED.
func (a *API) runImportWorker(ctx context.Context) {
	ticker := time.NewTicker(importPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for ctx.Err() == nil {
				processed, err := a.processNextImport(ctx)
				if err != nil {
					if ctx.Err() == nil {
						a.log.Error().Err(err).Msg("falha ao processar importação de produtos")
					}
					break
				}
				if !processed {
					break
				}
			}
		}
	}
}

var errImportCatalogChanged = errors.New("catálogo alterado durante a gravação")

const importDueCondition = "status = 'processing' AND due_at <= ? AND mapping IS NOT NULL"

// processNextImport grava o próximo job vencido. Devolve false quando não há
// nenhum livre.
func (a *API) processNextImport(ctx context.Context) (bool, error) {
	now := a.importNow()
	db := a.db.WithContext(ctx)
	var due bool
	if err := db.Raw("SELECT EXISTS (SELECT 1 FROM imports WHERE "+importDueCondition+")", now).Scan(&due).Error; err != nil {
		return false, internal("procurar importações agendadas", err)
	}
	if !due {
		return false, nil
	}

	var jobID string
	err := db.Transaction(func(tx *gorm.DB) error {
		var jobs []importJobRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where(importDueCondition, now).Order("due_at, seq").Limit(1).Find(&jobs).Error; err != nil {
			return internal("travar importação", err)
		}
		if len(jobs) == 0 {
			return nil
		}
		jobID = jobs[0].ID
		return a.processImport(tx, jobs[0], now)
	})
	if err == nil || jobID == "" || ctx.Err() != nil {
		return jobID != "", err
	}
	// Falha inesperada (o mock não tem esse caminho): registra e encerra o job,
	// para ele não ser tentado de novo a cada ciclo.
	a.log.Error().Err(err).Str("import_id", jobID).Msg("importação de produtos falhou na gravação")
	if markErr := a.finishImport(db.Where("status = 'processing'"), jobID, "failed", nil, importWriteFailed, now); markErr != nil {
		return false, markErr
	}
	return true, nil
}

// processImport é o advanceImports do mock para um job: valida de novo contra o
// catálogo atual e grava se nada mudou desde a revisão confirmada.
func (a *API) processImport(tx *gorm.DB, job importJobRow, now time.Time) error {
	// As categorias ficam travadas (FOR SHARE) até o fim da gravação: uma
	// renomeação simultânea espera, e os produtos não ficam com o nome antigo.
	if err := tx.Exec("SELECT 1 FROM categories WHERE company_id = ? FOR SHARE", job.CompanyID).Error; err != nil {
		return internal("travar categorias", err)
	}
	products, categories, err := importCatalog(tx, job.CompanyID)
	if err != nil {
		return err
	}
	planned := importWrites(job.Checked.V)
	current := importWrites(validateImportRows(importValidationInput{
		rows: job.Rows.V, columns: job.Columns.V, mapping: job.Mapping.V, options: job.Options.V,
		products: products, categories: categories, createCategories: job.CreateCategories,
	}))
	if !sameImportWrites(planned, current) {
		return a.finishImport(tx, job.ID, "failed", nil, importCatalogChanged, now)
	}

	// Ponto de salvamento: se outro pedido mudou o catálogo entre a leitura e a
	// escrita, a gravação é desfeita e o job falha como no caso acima.
	var result importResult
	err = tx.Transaction(func(sp *gorm.DB) error {
		var err error
		result, err = applyImport(sp, job, planned, categories, now)
		return err
	})
	if errors.Is(err, errImportCatalogChanged) {
		return a.finishImport(tx, job.ID, "failed", nil, importCatalogChanged, now)
	}
	if err != nil {
		return err
	}
	status := "completed"
	if result.Skipped > 0 {
		status = "completed_with_errors"
	}
	return a.finishImport(tx, job.ID, status, &result, "", now)
}

// applyImport grava as categorias novas e os produtos. Produtos e categorias
// novos entram no início das listas (seq DESC), na ordem do arquivo; os
// atualizados mantêm a posição.
func applyImport(tx *gorm.DB, job importJobRow, planned []importWrite, categories []categoryRow, now time.Time) (importResult, error) {
	known := make(map[string]bool, len(categories))
	for _, category := range categories {
		known[normalize(category.Name)] = true
	}
	var created []categoryRow
	var inserted []productRow
	var updates []importWrite
	for _, row := range planned {
		key := normalize(row.fields.Category)
		if job.CreateCategories && !known[key] {
			known[key] = true
			created = append(created, categoryRow{
				ID: newID(), CompanyID: job.CompanyID, Name: row.fields.Category, NameKey: key,
				Active: true, UpdatedAt: now,
			})
		}
		if row.existing != nil {
			updates = append(updates, row)
			continue
		}
		product := importProductRow(row.fields)
		product.ID, product.CompanyID, product.UpdatedAt = newID(), job.CompanyID, now
		inserted = append(inserted, product)
	}

	if len(created) > 0 {
		if err := tx.Create(reversed(created)).Error; err != nil {
			return importResult{}, importWriteError("criar categorias", err)
		}
	}
	if len(inserted) > 0 {
		if err := tx.CreateInBatches(reversed(inserted), 500).Error; err != nil {
			return importResult{}, importWriteError("inserir produtos", err)
		}
	}
	for _, row := range updates {
		p := importProductRow(row.fields)
		result := tx.Exec(`UPDATE products SET sku = ?, sku_key = ?, ean = ?, name = ?, category = ?, brand = ?,
			supplier = ?, unit = ?, width = ?, height = ?, depth = ?, image_id = ?, active = ?, updated_at = ?
			WHERE company_id = ? AND id = ? AND updated_at = ?`,
			p.SKU, p.SKUKey, p.EAN, p.Name, p.Category, p.Brand, p.Supplier, p.Unit, p.Width, p.Height, p.Depth,
			p.ImageID, p.Active, now, job.CompanyID, row.existing.ID, row.existing.UpdatedAt)
		if result.Error != nil {
			return importResult{}, importWriteError("atualizar produto", result.Error)
		}
		if result.RowsAffected == 0 {
			return importResult{}, errImportCatalogChanged
		}
	}
	return importResult{
		Inserted: len(inserted), Updated: len(updates), Skipped: job.Total - len(inserted) - len(updates),
	}, nil
}

// importWriteError trata violação de unicidade (SKU, GTIN ou categoria gravados
// por outro pedido depois da validação) como catálogo alterado.
func importWriteError(op string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errImportCatalogChanged
	}
	return internal(op, err)
}

func importProductRow(f importProductFields) productRow {
	p := productRow{
		SKU: f.SKU, SKUKey: normalize(f.SKU), EAN: f.EAN, Name: f.Name, Category: f.Category, Brand: f.Brand,
		Supplier: f.Supplier, Unit: f.Unit, ImageID: f.ImageID, Active: f.Active,
	}
	if d := f.Dimensions; d != nil {
		p.Width, p.Height, p.Depth = &d.Width, &d.Height, &d.Depth
	}
	return p
}

// finishImport encerra o job. O mock não limpa o resultado numa falha nem a
// falha num sucesso: os dois já estão nulos desde a validação.
func (a *API) finishImport(db *gorm.DB, id, status string, result *importResult, failure string, now time.Time) error {
	updates := map[string]any{"status": status, "updated_at": now, "finished_at": now, "due_at": nil}
	if result != nil {
		updates["result"] = NewJSON(result)
	}
	if failure != "" {
		updates["failure"] = failure
	}
	if err := db.Model(&importJobRow{}).Where("id = ?", id).UpdateColumns(updates).Error; err != nil {
		return internal("encerrar importação", err)
	}
	return nil
}
