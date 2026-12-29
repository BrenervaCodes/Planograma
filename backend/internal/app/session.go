package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/platform"
)

// SessionCookieName é o cookie opaco da sessão. HttpOnly e SameSite=Strict: em
// desenvolvimento o Vite repassa /api para a API, então tudo é mesma origem.
const SessionCookieName = "session"

// slidingWriteThreshold evita uma escrita por requisição: o expires_at só
// desliza quando o último uso registrado tem mais de 5 minutos.
const slidingWriteThreshold = 5 * time.Minute

type sessionRow struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	ExpiresAt         time.Time
	AbsoluteExpiresAt time.Time
	LastUsedAt        *time.Time
	ActiveCompanyID   *string
	Name              string
	Email             string
	Status            string
	DeletedAt         *time.Time
}

// loadSession resolve o cookie em um Principal. Devolve errUnauthenticated
// quando não há sessão válida, limpando o cookie que não vale mais.
func (a *API) loadSession(w http.ResponseWriter, r *http.Request) (Principal, error) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return Principal{}, errUnauthenticated()
	}
	ctx := r.Context()
	var row sessionRow
	err = a.db.WithContext(ctx).Raw(`
		SELECT s.id, s.user_id, s.expires_at, s.absolute_expires_at, s.last_used_at,
		       s.active_company_id, u.name, u.email, u.status, u.deleted_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?`, crypto.HashToken(cookie.Value)).Scan(&row).Error
	if err != nil {
		return Principal{}, internal("buscar sessão", err)
	}
	if row.ID == uuid.Nil {
		a.clearSessionCookie(w)
		return Principal{}, errUnauthenticated()
	}

	now := a.now()
	valid := now.Before(row.ExpiresAt) && now.Before(row.AbsoluteExpiresAt)
	if !valid || row.Status != "active" || row.DeletedAt != nil {
		if !valid {
			a.db.WithContext(ctx).Exec("DELETE FROM sessions WHERE id = ?", row.ID)
		}
		a.clearSessionCookie(w)
		return Principal{}, errUnauthenticated()
	}

	if row.LastUsedAt == nil || now.Sub(*row.LastUsedAt) > slidingWriteThreshold {
		next := now.Add(a.opts.SessionTTL)
		if next.After(row.AbsoluteExpiresAt) {
			next = row.AbsoluteExpiresAt
		}
		if err := a.db.WithContext(ctx).Exec(
			"UPDATE sessions SET expires_at = ?, last_used_at = ? WHERE id = ?", next, now, row.ID,
		).Error; err == nil {
			a.setSessionCookie(w, cookie.Value, next)
		}
	}

	return Principal{
		UserID:          row.UserID,
		Name:            row.Name,
		Email:           row.Email,
		SessionID:       row.ID,
		ActiveCompanyID: row.ActiveCompanyID,
	}, nil
}

// requireSession é o middleware das rotas que exigem sessão.
func (a *API) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, err := a.loadSession(w, r)
		if err != nil {
			platform.WriteError(w, r, err)
			return
		}
		ctx := withPrincipal(r.Context(), principal)
		ctx = platform.WithUserID(ctx, principal.UserID.String())
		ctx = platform.WithSessionID(ctx, principal.SessionID.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireCompany confere o cabeçalho X-Company-Id contra a empresa ativa da
// sessão e as permissões da rota, como company() nos mocks: empresa diferente da
// ativa, empresa sem vínculo ou permissão ausente respondem 403.
func (a *API) requireCompany(perms []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := principalFrom(r.Context())
			if !ok {
				platform.WriteError(w, r, errUnauthenticated())
				return
			}
			companyID := r.Header.Get("X-Company-Id")
			if companyID == "" || principal.ActiveCompanyID == nil || *principal.ActiveCompanyID != companyID {
				platform.WriteError(w, r, errForbidden())
				return
			}
			membership, err := a.membership(r.Context(), principal.UserID, companyID)
			if err != nil {
				if errors.Is(err, errNoRows) {
					err = errForbidden()
				}
				platform.WriteError(w, r, err)
				return
			}
			scope := &Scope{
				Principal:   principal,
				CompanyID:   companyID,
				Role:        membership.Role,
				Permissions: membership.Permissions.V,
				StoreIDs:    r.URL.Query()["storeId"],
			}
			if !scope.Can(perms...) {
				platform.WriteError(w, r, errForbidden())
				return
			}
			next.ServeHTTP(w, r.WithContext(withScope(r.Context(), scope)))
		})
	}
}

type membershipRow struct {
	CompanyID   string
	Name        string
	Initials    string
	Role        string
	Permissions JSON[[]string]
	Position    int
}

func (a *API) membership(ctx context.Context, userID uuid.UUID, companyID string) (membershipRow, error) {
	var rows []membershipRow
	err := a.db.WithContext(ctx).Raw(`
		SELECT m.company_id, c.name, c.initials, m.role, m.permissions, m.position
		FROM memberships m JOIN companies c ON c.id = m.company_id
		WHERE m.user_id = ? AND m.company_id = ?`, userID, companyID).Scan(&rows).Error
	if err != nil {
		return membershipRow{}, internal("buscar vínculo", err)
	}
	if len(rows) == 0 {
		return membershipRow{}, errNoRows
	}
	return rows[0], nil
}

func (a *API) memberships(ctx context.Context, userID uuid.UUID) ([]membershipRow, error) {
	var rows []membershipRow
	err := a.db.WithContext(ctx).Raw(`
		SELECT m.company_id, c.name, c.initials, m.role, m.permissions, m.position
		FROM memberships m JOIN companies c ON c.id = m.company_id
		WHERE m.user_id = ? ORDER BY m.position, c.name`, userID).Scan(&rows).Error
	if err != nil {
		return nil, internal("listar vínculos", err)
	}
	return rows, nil
}

func (a *API) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	maxAge := int(expiresAt.Sub(a.now()).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure vem de COOKIE_SECURE
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   a.opts.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (a *API) clearSessionCookie(w http.ResponseWriter) {
	clearCookie(w, SessionCookieName, a.opts.CookieSecure)
}

func clearCookie(w http.ResponseWriter, name string, secure bool) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure vem de COOKIE_SECURE
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}
