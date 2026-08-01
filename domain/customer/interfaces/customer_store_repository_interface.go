package interfaces

import (
	"context"

	"go-service/entities"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CustomerStoreRepositoryInterface interface {
	Create(ctx context.Context, entity *entities.CustomerEntity) *entities.CustomerEntity
	Update(ctx context.Context, entity *entities.CustomerEntity) *entities.CustomerEntity
	// Shred destroys this customer's DEK (crypto-shredding). The row stays
	// for audit; its content becomes permanently unreadable.
	Shred(ctx context.Context, id uuid.UUID)
	WithTransaction(tx *gorm.DB) CustomerStoreRepositoryInterface
}
