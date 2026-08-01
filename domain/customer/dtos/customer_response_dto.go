package dtos

import (
	"time"

	"go-service/entities"

	"github.com/google/uuid"
)

// CustomerResponseDto reads only the entity's plaintext (gorm:"-") fields,
// never ciphertext/bidx. After Shred, those fields are empty -- the row
// still exists but its content is permanently unreadable.
type CustomerResponseDto struct {
	Id          uuid.UUID  `json:"id"`
	FullName    string     `json:"full_name"`
	Email       string     `json:"email"`
	Phone       string     `json:"phone"`
	Address     string     `json:"address,omitempty"`
	DateOfBirth string     `json:"date_of_birth,omitempty"`
	Status      string     `json:"status"`
	CreatedAt   *time.Time `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
}

func CustomerResponseDtoFromEntity(entity *entities.CustomerEntity) *CustomerResponseDto {
	return &CustomerResponseDto{
		Id:          entity.Id,
		FullName:    entity.FullName,
		Email:       entity.Email,
		Phone:       entity.Phone,
		Address:     entity.Address,
		DateOfBirth: entity.DateOfBirth,
		Status:      entity.Status,
		CreatedAt:   entity.CreatedAt,
		UpdatedAt:   entity.UpdatedAt,
	}
}

func CustomerResponseDtoFromEntities(list []*entities.CustomerEntity) []CustomerResponseDto {
	out := make([]CustomerResponseDto, len(list))
	for i, entity := range list {
		out[i] = *CustomerResponseDtoFromEntity(entity)
	}
	return out
}
