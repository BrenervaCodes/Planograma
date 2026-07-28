package service

import (
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// EquipmentService e o CRUD de equipments. Toda a mecanica comum (listagem escopada,
// PATCH parcial, soft delete com contagem de dependencia) vem do ResourceService;
// o que e proprio de equipment e o Spec e a invariante de negocio.
type EquipmentService = ResourceService[entity.Equipment]

func NewEquipmentService(
	repo repository.ResourceRepository[entity.Equipment],
	log zerolog.Logger,
) *EquipmentService {
	return NewResourceService(repo, entity.EquipmentSpec, equipmentInvariant, log)
}
