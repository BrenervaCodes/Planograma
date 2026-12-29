package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"gorm.io/gorm"
)

// Biblioteca de imagens e imagens do produto. O arquivo fica em disco (a.files),
// sob uma chave gerada pelo servidor (images/<empresa>/<id>); a tabela images
// guarda os metadados, o tipo detectado pelos bytes, o tamanho e o sha256.
//
// A posição frontal do produto é products.image_id; as demais (lateral,
// superior e traseira) ficam em product_image_links. Uma imagem arquivada não
// entra em vínculo novo, mas continua servindo nos vínculos que já tem.

const (
	// maxImageFileBytes é o imageFileLimit do contrato
	// (src/contracts/catalog-library.ts).
	maxImageFileBytes int64 = 5 << 20
	// imageUploadOverhead é a folga do limite de corpo da rota de envio para as
	// fronteiras e os demais campos do multipart.
	imageUploadOverhead int64 = 64 << 10
)

// imagePositions na ordem do contrato (frontal, lateral, superior, traseira).
var imagePositions = []string{"front", "side", "top", "back"}

var (
	jpegFileName = regexp.MustCompile(`(?i)\.jpe?g$`)
	pngFileName  = regexp.MustCompile(`(?i)\.png$`)
	webpFileName = regexp.MustCompile(`(?i)\.webp$`)
)

// imageTypeFromName é o imageTypeFromName do contrato: o tipo pela extensão.
func imageTypeFromName(name string) string {
	switch {
	case jpegFileName.MatchString(name):
		return "image/jpeg"
	case pngFileName.MatchString(name):
		return "image/png"
	case webpFileName.MatchString(name):
		return "image/webp"
	}
	return ""
}

// detectImageType é o detectImageType do mock: o tipo pela assinatura dos
// primeiros bytes, nunca pelo Content-Type que o cliente declarou.
func detectImageType(content []byte) string {
	switch {
	case bytes.HasPrefix(content, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "image/png"
	case bytes.HasPrefix(content, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case len(content) >= 12 && string(content[:4]) == "RIFF" && string(content[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// imageFileLimit é o limite do arquivo de imagem: o do contrato, ou
// MAX_UPLOAD_BYTES quando a configuração for menor.
func (a *API) imageFileLimit() int64 {
	if limit := a.opts.MaxUploadBytes; limit > 0 && limit < maxImageFileBytes {
		return limit
	}
	return maxImageFileBytes
}

type catalogImageRow struct {
	ID         string
	CompanyID  string
	Name       string
	AltText    string
	Active     bool
	FileName   string
	MimeType   string
	Size       int64
	StorageKey string
	Checksum   string
	Seq        int64 `gorm:"->"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (catalogImageRow) TableName() string { return "images" }

// CatalogImage é o tipo CatalogImage do contrato. productCount conta os
// produtos distintos que usam a imagem, em qualquer posição.
type CatalogImage struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	AltText      string    `json:"altText"`
	Active       bool      `json:"active"`
	FileName     string    `json:"fileName"`
	MimeType     string    `json:"mimeType"`
	Size         int64     `json:"size"`
	ProductCount int64     `json:"productCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (r catalogImageRow) catalogImage(productCount int64) CatalogImage {
	return CatalogImage{
		ID: r.ID, Name: r.Name, AltText: r.AltText, Active: r.Active, FileName: r.FileName,
		MimeType: r.MimeType, Size: r.Size, ProductCount: productCount,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
}

// ProductImage é o tipo ProductImage do contrato.
type ProductImage struct {
	Position string       `json:"position"`
	Image    CatalogImage `json:"image"`
}

// ImageUsage é o tipo ImageUsage do contrato: um produto que usa a imagem e em
// quais posições.
type ImageUsage struct {
	ProductID   string   `json:"productId"`
	SKU         string   `json:"sku"`
	ProductName string   `json:"productName"`
	Positions   []string `json:"positions"`
}

func errImageNotFound() *Error {
	return errNotFound("IMAGE_NOT_FOUND", "Imagem não encontrada na empresa ativa.")
}

func errImageUnavailable() *Error {
	return errInvalid("IMAGE_UNAVAILABLE", "Selecione uma imagem ativa da empresa atual.")
}

// imageLinkedSQL diz se a imagem (images.*) tem vínculo com algum produto da
// empresa, em qualquer posição.
const imageLinkedSQL = `(EXISTS (SELECT 1 FROM products p WHERE p.company_id = images.company_id AND p.image_id = images.id)
	OR EXISTS (SELECT 1 FROM product_image_links l JOIN products p ON p.id = l.product_id
		WHERE p.company_id = images.company_id AND l.image_id = images.id))`

// catalogImages projeta as linhas com productCount.
func catalogImages(db *gorm.DB, companyID string, rows []catalogImageRow) ([]CatalogImage, error) {
	out := make([]CatalogImage, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	var counts []struct {
		ImageID string
		Total   int64
	}
	if err := db.Raw(`
		SELECT image_id, count(DISTINCT product_id) AS total FROM (
			SELECT p.image_id, p.id AS product_id FROM products p
			WHERE p.company_id = ? AND p.image_id IN ?
			UNION ALL
			SELECT l.image_id, l.product_id FROM product_image_links l JOIN products p ON p.id = l.product_id
			WHERE p.company_id = ? AND l.image_id IN ?
		) usage GROUP BY image_id`, companyID, ids, companyID, ids,
	).Scan(&counts).Error; err != nil {
		return nil, internal("contar produtos das imagens", err)
	}
	byImage := make(map[string]int64, len(counts))
	for _, c := range counts {
		byImage[c.ImageID] = c.Total
	}
	for i, row := range rows {
		out[i] = row.catalogImage(byImage[row.ID])
	}
	return out, nil
}

// findCatalogImage busca a imagem da empresa ativa.
func findCatalogImage(db *gorm.DB, companyID, id string) (*catalogImageRow, error) {
	var rows []catalogImageRow
	if err := db.Where("company_id = ? AND id = ?", companyID, id).Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar imagem", err)
	}
	if len(rows) == 0 {
		return nil, errImageNotFound()
	}
	return &rows[0], nil
}

// ---------------------------------------------------------------- biblioteca

// listImages busca por nome, arquivo e texto alternativo e filtra por situação
// e vínculo. As imagens novas aparecem primeiro, como no mock.
func (a *API) listImages(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	q := db.Model(&catalogImageRow{}).Where("images.company_id = ?", scope.CompanyID)
	q = whereSearch(q, query(r, "search"), "images.name", "images.file_name", "images.alt_text")
	switch r.URL.Query().Get("status") {
	case "":
	case "active":
		q = q.Where("images.active")
	case "inactive":
		q = q.Where("NOT images.active")
	default:
		q = q.Where("FALSE")
	}
	switch r.URL.Query().Get("usage") {
	case "":
	case "linked":
		q = q.Where(imageLinkedSQL)
	case "unused":
		q = q.Where("NOT " + imageLinkedSQL)
	default:
		q = q.Where("FALSE")
	}
	page, err := listPage[catalogImageRow](q, "images.seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items, err := catalogImages(db, scope.CompanyID, page.Items)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, Page[CatalogImage]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getImage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	row, err := findCatalogImage(db, scope.CompanyID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	items, err := catalogImages(db, scope.CompanyID, []catalogImageRow{*row})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, items[0])
}

type imageInput struct {
	Name    *string `json:"name"`
	AltText *string `json:"altText"`
	Active  *bool   `json:"active"`
}

// valid reproduz o schema do mock: textos aparados, nome com 1 a 120
// caracteres, texto alternativo com até 200 e situação obrigatória.
func (f *imageInput) valid() bool {
	if f.Name == nil || f.AltText == nil || f.Active == nil {
		return false
	}
	*f.Name = strings.TrimSpace(*f.Name)
	*f.AltText = strings.TrimSpace(*f.AltText)
	return catalogText(*f.Name, 1, 120) && catalogText(*f.AltText, 0, 200)
}

// updateImage edita os metadados e arquiva ou reativa a imagem. Os vínculos
// existentes não mudam.
func (a *API) updateImage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	const message = "Revise o nome, o texto alternativo e a situação da imagem."
	var body imageInput
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_IMAGE_FIELDS", message)
	}
	if !body.valid() {
		return errInvalid("INVALID_IMAGE_FIELDS", message)
	}
	db := a.db.WithContext(ctx)
	var rows []catalogImageRow
	if err := db.Raw(`UPDATE images SET name = ?, alt_text = ?, active = ?, updated_at = ?
		WHERE company_id = ? AND id = ? RETURNING *`,
		*body.Name, *body.AltText, *body.Active, a.now().UTC().Truncate(time.Microsecond),
		scope.CompanyID, chi.URLParam(r, "id"),
	).Scan(&rows).Error; err != nil {
		return internal("atualizar imagem", err)
	}
	if len(rows) == 0 {
		return errImageNotFound()
	}
	items, err := catalogImages(db, scope.CompanyID, rows)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, items[0])
}

// getImageContent serve o binário original da imagem da empresa ativa. O mock
// entrega o original também na variante thumbnail; as miniaturas ficam para o
// serviço de produção.
func (a *API) getImageContent(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	row, err := findCatalogImage(a.db.WithContext(ctx), scope.CompanyID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	file, err := a.files.Open(ctx, row.StorageKey)
	if err != nil {
		return internal("abrir arquivo da imagem", err)
	}
	defer file.Close()

	header := w.Header()
	header.Set("Content-Type", row.MimeType)
	header.Set("Cache-Control", "private, no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	if stat, ok := file.(interface{ Stat() (fs.FileInfo, error) }); ok {
		if info, err := stat.Stat(); err == nil {
			header.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		}
	}
	w.WriteHeader(http.StatusOK)
	// Depois do cabeçalho não há como responder erro: a falha (em geral o
	// cliente que desistiu) só vai para o log.
	if _, err := io.Copy(w, file); err != nil {
		zerolog.Ctx(ctx).Debug().Err(err).Str("image_id", row.ID).Msg("envio do arquivo da imagem interrompido")
	}
	return nil
}

// ---------------------------------------------------------------- envio

// imageUpload é o que interessa do formulário multipart. name e altText ficam
// nil quando faltam ou chegam como arquivo, como form.get() devolvendo algo que
// não é texto no mock. sku e position só valem no envio com vínculo
// (POST /images/by-sku); o envio simples os ignora, como o mock.
type imageUpload struct {
	fileName string
	content  []byte
	name     *string
	altText  *string
	sku      *string
	position *string
}

// imageUploadFields são os campos lidos do multipart; os demais são descartados.
var imageUploadFields = map[string]bool{"file": true, "name": true, "altText": true, "sku": true, "position": true}

// readImageUpload lê o multipart em streaming. A ordem dos erros é a do mock:
// sem arquivo ou com extensão não suportada (415), arquivo acima do limite
// (413); os campos e a assinatura dos bytes são conferidos depois, por quem
// chama. Como no FormData, vale a primeira ocorrência de cada campo.
func readImageUpload(r *http.Request, limit int64) (*imageUpload, error) {
	unsupported := Fail(http.StatusUnsupportedMediaType, "UNSUPPORTED_IMAGE", "Selecione um arquivo PNG, JPEG ou WebP.")
	tooLarge := Fail(http.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "O arquivo de imagem deve ter até 5 MB.")
	failure := func(err error) error {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			return tooLarge.WithCause(err)
		}
		return unsupported.WithCause(err)
	}

	reader, err := r.MultipartReader()
	if err != nil {
		return nil, unsupported.WithCause(err)
	}
	upload := &imageUpload{}
	seen := map[string]bool{}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, failure(err)
		}
		field := part.FormName()
		if seen[field] || !imageUploadFields[field] {
			continue // NextPart descarta o restante da parte
		}
		seen[field] = true

		if field == "file" {
			name := part.FileName()
			if name == "" || imageTypeFromName(name) == "" {
				return nil, unsupported
			}
			content, err := io.ReadAll(io.LimitReader(part, limit+1))
			if err != nil {
				return nil, failure(err)
			}
			if int64(len(content)) > limit {
				return nil, tooLarge
			}
			upload.fileName, upload.content = strings.ToValidUTF8(name, "\uFFFD"), content
			continue
		}
		value, err := readTextPart(part)
		if err != nil {
			return nil, failure(err)
		}
		switch field {
		case "name":
			upload.name = value
		case "altText":
			upload.altText = value
		case "sku":
			upload.sku = value
		default:
			upload.position = value
		}
	}
	if !seen["file"] {
		return nil, unsupported
	}
	return upload, nil
}

// readTextPart lê um campo de texto do formulário. Um campo enviado como arquivo
// não é texto (nil).
func readTextPart(part *multipart.Part) (*string, error) {
	data, err := io.ReadAll(part)
	if err != nil {
		return nil, err
	}
	if part.FileName() != "" {
		return nil, nil
	}
	value := strings.ToValidUTF8(string(data), "\uFFFD")
	return &value, nil
}

// fields confere nome e texto alternativo como o schema do mock. O nome do
// arquivo também precisa caber na coluna (255 caracteres), limite que o mock
// não tem.
func (u *imageUpload) fields() (name, altText string, ok bool) {
	if u.name == nil || u.altText == nil {
		return "", "", false
	}
	name, altText = strings.TrimSpace(*u.name), strings.TrimSpace(*u.altText)
	ok = catalogText(name, 1, 120) && catalogText(altText, 0, 200) &&
		!strings.ContainsRune(u.fileName, 0) && utf8.RuneCountInString(u.fileName) <= 255
	return name, altText, ok
}

// uploadImage recebe file, name e altText em multipart. O tipo precisa bater
// pela extensão e pela assinatura dos bytes. O arquivo é gravado antes do
// registro; se o banco falhar, o arquivo é apagado.
func (a *API) uploadImage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	upload, err := readImageUpload(r, a.imageFileLimit())
	if err != nil {
		return err
	}
	name, altText, ok := upload.fields()
	if !ok {
		return errInvalid("INVALID_IMAGE_FIELDS", "Revise o nome e o texto alternativo da imagem.")
	}
	mimeType := detectImageType(upload.content)
	if mimeType == "" || mimeType != imageTypeFromName(upload.fileName) {
		return Fail(http.StatusUnsupportedMediaType, "INVALID_IMAGE_CONTENT",
			"O conteúdo da imagem não corresponde ao formato declarado no arquivo.")
	}

	now := a.now().UTC().Truncate(time.Microsecond)
	sum := sha256.Sum256(upload.content)
	row := catalogImageRow{
		ID: newID(), CompanyID: scope.CompanyID, Name: name, AltText: altText, Active: true,
		FileName: upload.fileName, MimeType: mimeType, Size: int64(len(upload.content)),
		Checksum: hex.EncodeToString(sum[:]), CreatedAt: now, UpdatedAt: now,
	}
	row.StorageKey = "images/" + scope.CompanyID + "/" + row.ID
	if _, err := a.files.Put(ctx, row.StorageKey, bytes.NewReader(upload.content)); err != nil {
		return internal("gravar arquivo da imagem", err)
	}
	if err := a.db.WithContext(ctx).Create(&row).Error; err != nil {
		if removeErr := a.files.Delete(context.WithoutCancel(ctx), row.StorageKey); removeErr != nil {
			zerolog.Ctx(ctx).Warn().Err(removeErr).Str("storage_key", row.StorageKey).
				Msg("arquivo de imagem sem registro não pôde ser apagado")
		}
		return internal("registrar imagem", err)
	}
	return writeJSON(w, r, http.StatusCreated, row.catalogImage(0))
}

// ProductImageUpload é a resposta de POST /images/by-sku: a imagem criada, o
// produto em que ela entrou, a posição e se a posição já tinha outra imagem.
type ProductImageUpload struct {
	Image    CatalogImage       `json:"image"`
	Product  ProductImageTarget `json:"product"`
	Position string             `json:"position"`
	Replaced bool               `json:"replaced"`
}

// ProductImageTarget identifica o produto que recebeu a imagem.
type ProductImageTarget struct {
	ID   string `json:"id"`
	SKU  string `json:"sku" gorm:"column:sku"`
	Name string `json:"name"`
}

// findProductByIdentifier acha o produto pelo SKU (comparado como sku_key) ou,
// se nenhum SKU bater, pelo GTIN exato. Os dois são únicos na empresa, e o SKU
// tem precedência, então o resultado é um só.
func findProductByIdentifier(db *gorm.DB, companyID, identifier string) (*ProductImageTarget, error) {
	var rows []ProductImageTarget
	if err := db.Raw("SELECT id, sku, name FROM products WHERE company_id = ? AND sku_key = ?",
		companyID, normalize(identifier)).Scan(&rows).Error; err != nil {
		return nil, internal("buscar produto pelo SKU", err)
	}
	if len(rows) == 0 {
		if err := db.Raw("SELECT id, sku, name FROM products WHERE company_id = ? AND ean = ?",
			companyID, identifier).Scan(&rows).Error; err != nil {
			return nil, internal("buscar produto pelo GTIN", err)
		}
	}
	if len(rows) == 0 {
		return nil, errNotFound("PRODUCT_NOT_FOUND", "Nenhum produto com o SKU ou GTIN "+identifier+" na empresa.")
	}
	return &rows[0], nil
}

// uploadProductImage envia a imagem e a vincula ao produto cujo SKU (ou GTIN) é
// o campo sku, na posição do campo position (padrão: frontal). É o envio em lote
// da biblioteca, em que o nome de cada arquivo é o SKU. Sem produto, nada é
// gravado; com produto, imagem e vínculo entram na mesma transação, e uma
// imagem que já ocupava a posição é substituída (continua na biblioteca).
func (a *API) uploadProductImage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	upload, err := readImageUpload(r, a.imageFileLimit())
	if err != nil {
		return err
	}
	name, altText, ok := upload.fields()
	if !ok {
		return errInvalid("INVALID_IMAGE_FIELDS", "Revise o nome e o texto alternativo da imagem.")
	}
	identifier, position := "", "front"
	if upload.sku != nil {
		identifier = jsTrim(*upload.sku)
	}
	if upload.position != nil {
		position = *upload.position
	}
	if identifier == "" || textLength(identifier) > 40 || !contains(imagePositions, position) {
		return errInvalid("INVALID_IMAGE_LINK", "Informe o SKU do produto e uma posição válida.")
	}
	mimeType := detectImageType(upload.content)
	if mimeType == "" || mimeType != imageTypeFromName(upload.fileName) {
		return Fail(http.StatusUnsupportedMediaType, "INVALID_IMAGE_CONTENT",
			"O conteúdo da imagem não corresponde ao formato declarado no arquivo.")
	}
	target, err := findProductByIdentifier(a.db.WithContext(ctx), scope.CompanyID, identifier)
	if err != nil {
		return err
	}

	now := a.now().UTC().Truncate(time.Microsecond)
	sum := sha256.Sum256(upload.content)
	row := catalogImageRow{
		ID: newID(), CompanyID: scope.CompanyID, Name: name, AltText: altText, Active: true,
		FileName: upload.fileName, MimeType: mimeType, Size: int64(len(upload.content)),
		Checksum: hex.EncodeToString(sum[:]), CreatedAt: now, UpdatedAt: now,
	}
	row.StorageKey = "images/" + scope.CompanyID + "/" + row.ID
	if _, err := a.files.Put(ctx, row.StorageKey, bytes.NewReader(upload.content)); err != nil {
		return internal("gravar arquivo da imagem", err)
	}
	replaced := false
	err = a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		product, err := findImageProduct(tx, scope.CompanyID, target.ID, true)
		if err != nil {
			return err
		}
		ids, err := productImageIDs(tx, product)
		if err != nil {
			return err
		}
		_, replaced = ids[position]
		if err := tx.Create(&row).Error; err != nil {
			return internal("registrar imagem", err)
		}
		return a.replaceProductImage(tx, scope.CompanyID, product.ID, position, &row.ID)
	})
	if err != nil {
		if removeErr := a.files.Delete(context.WithoutCancel(ctx), row.StorageKey); removeErr != nil {
			zerolog.Ctx(ctx).Warn().Err(removeErr).Str("storage_key", row.StorageKey).
				Msg("arquivo de imagem sem registro não pôde ser apagado")
		}
		return err
	}
	return writeJSON(w, r, http.StatusCreated, ProductImageUpload{
		Image: row.catalogImage(1), Product: *target, Position: position, Replaced: replaced,
	})
}

// ---------------------------------------------------------------- vínculos com produtos

// imageUsages é o imageUsages do mock: os produtos que usam a imagem, cada um
// com as posições (a frontal primeiro, as demais na ordem em que foram
// vinculadas), ordenados pelo SKU.
func imageUsages(db *gorm.DB, companyID, imageID string) ([]ImageUsage, error) {
	var rows []struct {
		ProductID   string
		SKU         string `gorm:"column:sku"`
		ProductName string
		Position    string
	}
	if err := db.Raw(`
		SELECT product_id, sku, product_name, position FROM (
			SELECT p.id AS product_id, p.sku, p.name AS product_name, 'front' AS position, 0 AS ord
			FROM products p WHERE p.company_id = ? AND p.image_id = ?
			UNION ALL
			SELECT p.id, p.sku, p.name, l.position, l.seq
			FROM product_image_links l JOIN products p ON p.id = l.product_id
			WHERE p.company_id = ? AND l.image_id = ?
		) usage ORDER BY ord`, companyID, imageID, companyID, imageID,
	).Scan(&rows).Error; err != nil {
		return nil, internal("listar produtos da imagem", err)
	}
	usages := make([]ImageUsage, 0, len(rows))
	index := make(map[string]int, len(rows))
	for _, row := range rows {
		if i, ok := index[row.ProductID]; ok {
			usages[i].Positions = append(usages[i].Positions, row.Position)
			continue
		}
		index[row.ProductID] = len(usages)
		usages = append(usages, ImageUsage{
			ProductID: row.ProductID, SKU: row.SKU, ProductName: row.ProductName, Positions: []string{row.Position},
		})
	}
	catalogSort(usages, func(u ImageUsage) string { return u.SKU })
	return usages, nil
}

// listImageUsages lista os produtos que usam a imagem, com busca por SKU e nome.
func (a *API) listImageUsages(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	id := chi.URLParam(r, "id")
	if _, err := findCatalogImage(db, scope.CompanyID, id); err != nil {
		return err
	}
	usages, err := imageUsages(db, scope.CompanyID, id)
	if err != nil {
		return err
	}
	search := query(r, "search")
	matched := make([]ImageUsage, 0, len(usages))
	for _, usage := range usages {
		if matchesSearch(search, usage.SKU, usage.ProductName) {
			matched = append(matched, usage)
		}
	}
	return writeJSON(w, r, http.StatusOK, paginate(matched, pageParams(r)))
}

type imageProduct struct {
	ID      string
	ImageID *string
}

// findImageProduct busca o produto da empresa (id e imagem frontal). lock trava
// a linha até o fim da transação, serializando as trocas de imagem do produto.
func findImageProduct(db *gorm.DB, companyID, id string, lock bool) (*imageProduct, error) {
	sql := "SELECT id, image_id FROM products WHERE company_id = ? AND id = ?"
	if lock {
		sql += " FOR UPDATE"
	}
	var rows []imageProduct
	if err := db.Raw(sql, companyID, id).Scan(&rows).Error; err != nil {
		return nil, internal("buscar produto", err)
	}
	if len(rows) == 0 {
		return nil, errNotFound("PRODUCT_NOT_FOUND", "Produto não encontrado.")
	}
	return &rows[0], nil
}

// productImageIDs é o productImageIds do mock: posição → imagem.
func productImageIDs(db *gorm.DB, product *imageProduct) (map[string]string, error) {
	ids := map[string]string{}
	if product.ImageID != nil {
		ids["front"] = *product.ImageID
	}
	var links []struct {
		Position string
		ImageID  string
	}
	if err := db.Raw("SELECT position, image_id FROM product_image_links WHERE product_id = ?", product.ID).
		Scan(&links).Error; err != nil {
		return nil, internal("buscar imagens do produto", err)
	}
	for _, link := range links {
		ids[link.Position] = link.ImageID
	}
	return ids, nil
}

// productImageAssets é o productImageAssets do mock: as posições com imagem da
// empresa, na ordem do contrato, inclusive imagens arquivadas.
func productImageAssets(db *gorm.DB, companyID string, product *imageProduct) ([]ProductImage, error) {
	ids, err := productImageIDs(db, product)
	if err != nil {
		return nil, err
	}
	out := []ProductImage{}
	if len(ids) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !contains(unique, id) {
			unique = append(unique, id)
		}
	}
	var rows []catalogImageRow
	if err := db.Where("company_id = ? AND id IN ?", companyID, unique).Find(&rows).Error; err != nil {
		return nil, internal("buscar imagens do produto", err)
	}
	images, err := catalogImages(db, companyID, rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]CatalogImage, len(images))
	for _, image := range images {
		byID[image.ID] = image
	}
	for _, position := range imagePositions {
		if image, ok := byID[ids[position]]; ok {
			out = append(out, ProductImage{Position: position, Image: image})
		}
	}
	return out, nil
}

func (a *API) listProductImages(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	product, err := findImageProduct(db, scope.CompanyID, chi.URLParam(r, "id"), false)
	if err != nil {
		return err
	}
	assets, err := productImageAssets(db, scope.CompanyID, product)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, assets)
}

type imageLinkInput struct {
	// imageId é obrigatório: texto não vazio vincula, null remove o vínculo.
	ImageID Optional[*string] `json:"imageId"`
}

// linkProductImage vincula, substitui ou remove a imagem de uma posição. Repetir
// o vínculo atual não muda nada (nem exige imagem ativa); um vínculo novo exige
// imagem ativa da empresa.
func (a *API) linkProductImage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	invalid := errInvalid("INVALID_IMAGE_LINK", "Selecione uma posição e uma imagem válidas.")
	var body imageLinkInput
	if err := decode(r, &body); err != nil {
		return invalidBody(err, invalid.Code, invalid.Message)
	}
	position := chi.URLParam(r, "position")
	imageID := body.ImageID.Value
	if !body.ImageID.Set || (imageID != nil && *imageID == "") || !contains(imagePositions, position) {
		return invalid
	}

	var assets []ProductImage
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		product, err := findImageProduct(tx, scope.CompanyID, chi.URLParam(r, "id"), true)
		if err != nil {
			return err
		}
		ids, err := productImageIDs(tx, product)
		if err != nil {
			return err
		}
		current, linked := ids[position]
		unchanged := (imageID == nil && !linked) || (imageID != nil && linked && *imageID == current)
		if !unchanged {
			if err := a.replaceProductImage(tx, scope.CompanyID, product.ID, position, imageID); err != nil {
				return err
			}
			if position == "front" {
				product.ImageID = imageID
			}
		}
		assets, err = productImageAssets(tx, scope.CompanyID, product)
		return err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, assets)
}

// replaceProductImage grava a imagem da posição (nil remove). A imagem nova
// precisa ser ativa e da empresa; FOR SHARE impede que ela seja arquivada antes
// do fim da transação.
func (a *API) replaceProductImage(tx *gorm.DB, companyID, productID, position string, imageID *string) error {
	if imageID != nil {
		var found []string
		if err := tx.Raw("SELECT id FROM images WHERE company_id = ? AND id = ? AND active FOR SHARE", companyID, *imageID).
			Scan(&found).Error; err != nil {
			return internal("conferir imagem", err)
		}
		if len(found) == 0 {
			return errImageUnavailable()
		}
	}
	now := a.now().UTC().Truncate(time.Microsecond)
	if position == "front" {
		if err := tx.Exec("UPDATE products SET image_id = ?, updated_at = ? WHERE id = ?", imageID, now, productID).Error; err != nil {
			return internal("vincular imagem frontal", err)
		}
		return nil
	}
	// Substituir recria o vínculo, que passa para o fim da ordem (seq), como o
	// filter + push do mock.
	if err := tx.Exec("DELETE FROM product_image_links WHERE product_id = ? AND position = ?", productID, position).Error; err != nil {
		return internal("remover vínculo de imagem", err)
	}
	if imageID != nil {
		if err := tx.Exec("INSERT INTO product_image_links (product_id, position, image_id) VALUES (?, ?, ?)",
			productID, position, *imageID).Error; err != nil {
			return internal("vincular imagem", err)
		}
	}
	if err := tx.Exec("UPDATE products SET updated_at = ? WHERE id = ?", now, productID).Error; err != nil {
		return internal("atualizar produto", err)
	}
	return nil
}
