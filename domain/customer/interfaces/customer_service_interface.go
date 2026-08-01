package interfaces

import (
	"context"

	customerDtos "go-service/domain/customer/dtos"
	"go-service/entities"
	infradtos "go-service/infrastructure/dtos"

	"github.com/google/uuid"
)

type CustomerServiceInterface interface {
	Pagination(ctx context.Context, dto *customerDtos.CustomerQueryRequestDto) *infradtos.PaginationResultDto[entities.CustomerEntity]
	Detail(ctx context.Context, id uuid.UUID) *entities.CustomerEntity
	Create(ctx context.Context, dto *customerDtos.CustomerCreateRequestDto) *entities.CustomerEntity
	Update(ctx context.Context, id uuid.UUID, dto *customerDtos.CustomerUpdateRequestDto) *entities.CustomerEntity
	FindByEmail(ctx context.Context, email string) *entities.CustomerEntity
	FindByPhone(ctx context.Context, phone string) *entities.CustomerEntity
	Shred(ctx context.Context, id uuid.UUID)
}
