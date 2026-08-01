package repositories

import (
	"context"
	"errors"
	"log"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	customerInterfaces "go-service/domain/customer/interfaces"
	"go-service/entities"
	"go-service/infrastructure/crypto"
	"go-service/infrastructure/exceptions"
)

// CustomerStoreRepository is the only place PII encryption/blind-indexing
// happens. Called explicitly in method bodies (not a GORM hook) so
// `git grep crypto.Encrypt` is the single write path to audit.
type CustomerStoreRepository struct {
	db   *gorm.DB
	keys *crypto.Provider
	bidx *crypto.BlindIndexer
}

func NewCustomerStoreRepository(db *gorm.DB, keys *crypto.Provider, bidx *crypto.BlindIndexer) customerInterfaces.CustomerStoreRepositoryInterface {
	return &CustomerStoreRepository{db: db, keys: keys, bidx: bidx}
}

func (repo *CustomerStoreRepository) WithTransaction(tx *gorm.DB) customerInterfaces.CustomerStoreRepositoryInterface {
	return &CustomerStoreRepository{db: tx, keys: repo.keys, bidx: repo.bidx}
}

// Create generates id client-side before encryption because AAD and the
// per-customer DEK scope both need it up front.
func (repo *CustomerStoreRepository) Create(ctx context.Context, entity *entities.CustomerEntity) *entities.CustomerEntity {
	if entity.Id == uuid.Nil {
		entity.Id = uuid.New()
	}
	if entity.Status == "" {
		entity.Status = "active"
	}

	dek, err := repo.keys.Active(ctx, customerScope(entity.Id))
	if err != nil {
		log.Println("Error get active DEK:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	blindIndexVersion := repo.bidx.ActiveVersion()
	normEmail := crypto.NormEmail(entity.Email)
	normPhone := crypto.NormPhone(entity.Phone)

	if err := encryptCustomerFields(entity, dek, normEmail, normPhone); err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	if err := computeCustomerBidx(entity, repo.bidx, blindIndexVersion, normEmail, normPhone); err != nil {
		panic(*exceptions.ServerErrorException(err))
	}

	if err := repo.db.WithContext(ctx).Create(entity).Error; err != nil {
		if isUniqueViolation(err) {
			panic(*exceptions.ConflictException("email already registered"))
		}
		log.Println("Error create customer:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	crypto.LogAccess(ctx, repo.db, crypto.ActorFromContext(ctx), "encrypt", "customers", 1)
	maskCustomerPII(entity)
	return entity
}

// Update re-encrypts every column with the current active DEK, so a
// touched row lazily jumps to the latest key version for free.
func (repo *CustomerStoreRepository) Update(ctx context.Context, entity *entities.CustomerEntity) *entities.CustomerEntity {
	dek, err := repo.keys.Active(ctx, customerScope(entity.Id))
	if err != nil {
		log.Println("Error get active DEK:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	blindIndexVersion := repo.bidx.ActiveVersion()
	normEmail := crypto.NormEmail(entity.Email)
	normPhone := crypto.NormPhone(entity.Phone)

	if err := encryptCustomerFields(entity, dek, normEmail, normPhone); err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	if err := computeCustomerBidx(entity, repo.bidx, blindIndexVersion, normEmail, normPhone); err != nil {
		panic(*exceptions.ServerErrorException(err))
	}

	if err := repo.db.WithContext(ctx).Save(entity).Error; err != nil {
		if isUniqueViolation(err) {
			panic(*exceptions.ConflictException("email already registered"))
		}
		log.Println("Error update customer:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	crypto.LogAccess(ctx, repo.db, crypto.ActorFromContext(ctx), "encrypt", "customers", 1)
	maskCustomerPII(entity)
	return entity
}

// Shred implements crypto-shredding (UU PDP Art. 8, right to erasure): the
// row stays for audit, but its content is unreadable once the DEK is gone.
func (repo *CustomerStoreRepository) Shred(ctx context.Context, id uuid.UUID) {
	var entity entities.CustomerEntity
	err := repo.db.WithContext(ctx).Select("id, encryption_key_id").Where("id = ?", id).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		panic(*exceptions.NotFoundException("Customer not found"))
	}
	if err != nil {
		log.Println("Error find customer for shred:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	if err := repo.keys.Shred(ctx, entity.EncryptionKeyId); err != nil {
		log.Println("Error shred customer key:", err)
		panic(*exceptions.ServerErrorException(err))
	}
	crypto.LogAccess(ctx, repo.db, crypto.ActorFromContext(ctx), "shred", "customers", 1)
}

func encryptCustomerFields(entity *entities.CustomerEntity, dek *crypto.DEK, normEmail, normPhone string) error {
	enc := func(col, val string) ([]byte, error) {
		if val == "" {
			return nil, nil
		}
		return crypto.Encrypt(dek, customerPurpose(col), customerAad(col, entity.Id), []byte(val))
	}
	var err error
	if entity.FullNameEncrypted, err = enc("full_name", entity.FullName); err != nil {
		return err
	}
	if entity.EmailEncrypted, err = enc("email", normEmail); err != nil {
		return err
	}
	if entity.PhoneEncrypted, err = enc("phone", normPhone); err != nil {
		return err
	}
	if entity.AddressEncrypted, err = enc("address", entity.Address); err != nil {
		return err
	}
	if entity.DateOfBirthEncrypted, err = enc("date_of_birth", entity.DateOfBirth); err != nil {
		return err
	}
	entity.EncryptionKeyId = dek.ID
	return nil
}

func computeCustomerBidx(entity *entities.CustomerEntity, bidx *crypto.BlindIndexer, version int, normEmail, normPhone string) error {
	// email needs UNIQUE -> full MAC, no truncation.
	emailBlindIndex, err := bidx.ComputeUnique(version, "customers.email", normEmail)
	if err != nil {
		return err
	}
	phoneBlindIndex, err := bidx.Compute(version, "customers.phone", normPhone)
	if err != nil {
		return err
	}
	entity.EmailBlindIndex = emailBlindIndex
	entity.PhoneBlindIndex = phoneBlindIndex
	entity.BlindIndexVersion = version
	entity.NormalizationVersion = crypto.NormalizationVersion
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
