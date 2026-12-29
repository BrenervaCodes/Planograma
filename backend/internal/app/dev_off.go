//go:build !dev

package app

// devRoutes não existe no build de produção.
func (a *API) devRoutes() []Route { return nil }

// DevResetCompiled diz se o binário tem a rota de reset.
const DevResetCompiled = false
