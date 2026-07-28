package entity

import (
	"time"

	"github.com/google/uuid"
)

// AllowedUploadTypes e a whitelist de content-type aceito no upload.
//
// A deteccao e por **magic bytes**, nunca pelo header enviado nem pela extensao:
// as duas coisas o cliente escolhe. Um `.png` com conteudo de executavel e
// exatamente o caso que a whitelist por conteudo pega.
var AllowedUploadTypes = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/webp": "webp",
}

// File e o metadado de um arquivo enviado. O conteudo mora no storage.
type File struct {
	ID uuid.UUID `gorm:"column:id;primaryKey" json:"id"`

	// StorageKey e gerada pelo servidor: {yyyy}/{mm}/{uuid}.{ext}. Nunca vai para a
	// resposta — expor o caminho interno so ajuda quem esta sondando.
	StorageKey string `gorm:"column:storage_key" json:"-"`

	OriginalName string `gorm:"column:original_name" json:"original_name"`
	ContentType  string `gorm:"column:content_type"  json:"content_type"`
	SizeBytes    int64  `gorm:"column:size_bytes"    json:"size_bytes"`
	Checksum     string `gorm:"column:checksum"      json:"checksum"`

	OwnerUserID *uuid.UUID `gorm:"column:owner_user_id" json:"-"`

	CreatedAt time.Time  `gorm:"column:created_at" json:"created_date"`
	DeletedAt *time.Time `gorm:"column:deleted_at" json:"-"`
}

func (File) TableName() string { return "files" }

// CanBeDeletedBy diz se o ator pode apagar este arquivo: o dono ou um admin.
//
// Arquivo sem dono (owner apagado, `ON DELETE SET NULL`) so o admin remove.
func (f File) CanBeDeletedBy(userID uuid.UUID, isAdmin bool) bool {
	if isAdmin {
		return true
	}
	return f.OwnerUserID != nil && *f.OwnerUserID == userID
}
