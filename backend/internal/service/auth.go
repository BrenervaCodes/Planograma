// Package service tem a regra de negocio. Nao conhece net/http nem o ORM.
package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// Limites de formato. Ficam no service porque ele e a fonte unica da regra: o
// handler HTTP e, mais tarde, o CLI passam pelo mesmo caminho.
const (
	PasswordMinLen = 12
	PasswordMaxLen = 128
	NameMinLen     = 2
	NameMaxLen     = 120
	EmailMaxLen    = 254
)

// CodeInvalidCredentials e o codigo devolvido no 401 de login. Deliberadamente
// o mesmo para senha errada e e-mail inexistente.
//
//nolint:gosec // G101: e um codigo de erro da API, nao uma credencial
const CodeInvalidCredentials = "invalid_credentials"

// AuthService cuida de registro, login, sessao e troca de senha.
type AuthService struct {
	users    repository.UserRepository
	sessions repository.SessionRepository
	hasher   *crypto.Hasher
	log      zerolog.Logger

	ttl         time.Duration
	absoluteTTL time.Duration

	// now e injetavel para os testes controlarem o tempo.
	now func() time.Time
}

// AuthOptions sao os parametros de sessao vindos da config.
type AuthOptions struct {
	SessionTTL         time.Duration
	SessionAbsoluteTTL time.Duration
	Now                func() time.Time
}

func NewAuthService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	hasher *crypto.Hasher,
	log zerolog.Logger,
	opts AuthOptions,
) *AuthService {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &AuthService{
		users:       users,
		sessions:    sessions,
		hasher:      hasher,
		log:         log,
		ttl:         opts.SessionTTL,
		absoluteTTL: opts.SessionAbsoluteTTL,
		now:         now,
	}
}

// RegisterInput e a entrada do auto-registro publico.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

// Register cria um usuario com role viewer e escopo total.
//
// Nasce `viewer` de proposito: o auto-registro e publico, e um caminho publico
// que cria quem escreve e uma porta aberta. A promocao e feita por um admin
// (F3.1) ou pelo CLI.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*entity.User, error) {
	name := strings.TrimSpace(in.Name)
	email := NormalizeEmail(in.Email)

	var details []derr.Detail
	details = appendIf(details, validateName(name))
	details = appendIf(details, validateEmail(email))
	details = appendIf(details, validatePassword(in.Password, "password"))
	if len(details) > 0 {
		return nil, derr.Validation("dados de registro invalidos", details...)
	}

	// Checagem antecipada para devolver 409 com mensagem clara. A constraint do
	// banco continua sendo a garantia real (duas requisicoes simultaneas passam
	// as duas por aqui).
	if _, err := s.users.FindByEmail(ctx, email); err == nil {
		return nil, derr.Conflict("e-mail ja cadastrado",
			derr.Detail{Field: "email", Code: "duplicated"})
	} else if !errors.Is(err, derr.ErrNotFound) {
		return nil, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, derr.Internal("gerar hash de senha", err)
	}

	now := s.now()
	user := &entity.User{
		ID:             uuid.New(),
		Name:           name,
		Email:          email,
		PasswordHash:   hash,
		Role:           authz.RoleViewer,
		ScopeAllStores: true,
		Status:         entity.UserStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// Login confere as credenciais e devolve o usuario.
//
// Anti-enumeracao: e-mail inexistente e senha errada produzem exatamente a mesma
// resposta e um custo de CPU equivalente (o hash dummy). Usuario desativado ou
// apagado tambem cai no mesmo 401 — dizer "sua conta esta desativada" confirma
// que a conta existe.
func (s *AuthService) Login(ctx context.Context, rawEmail, password string) (*entity.User, error) {
	email := NormalizeEmail(rawEmail)

	// Nao validamos tamanho de senha aqui de proposito: um 400 "senha curta" no
	// login diferenciaria a resposta e daria ao atacante um oraculo de politica.
	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, derr.ErrNotFound) {
			s.hasher.VerifyDummy(password)
			return nil, invalidCredentials()
		}
		return nil, err
	}

	ok, needsRehash, err := s.hasher.Verify(password, user.PasswordHash)
	if err != nil {
		// Hash ilegivel no banco e falha de integridade, nao senha errada.
		return nil, derr.Internal("verificar senha", err)
	}
	if !ok {
		return nil, invalidCredentials()
	}
	if !user.CanAuthenticate() {
		return nil, invalidCredentials()
	}

	if needsRehash {
		s.rehash(ctx, user, password)
	}
	if err := s.users.TouchLastLogin(ctx, user.ID, s.now()); err != nil {
		// Nao impede o login: o registro de ultimo acesso e informativo.
		s.log.Warn().Err(err).Str("user_id", user.ID.String()).Msg("falha ao gravar last_login_at")
	}
	return user, nil
}

// rehash troca o hash quando os parametros do Argon2 mudaram. Falha aqui nao
// impede o login — a senha esta correta, so o custo do hash esta desatualizado.
func (s *AuthService) rehash(ctx context.Context, user *entity.User, password string) {
	fresh, err := s.hasher.Hash(password)
	if err != nil {
		s.log.Warn().Err(err).Str("user_id", user.ID.String()).Msg("falha ao regerar hash de senha")
		return
	}
	if err := s.users.UpdatePasswordHash(ctx, user.ID, fresh); err != nil {
		s.log.Warn().Err(err).Str("user_id", user.ID.String()).Msg("falha ao gravar hash regerado")
		return
	}
	s.log.Info().Str("user_id", user.ID.String()).Msg("hash de senha atualizado para os parametros atuais")
}

// SessionGrant e o resultado de abrir uma sessao. Token e o valor em claro, que
// so existe aqui e no cookie — o banco guarda apenas o sha256.
type SessionGrant struct {
	SessionID uuid.UUID
	Token     string
	ExpiresAt time.Time
}

// StartSession cria a sessao no banco e devolve o token em claro.
func (s *AuthService) StartSession(ctx context.Context, userID uuid.UUID, ip, userAgent string) (SessionGrant, error) {
	token, err := crypto.NewSessionToken()
	if err != nil {
		return SessionGrant{}, derr.Internal("gerar token de sessao", err)
	}

	now := s.now()
	session := &entity.Session{
		ID:                uuid.New(),
		UserID:            userID,
		TokenHash:         crypto.HashToken(token),
		ExpiresAt:         now.Add(s.ttl),
		AbsoluteExpiresAt: now.Add(s.absoluteTTL),
		LastUsedAt:        &now,
		IP:                nilIfEmpty(ip),
		UserAgent:         nilIfEmpty(truncate(userAgent, 512)),
		CreatedAt:         now,
	}
	if err := s.sessions.Create(ctx, session); err != nil {
		return SessionGrant{}, err
	}
	return SessionGrant{SessionID: session.ID, Token: token, ExpiresAt: session.ExpiresAt}, nil
}

// Logout apaga a sessao correspondente ao token. Token desconhecido nao e erro:
// o efeito desejado (nao ter sessao) ja esta valendo.
func (s *AuthService) Logout(ctx context.Context, token string) error {
	return s.sessions.DeleteByTokenHash(ctx, crypto.HashToken(token))
}

// ChangePassword troca a senha e derruba as **outras** sessoes do usuario.
//
// Senha atual errada devolve 400, nao 401: o usuario esta autenticado, e um 401
// aqui faria o interceptador global do frontend (F8/L3) desloga-lo no meio da
// operacao.
func (s *AuthService) ChangePassword(
	ctx context.Context, userID, currentSessionID uuid.UUID, current, next string,
) error {
	if d := validatePassword(next, "new_password"); d != nil {
		return derr.Validation("nova senha invalida", *d)
	}

	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	ok, _, err := s.hasher.Verify(current, user.PasswordHash)
	if err != nil {
		return derr.Internal("verificar senha atual", err)
	}
	if !ok {
		return derr.Validation("senha atual incorreta",
			derr.Detail{Field: "current_password", Code: "invalid"}).
			WithCode("invalid_current_password")
	}

	hash, err := s.hasher.Hash(next)
	if err != nil {
		return derr.Internal("gerar hash de senha", err)
	}
	if err := s.users.UpdatePasswordHash(ctx, userID, hash); err != nil {
		return err
	}

	// Trocar a senha tem que invalidar as sessoes antigas: senao quem estava
	// dentro com a senha comprometida continua dentro.
	if err := s.sessions.DeleteAllForUserExcept(ctx, userID, currentSessionID); err != nil {
		return err
	}
	return nil
}

// ResetPassword define uma senha nova sem exigir a atual, e derruba **todas** as
// sessoes do usuario.
//
// Existe para o CLI (`reset-password`), que e a saida para senha esquecida — nao
// ha e-mail neste plano, logo nao ha reset por token. Nao e exposta em rota HTTP:
// pela API, a troca de senha exige a senha atual.
func (s *AuthService) ResetPassword(ctx context.Context, rawEmail, newPassword string) (*entity.User, error) {
	if d := validatePassword(newPassword, "password"); d != nil {
		return nil, derr.Validation("senha invalida", *d)
	}

	user, err := s.users.FindByEmail(ctx, NormalizeEmail(rawEmail))
	if err != nil {
		return nil, err
	}

	hash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return nil, derr.Internal("gerar hash de senha", err)
	}
	if err := s.users.UpdatePasswordHash(ctx, user.ID, hash); err != nil {
		return nil, err
	}

	// uuid.Nil como "manter": nenhuma sessao tem esse id, entao todas caem.
	if err := s.sessions.DeleteAllForUserExcept(ctx, user.ID, uuid.Nil); err != nil {
		return nil, err
	}
	return user, nil
}

// NormalizeEmail e a normalizacao canonica: trim + lower. Usada no cadastro, no
// login e como chave do rate limit por credencial — as tres tem que concordar,
// senao o limite por e-mail e furado trocando a caixa das letras.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func invalidCredentials() error {
	return derr.Unauthenticated("e-mail ou senha invalidos").WithCode(CodeInvalidCredentials)
}

func validateName(name string) *derr.Detail {
	n := utf8.RuneCountInString(name)
	if n < NameMinLen || n > NameMaxLen {
		return &derr.Detail{
			Field:   "name",
			Code:    "length",
			Message: fmt.Sprintf("precisa ter entre %d e %d caracteres", NameMinLen, NameMaxLen),
		}
	}
	return nil
}

func validateEmail(email string) *derr.Detail {
	invalid := &derr.Detail{Field: "email", Code: "invalid", Message: "e-mail invalido"}
	if email == "" || len(email) > EmailMaxLen {
		return invalid
	}
	addr, err := mail.ParseAddress(email)
	// addr.Address != email rejeita "Nome <a@b.com>", que o ParseAddress aceita.
	if err != nil || addr.Address != email || !strings.Contains(email, ".") {
		return invalid
	}
	return nil
}

func validatePassword(password, field string) *derr.Detail {
	n := utf8.RuneCountInString(password)
	if n < PasswordMinLen || n > PasswordMaxLen {
		return &derr.Detail{
			Field:   field,
			Code:    "length",
			Message: fmt.Sprintf("precisa ter entre %d e %d caracteres", PasswordMinLen, PasswordMaxLen),
		}
	}
	return nil
}

func appendIf(details []derr.Detail, d *derr.Detail) []derr.Detail {
	if d == nil {
		return details
	}
	return append(details, *d)
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
