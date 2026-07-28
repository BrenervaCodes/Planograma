package service

import (
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// StoreService e o CRUD de stores. Toda a mecanica comum (listagem escopada,
// PATCH parcial, soft delete com contagem de dependencia) vem do ResourceService;
// o que e proprio de store e o Spec e a invariante de negocio.
type StoreService = ResourceService[entity.Store]

func NewStoreService(
	repo repository.ResourceRepository[entity.Store],
	log zerolog.Logger,
) *StoreService {
	return NewResourceService(repo, entity.StoreSpec, storeInvariant, log)
}
