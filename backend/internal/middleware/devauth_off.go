//go:build !dev

package middleware

import "net/http"

// DevAutoLoginCompiled diz se o bypass existe neste binario.
//
// `false` aqui: o binario compilado **sem** `-tags dev` nao tem o codigo do bypass.
// `make build` e o Dockerfile nao passam a tag, entao o artefato que vai para
// producao nao consegue autenticar ninguem sem credencial — nem se
// `DEV_AUTO_LOGIN` estiver preenchido no ambiente.
const DevAutoLoginCompiled = false

// DevAutoLogin e um no-op neste build.
//
// Nao e "desligado por config": o corpo do bypass simplesmente nao esta no
// binario. Config errada, variavel de ambiente vazada, deploy trocado — nada disso
// liga o que nao foi compilado.
func DevAutoLogin(DevSessionStarter, DevAutoLoginOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

// DevOptOutOnLogout e um no-op neste build: sem bypass, nao ha o que suspender.
func DevOptOutOnLogout(http.ResponseWriter, bool) {}
