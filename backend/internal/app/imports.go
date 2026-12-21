package app

import "context"

// imports: importação de produtos por CSV. Referência: src/mocks/imports/.

func (a *API) importRoutes() []Route {
	return nil
}

// runImportWorker processa as importações agendadas (status processing).
func (a *API) runImportWorker(ctx context.Context) {
	<-ctx.Done()
}
