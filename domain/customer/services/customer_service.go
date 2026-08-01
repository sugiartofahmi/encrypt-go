package services

import (
	"context"

	customerConstants "go-service/domain/customer/constants"
	customerDtos "go-service/domain/customer/dtos"
	customerInterfaces "go-service/domain/customer/interfaces"
	"go-service/entities"
	infradtos "go-service/infrastructure/dtos"
	"go-service/infrastructure/exceptions"

	"github.com/google/uuid"
)

type CustomerService struct {
	customerQueryRepository customerInterfaces.CustomerQueryRepositoryInterface
	customerStoreRepository customerInterfaces.CustomerStoreRepositoryInterface
}

func NewCustomerService(
	customerQueryRepository customerInterfaces.CustomerQueryRepositoryInterface,
	customerStoreRepository customerInterfaces.CustomerStoreRepositoryInterface,
) customerInterfaces.CustomerServiceInterface {
	return &CustomerService{
		customerQueryRepository: customerQueryRepository,
		customerStoreRepository: customerStoreRepository,
	}
}

func (s *CustomerService) Pagination(ctx context.Context, dto *customerDtos.CustomerQueryRequestDto) *infradtos.PaginationResultDto[entities.CustomerEntity] {
	return s.customerQueryRepository.Pagination(ctx, dto)
}

func (s *CustomerService) Detail(ctx context.Context, id uuid.UUID) *entities.CustomerEntity {
	customer := s.customerQueryRepository.FindOneByIdForDisplay(ctx, id)
	isCustomerNotFound := customer == nil
	if isCustomerNotFound {
		panic(*exceptions.NotFoundException(customerConstants.CUSTOMER_NOT_FOUND))
	}
	return customer
}

func (s *CustomerService) Create(ctx context.Context, dto *customerDtos.CustomerCreateRequestDto) *entities.CustomerEntity {
	isEmailAlreadyUsed := s.customerQueryRepository.IsExistByEmail(ctx, dto.Email)
	if isEmailAlreadyUsed {
		panic(*exceptions.ConflictException(customerConstants.CUSTOMER_EMAIL_ALREADY_EXISTS))
	}

	customer := &entities.CustomerEntity{
		FullName:    dto.FullName,
		Email:       dto.Email,
		Phone:       dto.Phone,
		Address:     dto.Address,
		DateOfBirth: dto.DateOfBirth,
	}
	return s.customerStoreRepository.Create(ctx, customer)
}

func (s *CustomerService) Update(ctx context.Context, id uuid.UUID, dto *customerDtos.CustomerUpdateRequestDto) *entities.CustomerEntity {
	customer := s.customerQueryRepository.FindOneById(ctx, id)
	isCustomerNotFound := customer == nil
	if isCustomerNotFound {
		panic(*exceptions.NotFoundException(customerConstants.CUSTOMER_NOT_FOUND))
	}

	hasEmailUpdate := dto.Email != nil && *dto.Email != customer.Email
	if hasEmailUpdate {
		isEmailAlreadyUsedByOtherCustomer := s.customerQueryRepository.IsExistByEmail(ctx, *dto.Email)
		if isEmailAlreadyUsedByOtherCustomer {
			panic(*exceptions.ConflictException(customerConstants.CUSTOMER_EMAIL_ALREADY_EXISTS))
		}
		customer.Email = *dto.Email
	}
	if dto.FullName != nil {
		customer.FullName = *dto.FullName
	}
	if dto.Phone != nil {
		customer.Phone = *dto.Phone
	}
	if dto.Address != nil {
		customer.Address = *dto.Address
	}
	if dto.DateOfBirth != nil {
		customer.DateOfBirth = *dto.DateOfBirth
	}
	if dto.Status != nil {
		customer.Status = *dto.Status
	}

	return s.customerStoreRepository.Update(ctx, customer)
}

func (s *CustomerService) FindByEmail(ctx context.Context, email string) *entities.CustomerEntity {
	return s.customerQueryRepository.FindOneByEmail(ctx, email)
}

func (s *CustomerService) FindByPhone(ctx context.Context, phone string) *entities.CustomerEntity {
	return s.customerQueryRepository.FindOneByPhone(ctx, phone)
}

func (s *CustomerService) Shred(ctx context.Context, id uuid.UUID) {
	customer := s.customerQueryRepository.FindOneById(ctx, id)
	isCustomerNotFound := customer == nil
	if isCustomerNotFound {
		panic(*exceptions.NotFoundException(customerConstants.CUSTOMER_NOT_FOUND))
	}
	s.customerStoreRepository.Shred(ctx, id)
}
