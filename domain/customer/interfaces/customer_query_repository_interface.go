package interfaces

import (
	"context"

	customerDtos "go-service/domain/customer/dtos"
	"go-service/entities"
	infradtos "go-service/infrastructure/dtos"

	"github.com/google/uuid"
)

type CustomerQueryRepositoryInterface interface {
	Pagination(ctx context.Context, dto *customerDtos.CustomerQueryRequestDto) *infradtos.PaginationResultDto[entities.CustomerEntity]
	FindOneById(ctx context.Context, id uuid.UUID) *entities.CustomerEntity
	FindOneByIdForDisplay(ctx context.Context, id uuid.UUID) *entities.CustomerEntity
	FindOneByEmail(ctx context.Context, email string) *entities.CustomerEntity
	FindOneByPhone(ctx context.Context, phone string) *entities.CustomerEntity
	IsExistByEmail(ctx context.Context, email string) bool
}
