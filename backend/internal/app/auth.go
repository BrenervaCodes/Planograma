package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // TOTP (RFC 6238) usa HMAC-SHA1 por definição
	"encoding/base32"
	"encoding/binary"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/platform"
)

const (
	PasswordMinLen = 12
	PasswordMaxLen = 128

	mfaCookieName   = "mfa_challenge"
	mfaChallengeTTL = 10 * time.Minute
	mfaMaxAttempts  = 5
	resetTokenTTL   = time.Hour
	verifyTokenTTL  = 72 * time.Hour
)

func (a *API) authRoutes() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/api/auth/session", Access: AccessPublic, Handle: a.getSession},
		{Method: http.MethodPost, Pattern: "/api/auth/login", Access: AccessPublic, AuthLimit: true, Handle: a.login},
		{Method: http.MethodPost, Pattern: "/api/auth/logout", Access: AccessSession, Handle: a.logout},
		{Method: http.MethodPost, Pattern: "/api/auth/company", Access: AccessSession, Handle: a.switchCompany},
		{Method: http.MethodPost, Pattern: "/api/auth/{action}", Access: AccessPublic, AuthLimit: true, Handle: a.authAction},
	}
}

// authExempt são as rotas de autenticação que mudam estado sem permissão de
// empresa: a credencial ou o desafio vêm no corpo, ou a ação é sobre a própria
// sessão.
var authExempt = map[string]bool{
	"POST /api/auth/login":    true,
	"POST /api/auth/logout":   true,
	"POST /api/auth/company":  true,
	"POST /api/auth/{action}": true,
}

type sessionUser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type sessionMembership struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Initials    string   `json:"initials"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// SessionPayload é o tipo Session do contrato.
type SessionPayload struct {
	User            sessionUser         `json:"user"`
	Companies       []sessionMembership `json:"companies"`
	ActiveCompanyID *string             `json:"activeCompanyId"`
}

func (a *API) sessionPayload(ctx context.Context, p Principal) (SessionPayload, error) {
	rows, err := a.memberships(ctx, p.UserID)
	if err != nil {
		return SessionPayload{}, err
	}
	payload := SessionPayload{
		User:      sessionUser{ID: p.UserID.String(), Name: p.Name, Email: p.Email},
		Companies: make([]sessionMembership, 0, len(rows)),
	}
	for _, row := range rows {
		permissions := row.Permissions.V
		if permissions == nil {
			permissions = []string{}
		}
		payload.Companies = append(payload.Companies, sessionMembership{
			ID: row.CompanyID, Name: row.Name, Initials: row.Initials, Role: row.Role, Permissions: permissions,
		})
		if p.ActiveCompanyID != nil && *p.ActiveCompanyID == row.CompanyID {
			id := row.CompanyID
			payload.ActiveCompanyID = &id
		}
	}
	return payload, nil
}

func (a *API) getSession(w http.ResponseWriter, r *http.Request) error {
	principal, err := a.loadSession(w, r)
	if err != nil {
		return err
	}
	payload, err := a.sessionPayload(r.Context(), principal)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, payload)
}

type userRow struct {
	ID              uuid.UUID
	Name            string
	Email           string
	PasswordHash    string
	Status          string
	EmailVerifiedAt *time.Time
	MfaSecret       *string
}

func (a *API) findUserByEmail(ctx context.Context, email string) (userRow, error) {
	var rows []userRow
	err := a.db.WithContext(ctx).Raw(`
		SELECT id, name, email, password_hash, status, email_verified_at, mfa_secret
		FROM users WHERE email = ? AND deleted_at IS NULL`, strings.TrimSpace(email)).Scan(&rows).Error
	if err != nil {
		return userRow{}, internal("buscar usuário", err)
	}
	if len(rows) == 0 {
		return userRow{}, errNoRows
	}
	return rows[0], nil
}

func errInvalidCredentials() *Error {
	return Fail(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Confira seu e-mail e sua senha.")
}

func (a *API) login(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_CREDENTIALS", "Confira seu e-mail e sua senha.")
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if _, err := mail.ParseAddress(email); err != nil || body.Password == "" {
		return errInvalidCredentials()
	}
	if a.limiter != nil && !a.limiter.Allow("login:"+email) {
		return Fail(http.StatusTooManyRequests, "RATE_LIMITED", "Muitas tentativas. Aguarde alguns instantes e tente novamente.")
	}

	ctx := r.Context()
	user, err := a.findUserByEmail(ctx, email)
	if errors.Is(err, errNoRows) {
		// Mesmo custo de uma senha errada: o tempo de resposta não revela se o
		// e-mail existe.
		a.hasher.VerifyDummy(body.Password)
		return errInvalidCredentials()
	}
	if err != nil {
		return err
	}
	ok, needsRehash, err := a.hasher.Verify(body.Password, user.PasswordHash)
	if err != nil {
		return internal("verificar senha", err)
	}
	if !ok || user.Status == "disabled" {
		return errInvalidCredentials()
	}
	if needsRehash {
		if fresh, err := a.hasher.Hash(body.Password); err == nil {
			a.db.WithContext(ctx).Exec("UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?", fresh, a.now(), user.ID)
		}
	}

	// Os desafios só aparecem depois da senha correta: sem ela, a resposta é a
	// mesma de qualquer credencial inválida.
	if user.Status == "locked" {
		return Fail(http.StatusLocked, "ACCOUNT_LOCKED", "A conta está bloqueada. Procure o administrador da empresa.")
	}
	if user.EmailVerifiedAt == nil {
		if token, err := a.createChallenge(ctx, user.ID, "verify-email", verifyTokenTTL); err == nil {
			a.revealToken("verify-email", user.Email, token)
		}
		return Fail(http.StatusForbidden, "EMAIL_VERIFICATION_REQUIRED", "Confirme seu e-mail para continuar.")
	}
	if user.MfaSecret != nil && *user.MfaSecret != "" {
		token, err := a.createChallenge(ctx, user.ID, "mfa", mfaChallengeTTL)
		if err != nil {
			return err
		}
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure vem de COOKIE_SECURE
			Name: mfaCookieName, Value: token, Path: "/api/auth", MaxAge: int(mfaChallengeTTL.Seconds()),
			HttpOnly: true, Secure: a.opts.CookieSecure, SameSite: http.SameSiteStrictMode,
		})
		return Fail(http.StatusForbidden, "MFA_REQUIRED", "Confirme o código de segurança.")
	}

	payload, err := a.startSession(w, r, user)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, payload)
}

// startSession cria a sessão, grava o cookie e devolve o payload. A empresa
// ativa inicial é o primeiro vínculo (por posição).
func (a *API) startSession(w http.ResponseWriter, r *http.Request, user userRow) (SessionPayload, error) {
	ctx := r.Context()
	rows, err := a.memberships(ctx, user.ID)
	if err != nil {
		return SessionPayload{}, err
	}
	var active *string
	if len(rows) > 0 {
		id := rows[0].CompanyID
		active = &id
	}
	token, err := crypto.NewSessionToken()
	if err != nil {
		return SessionPayload{}, internal("gerar token de sessão", err)
	}
	now := a.now()
	id := uuid.New()
	expires := now.Add(a.opts.SessionTTL)
	userAgent := r.UserAgent()
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	err = a.db.WithContext(ctx).Exec(`
		INSERT INTO sessions (id, user_id, token_hash, expires_at, absolute_expires_at, last_used_at,
		                      ip, user_agent, created_at, active_company_id)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, '')::inet, NULLIF(?, ''), ?, ?)`,
		id, user.ID, crypto.HashToken(token), expires, now.Add(a.opts.SessionAbsoluteTTL), now,
		platform.ClientIP(ctx), userAgent, now, active).Error
	if err != nil {
		return SessionPayload{}, internal("criar sessão", err)
	}
	a.db.WithContext(ctx).Exec("UPDATE users SET last_login_at = ? WHERE id = ?", now, user.ID)
	a.setSessionCookie(w, token, expires)
	return a.sessionPayload(ctx, Principal{
		UserID: user.ID, Name: user.Name, Email: user.Email, SessionID: id, ActiveCompanyID: active,
	})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) error {
	principal, _ := principalFrom(r.Context())
	if err := a.db.WithContext(r.Context()).Exec("DELETE FROM sessions WHERE id = ?", principal.SessionID).Error; err != nil {
		return internal("encerrar sessão", err)
	}
	a.clearSessionCookie(w)
	return noContent(w)
}

func (a *API) switchCompany(w http.ResponseWriter, r *http.Request) error {
	principal, _ := principalFrom(r.Context())
	var body struct {
		CompanyID string `json:"companyId"`
	}
	if err := decode(r, &body); err != nil || body.CompanyID == "" {
		return errForbidden()
	}
	ctx := r.Context()
	if _, err := a.membership(ctx, principal.UserID, body.CompanyID); err != nil {
		if errors.Is(err, errNoRows) {
			return errForbidden()
		}
		return err
	}
	if err := a.db.WithContext(ctx).Exec(
		"UPDATE sessions SET active_company_id = ? WHERE id = ?", body.CompanyID, principal.SessionID,
	).Error; err != nil {
		return internal("trocar empresa", err)
	}
	principal.ActiveCompanyID = &body.CompanyID
	payload, err := a.sessionPayload(ctx, principal)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, payload)
}

func errInvalidChallenge() *Error {
	return errInvalid("INVALID_CHALLENGE", "O código ou link é inválido ou expirou.")
}

const stepDoneMessage = "Etapa concluída. Volte ao login para continuar."

// authAction atende os desafios: forgot-password, reset-password,
// verify-email, first-access, accept-invite e mfa.
func (a *API) authAction(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Email    string `json:"email"`
		Token    string `json:"token"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_FORM", "Revise os dados enviados.")
	}
	ctx := r.Context()
	action := chi.URLParam(r, "action")
	switch action {
	case "forgot-password":
		email := strings.ToLower(strings.TrimSpace(body.Email))
		if _, err := mail.ParseAddress(email); err != nil {
			return errInvalid("INVALID_FORM", "Revise os dados enviados.")
		}
		// A resposta é a mesma exista ou não o e-mail.
		if user, err := a.findUserByEmail(ctx, email); err == nil && user.Status != "disabled" {
			if token, err := a.createChallenge(ctx, user.ID, "reset-password", resetTokenTTL); err == nil {
				a.revealToken("reset-password", user.Email, token)
			}
		}
		return writeJSON(w, r, http.StatusOK, map[string]string{
			"message": "Se o e-mail estiver cadastrado, serão enviadas instruções de recuperação.",
		})

	case "reset-password", "first-access", "accept-invite":
		if msg := passwordProblem(body.Password); msg != "" {
			return errInvalid("INVALID_PASSWORD", msg)
		}
		hash, err := a.hasher.Hash(body.Password)
		if err != nil {
			return internal("gerar hash de senha", err)
		}
		err = a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			userID, err := a.consumeChallenge(tx, action, body.Token)
			if err != nil {
				return err
			}
			now := a.now()
			if err := tx.Exec(`UPDATE users SET password_hash = ?, status = CASE WHEN status = 'locked' THEN 'active' ELSE status END,
				email_verified_at = COALESCE(email_verified_at, ?), updated_at = ? WHERE id = ?`, hash, now, now, userID).Error; err != nil {
				return internal("gravar senha", err)
			}
			return tx.Exec("DELETE FROM sessions WHERE user_id = ?", userID).Error
		})
		if err != nil {
			return err
		}
		return writeJSON(w, r, http.StatusOK, map[string]string{"message": stepDoneMessage})

	case "verify-email":
		err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			userID, err := a.consumeChallenge(tx, action, body.Token)
			if err != nil {
				return err
			}
			now := a.now()
			return tx.Exec("UPDATE users SET email_verified_at = COALESCE(email_verified_at, ?), updated_at = ? WHERE id = ?", now, now, userID).Error
		})
		if err != nil {
			return err
		}
		return writeJSON(w, r, http.StatusOK, map[string]string{"message": stepDoneMessage})

	case "mfa":
		return a.completeMFA(w, r, strings.TrimSpace(body.Code))
	}
	return errNotFound("NOT_FOUND", "Recurso não encontrado.")
}

func (a *API) completeMFA(w http.ResponseWriter, r *http.Request, code string) error {
	cookie, err := r.Cookie(mfaCookieName)
	if err != nil || cookie.Value == "" || code == "" {
		return errInvalidChallenge()
	}
	ctx := r.Context()
	var row struct {
		ID        uuid.UUID
		UserID    uuid.UUID
		Attempts  int
		ExpiresAt time.Time
		UsedAt    *time.Time
	}
	if err := a.db.WithContext(ctx).Raw(
		"SELECT id, user_id, attempts, expires_at, used_at FROM auth_challenges WHERE token_hash = ? AND purpose = 'mfa'",
		crypto.HashToken(cookie.Value)).Scan(&row).Error; err != nil {
		return internal("buscar desafio", err)
	}
	if row.ID == uuid.Nil || row.UsedAt != nil || !a.now().Before(row.ExpiresAt) || row.Attempts >= mfaMaxAttempts {
		return errInvalidChallenge()
	}
	var user userRow
	if err := a.db.WithContext(ctx).Raw(
		"SELECT id, name, email, password_hash, status, email_verified_at, mfa_secret FROM users WHERE id = ? AND deleted_at IS NULL",
		row.UserID).Scan(&user).Error; err != nil {
		return internal("buscar usuário", err)
	}
	if user.ID == uuid.Nil || user.MfaSecret == nil || user.Status != "active" {
		return errInvalidChallenge()
	}
	if !verifyTOTP(*user.MfaSecret, code, a.now()) {
		a.db.WithContext(ctx).Exec("UPDATE auth_challenges SET attempts = attempts + 1 WHERE id = ?", row.ID)
		return errInvalidChallenge()
	}
	a.db.WithContext(ctx).Exec("UPDATE auth_challenges SET used_at = ? WHERE id = ?", a.now(), row.ID)
	clearCookie(w, mfaCookieName, a.opts.CookieSecure)
	payload, err := a.startSession(w, r, user)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, map[string]any{"session": payload})
}

// createChallenge grava um desafio e devolve o token em claro (só o hash fica
// no banco).
func (a *API) createChallenge(ctx context.Context, userID uuid.UUID, purpose string, ttl time.Duration) (string, error) {
	token, err := crypto.NewSessionToken()
	if err != nil {
		return "", internal("gerar token", err)
	}
	now := a.now()
	err = a.db.WithContext(ctx).Exec(`
		INSERT INTO auth_challenges (user_id, purpose, token_hash, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?)`, userID, purpose, crypto.HashToken(token), now.Add(ttl), now).Error
	if err != nil {
		return "", internal("criar desafio", err)
	}
	return token, nil
}

// consumeChallenge marca o desafio como usado e devolve o usuário. Dentro de
// uma transação, com FOR UPDATE: o mesmo token não serve duas vezes.
func (a *API) consumeChallenge(tx *gorm.DB, purpose, token string) (uuid.UUID, error) {
	if strings.TrimSpace(token) == "" {
		return uuid.Nil, errInvalidChallenge()
	}
	var row struct {
		ID        uuid.UUID
		UserID    uuid.UUID
		ExpiresAt time.Time
		UsedAt    *time.Time
	}
	if err := tx.Raw(`SELECT id, user_id, expires_at, used_at FROM auth_challenges
		WHERE token_hash = ? AND purpose = ? FOR UPDATE`, crypto.HashToken(strings.TrimSpace(token)), purpose).Scan(&row).Error; err != nil {
		return uuid.Nil, internal("buscar desafio", err)
	}
	if row.ID == uuid.Nil || row.UsedAt != nil || !a.now().Before(row.ExpiresAt) {
		return uuid.Nil, errInvalidChallenge()
	}
	if err := tx.Exec("UPDATE auth_challenges SET used_at = ? WHERE id = ?", a.now(), row.ID).Error; err != nil {
		return uuid.Nil, internal("consumir desafio", err)
	}
	return row.UserID, nil
}

// revealToken registra o token no log fora de produção. Não há serviço de
// e-mail: em desenvolvimento, o link de recuperação ou verificação sai no log
// da API.
func (a *API) revealToken(purpose, email, token string) {
	if !a.opts.RevealTokens {
		return
	}
	a.log.Warn().Str("purpose", purpose).Str("email", email).Str("token", token).
		Msg("token de desafio (somente fora de produção; em produção seria enviado por e-mail)")
}

func passwordProblem(password string) string {
	n := utf8.RuneCountInString(password)
	if n < PasswordMinLen {
		return "A senha precisa ter pelo menos 12 caracteres."
	}
	if n > PasswordMaxLen {
		return "A senha pode ter no máximo 128 caracteres."
	}
	return ""
}

// NewTOTPSecret gera um segredo base32 para MFA.
func NewTOTPSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

// TOTPCode calcula o código de 6 dígitos (RFC 6238, passo de 30 s) do instante.
func TOTPCode(secret string, at time.Time) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		return "", err
	}
	counter := uint64(at.Unix() / 30) //nolint:gosec // instante positivo
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	code := value % 1_000_000
	digits := []byte("000000")
	for i := 5; i >= 0; i-- {
		digits[i] = byte('0' + code%10)
		code /= 10
	}
	return string(digits), nil
}

// verifyTOTP aceita o passo atual e um de cada lado (relógios desalinhados).
func verifyTOTP(secret, code string, now time.Time) bool {
	for _, skew := range []time.Duration{0, -30 * time.Second, 30 * time.Second} {
		expected, err := TOTPCode(secret, now.Add(skew))
		if err == nil && hmac.Equal([]byte(expected), []byte(code)) {
			return true
		}
	}
	return false
}
