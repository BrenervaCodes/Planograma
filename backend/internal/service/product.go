package service

import (
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// ProductService e o CRUD de products. Toda a mecanica comum (listagem escopada,
// PATCH parcial, soft delete com contagem de dependencia) vem do ResourceService;
// o que e proprio de product e o Spec e a invariante de negocio.
type ProductService = ResourceService[entity.Product]

func NewProductService(
	repo repository.ResourceRepository[entity.Product],
	log zerolog.Logger,
) *ProductService {
	return NewResourceService(repo, entity.ProductSpec, productInvariant, log)
}
