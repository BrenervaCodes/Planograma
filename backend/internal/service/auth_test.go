package service_test

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/service"
	"planograma/backend/internal/testsupport"
)

const validPassword = "senha_com_12_ou_mais"

type fixture struct {
	svc      *service.AuthService
	users    *testsupport.UserRepo
	sessions *testsupport.SessionRepo
	hasher   *crypto.Hasher
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	hasher, err := crypto.NewHasher("pepper-de-teste-com-mais-de-32-bytes")
	require.NoError(t, err)

	users := testsupport.NewUserRepo()
	sessions := testsupport.NewSessionRepo(users)

	svc := service.NewAuthService(users, sessions, hasher, zerolog.New(io.Discard), service.AuthOptions{
		SessionTTL:         168 * time.Hour,
		SessionAbsoluteTTL: 720 * time.Hour,
	})
	return fixture{svc: svc, users: users, sessions: sessions, hasher: hasher}
}

func TestRegister(t *testing.T) {
	f := newFixture(t)

	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "  Ana Silva  ", Email: "  Ana@Example.COM ", Password: validPassword,
	})
	require.NoError(t, err)

	assert.Equal(t, "Ana Silva", user.Name, "nome com trim")
	assert.Equal(t, "ana@example.com", user.Email, "e-mail normalizado: trim + lower")
	// Auto-registro publico nasce viewer: um caminho publico que cria quem
	// escreve seria uma porta aberta.
	assert.Equal(t, authz.RoleViewer, user.Role)
	assert.True(t, user.ScopeAllStores)
	assert.Equal(t, entity.UserStatusActive, user.Status)
	assert.NotEqual(t, validPassword, user.PasswordHash, "a senha nao pode ser guardada em claro")
	assert.Contains(t, user.PasswordHash, "$argon2id$")
}

func TestRegister_EmailDuplicadoIgnorandoCaixa(t *testing.T) {
	f := newFixture(t)

	_, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	_, err = f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Outra Ana", Email: "ANA@EXAMPLE.COM", Password: validPassword,
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrConflict))
}

func TestRegister_Validacoes(t *testing.T) {
	tests := []struct {
		name      string
		in        service.RegisterInput
		wantField string
	}{
		{"nome curto", service.RegisterInput{Name: "A", Email: "a@b.com", Password: validPassword}, "name"},
		{"nome vazio", service.RegisterInput{Name: "", Email: "a@b.com", Password: validPassword}, "name"},
		{"email sem arroba", service.RegisterInput{Name: "Ana", Email: "ana.example.com", Password: validPassword}, "email"},
		{"email sem ponto", service.RegisterInput{Name: "Ana", Email: "ana@example", Password: validPassword}, "email"},
		{"email com nome", service.RegisterInput{Name: "Ana", Email: "Ana <a@b.com>", Password: validPassword}, "email"},
		{"email vazio", service.RegisterInput{Name: "Ana", Email: "", Password: validPassword}, "email"},
		{"senha de 11", service.RegisterInput{Name: "Ana", Email: "a@b.com", Password: "12345678901"}, "password"},
		{"senha vazia", service.RegisterInput{Name: "Ana", Email: "a@b.com", Password: ""}, "password"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.svc.Register(t.Context(), tt.in)

			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			require.NotEmpty(t, de.Details)
			assert.Equal(t, tt.wantField, de.Details[0].Field,
				"o details tem que apontar o campo errado")
		})
	}
}

func TestRegister_SenhaDe128EAceita(t *testing.T) {
	f := newFixture(t)
	long := ""
	for range 128 {
		long += "a"
	}

	_, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "a@b.com", Password: long,
	})
	require.NoError(t, err)

	_, err = f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Bia", Email: "b@b.com", Password: long + "a",
	})
	require.Error(t, err, "129 caracteres estoura o maximo")
}

func TestRegister_AcumulaTodosOsCamposInvalidos(t *testing.T) {
	f := newFixture(t)

	_, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "A", Email: "nao-e-email", Password: "curta",
	})
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Len(t, de.Details, 3, "os tres campos errados tem que aparecer de uma vez")
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	registered, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	// O login aceita o e-mail em qualquer caixa, como o cadastro normalizou.
	user, err := f.svc.Login(t.Context(), " ANA@example.com ", validPassword)
	require.NoError(t, err)
	assert.Equal(t, registered.ID, user.ID)
}

// Criterio de aceite da F2: senha errada e e-mail inexistente tem que produzir a
// mesma resposta. Aqui checamos o erro; o teste de handler compara o corpo HTTP.
func TestLogin_AntiEnumeracao(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	cases := map[string]struct{ email, password string }{
		"senha errada":      {"ana@example.com", "senha_errada_mesmo"},
		"email inexistente": {"ninguem@example.com", validPassword},
		"os dois errados":   {"ninguem@example.com", "senha_errada_mesmo"},
		"email com espacos": {"  ninguem@example.com  ", validPassword},
	}

	var messages []string
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.Login(t.Context(), c.email, c.password)
			require.Error(t, err)

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, derr.KindUnauthenticated, de.Kind)
			assert.Equal(t, service.CodeInvalidCredentials, de.Code)
			messages = append(messages, de.Msg)
		})
	}

	for _, m := range messages[1:] {
		assert.Equal(t, messages[0], m, "a mensagem tem que ser identica em todos os casos")
	}
}

// Usuario desativado ou apagado cai no mesmo 401: dizer "sua conta esta
// desativada" confirma que a conta existe.
func TestLogin_UsuarioInativoDaOMesmo401(t *testing.T) {
	apagadoEm := time.Now()

	tests := map[string]func(*entity.User){
		"desativado": func(u *entity.User) { u.Status = entity.UserStatusDisabled },
		"apagado":    func(u *entity.User) { u.DeletedAt = &apagadoEm },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			hash, err := f.hasher.Hash(validPassword)
			require.NoError(t, err)

			u := entity.User{
				ID: uuid.New(), Name: "Ana", Email: "ana@example.com",
				PasswordHash: hash, Role: authz.RoleViewer,
				ScopeAllStores: true, Status: entity.UserStatusActive,
				CreatedAt: time.Now(), UpdatedAt: time.Now(),
			}
			mutate(&u)
			f.users.Put(u)

			_, err = f.svc.Login(t.Context(), "ana@example.com", validPassword)
			require.Error(t, err)

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, derr.KindUnauthenticated, de.Kind)
			assert.Equal(t, service.CodeInvalidCredentials, de.Code)
		})
	}
}

// Senha curta no login responde 401, nao 400: um 400 "senha curta" seria um
// oraculo da politica de senha para quem esta sondando.
func TestLogin_SenhaCurtaNaoVira400(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	_, err = f.svc.Login(t.Context(), "ana@example.com", "curta")
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnauthenticated))
	assert.False(t, errors.Is(err, derr.ErrValidation))
}

func TestLogin_GravaLastLogin(t *testing.T) {
	f := newFixture(t)
	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	stored, ok := f.users.Get(user.ID)
	require.True(t, ok)
	assert.Nil(t, stored.LastLoginAt)

	_, err = f.svc.Login(t.Context(), "ana@example.com", validPassword)
	require.NoError(t, err)

	stored, ok = f.users.Get(user.ID)
	require.True(t, ok)
	assert.NotNil(t, stored.LastLoginAt)
}

func TestStartSession(t *testing.T) {
	f := newFixture(t)
	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	before := time.Now()
	grant, err := f.svc.StartSession(t.Context(), user.ID, "10.0.0.1", "curl/8")
	require.NoError(t, err)

	assert.NotEmpty(t, grant.Token)
	assert.Equal(t, 1, f.sessions.Count())
	assert.WithinDuration(t, before.Add(168*time.Hour), grant.ExpiresAt, time.Minute)

	// O banco guarda o hash, nunca o token em claro.
	session, _, err := f.sessions.FindByTokenHashWithUser(t.Context(), crypto.HashToken(grant.Token))
	require.NoError(t, err)
	assert.NotEqual(t, grant.Token, session.TokenHash)
	assert.Len(t, session.TokenHash, 64)
	assert.WithinDuration(t, before.Add(720*time.Hour), session.AbsoluteExpiresAt, time.Minute)
}

func TestLogout(t *testing.T) {
	f := newFixture(t)
	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	grant, err := f.svc.StartSession(t.Context(), user.ID, "", "")
	require.NoError(t, err)
	require.Equal(t, 1, f.sessions.Count())

	require.NoError(t, f.svc.Logout(t.Context(), grant.Token))
	assert.Equal(t, 0, f.sessions.Count())

	// Logout de token desconhecido nao e erro: o efeito desejado ja vale.
	assert.NoError(t, f.svc.Logout(t.Context(), "token-que-nao-existe"))
}

func TestChangePassword(t *testing.T) {
	f := newFixture(t)
	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)

	atual, err := f.svc.StartSession(t.Context(), user.ID, "", "")
	require.NoError(t, err)
	_, err = f.svc.StartSession(t.Context(), user.ID, "", "")
	require.NoError(t, err)
	_, err = f.svc.StartSession(t.Context(), user.ID, "", "")
	require.NoError(t, err)
	require.Equal(t, 3, f.sessions.CountForUser(user.ID))

	const nova = "nova_senha_bem_longa"
	require.NoError(t, f.svc.ChangePassword(t.Context(), user.ID, atual.SessionID, validPassword, nova))

	// A senha antiga para de valer e a nova passa a valer.
	_, err = f.svc.Login(t.Context(), "ana@example.com", validPassword)
	assert.Error(t, err)
	_, err = f.svc.Login(t.Context(), "ana@example.com", nova)
	assert.NoError(t, err)

	// As outras sessoes caem; a atual sobrevive. Sem isso, quem estava dentro com
	// a senha comprometida continuaria dentro.
	assert.Equal(t, 1, f.sessions.CountForUser(user.ID))
	_, _, err = f.sessions.FindByTokenHashWithUser(t.Context(), crypto.HashToken(atual.Token))
	assert.NoError(t, err, "a sessao que fez a troca continua valendo")
}

// Senha atual errada responde 400, nao 401: um 401 aqui faria o interceptador
// global do frontend (F8/L3) deslogar o usuario no meio da operacao.
func TestChangePassword_SenhaAtualErradaNaoDesloga(t *testing.T) {
	f := newFixture(t)
	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)
	grant, err := f.svc.StartSession(t.Context(), user.ID, "", "")
	require.NoError(t, err)

	err = f.svc.ChangePassword(t.Context(), user.ID, grant.SessionID, "senha_errada_1234", "nova_senha_bem_longa")
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, derr.KindValidation, de.Kind, "tem que ser 400, nao 401")
	assert.Equal(t, "invalid_current_password", de.Code)
	require.NotEmpty(t, de.Details)
	assert.Equal(t, "current_password", de.Details[0].Field)

	// Nada mudou.
	assert.Equal(t, 1, f.sessions.CountForUser(user.ID))
	_, err = f.svc.Login(t.Context(), "ana@example.com", validPassword)
	assert.NoError(t, err)
}

func TestChangePassword_NovaSenhaCurta(t *testing.T) {
	f := newFixture(t)
	user, err := f.svc.Register(t.Context(), service.RegisterInput{
		Name: "Ana", Email: "ana@example.com", Password: validPassword,
	})
	require.NoError(t, err)
	grant, err := f.svc.StartSession(t.Context(), user.ID, "", "")
	require.NoError(t, err)

	err = f.svc.ChangePassword(t.Context(), user.ID, grant.SessionID, validPassword, "curta")
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, derr.KindValidation, de.Kind)
	require.NotEmpty(t, de.Details)
	assert.Equal(t, "new_password", de.Details[0].Field)
}

func TestNormalizeEmail(t *testing.T) {
	tests := map[string]string{
		"  Ana@Example.COM  ": "ana@example.com",
		"ANA@EXAMPLE.COM":     "ana@example.com",
		"ana@example.com":     "ana@example.com",
		"":                    "",
		"   ":                 "",
	}
	for in, want := range tests {
		assert.Equal(t, want, service.NormalizeEmail(in), "entrada %q", in)
	}
}
