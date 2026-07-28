package entity

import (
	"time"

	"github.com/google/uuid"
)

// Session e uma sessao opaca em banco. O banco guarda apenas o sha256 do token;
// o valor em claro existe somente no cookie do cliente.
type Session struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	TokenHash string    `gorm:"column:token_hash"`

	// ExpiresAt e deslizante: renovado a cada uso.
	ExpiresAt time.Time `gorm:"column:expires_at"`
	// AbsoluteExpiresAt e o teto duro da sessao. Nunca e renovado — e o que
	// garante que uma sessao roubada nao vive para sempre por uso continuo.
	AbsoluteExpiresAt time.Time `gorm:"column:absolute_expires_at"`

	LastUsedAt *time.Time `gorm:"column:last_used_at"`
	IP         *string    `gorm:"column:ip"`
	UserAgent  *string    `gorm:"column:user_agent"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (Session) TableName() string { return "sessions" }

// IsValidAt diz se a sessao ainda vale no instante now.
func (s Session) IsValidAt(now time.Time) bool {
	return now.Before(s.ExpiresAt) && now.Before(s.AbsoluteExpiresAt)
}

// slidingWriteThreshold: o expires_at e renovado a cada uso, mas o UPDATE so vai
// ao banco se passou mais que isto do last_used_at. Sem essa folga, toda
// requisicao autenticada viraria uma escrita.
const slidingWriteThreshold = 5 * time.Minute

// NeedsSlidingWrite diz se vale gravar a renovacao do expires_at agora.
func (s Session) NeedsSlidingWrite(now time.Time) bool {
	if s.LastUsedAt == nil {
		return true
	}
	return now.Sub(*s.LastUsedAt) > slidingWriteThreshold
}

// SlideTo calcula o novo expires_at, limitado pelo teto absoluto.
func (s Session) SlideTo(now time.Time, ttl time.Duration) time.Time {
	next := now.Add(ttl)
	if next.After(s.AbsoluteExpiresAt) {
		return s.AbsoluteExpiresAt
	}
	return next
}
