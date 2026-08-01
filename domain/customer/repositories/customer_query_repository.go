package repositories

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/google/uuid"
	"gorm.io/gorm"

	customerDtos "go-service/domain/customer/dtos"
	customerInterfaces "go-service/domain/customer/interfaces"
	"go-service/entities"
	"go-service/infrastructure/crypto"
	infradtos "go-service/infrastructure/dtos"
	"go-service/infrastructure/exceptions"
	"go-service/infrastructure/masking"
	"go-service/infrastructure/utils"
)

type CustomerQueryRepository struct {
	db   *gorm.DB
	keys *crypto.Provider
	bidx *crypto.BlindIndexer
}

func NewCustomerQueryRepository(db *gorm.DB, keys *crypto.Provider, bidx *crypto.BlindIndexer) customerInterfaces.CustomerQueryRepositoryInterface {
	return &CustomerQueryRepository{db: db, keys: keys, bidx: bidx}
}

// Pagination is offset-based (utils.Paginate), same as the other domains
// in this repo. It reuses the plaintext status/created_at columns, so
// encryption doesn't affect the query.
func (r *CustomerQueryRepository) Pagination(ctx context.Context, dto *customerDtos.CustomerQueryRequestDto) *infradtos.PaginationResultDto[entities.CustomerEntity] {
	var result infradtos.PaginationResultDto[entities.CustomerEntity]

	query := r.db.WithContext(ctx).Model(&entities.CustomerEntity{})
	if dto.Status != "" {
		query = query.Where("status = ?", dto.Status)
	}

	if err := query.Count(&result.Count).Error; err != nil {
		log.Println("Error count customers:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	var rows []entities.CustomerEntity
	err := query.Scopes(utils.Paginate(&dto.PaginationQueryRequestDto)).
		Order("created_at DESC").Find(&rows).Error
	if err != nil {
		log.Println("Error paginate customers:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	decrypted, err := r.decryptAll(ctx, rows)
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	crypto.LogAccess(ctx, r.db, crypto.ActorFromContext(ctx), "decrypt", "customers", len(decrypted))

	result.Data = make([]*entities.CustomerEntity, len(decrypted))
	for i := range decrypted {
		maskCustomerPII(&decrypted[i])
		result.Data[i] = &decrypted[i]
	}
	return &result
}

func (r *CustomerQueryRepository) FindOneById(ctx context.Context, id uuid.UUID) *entities.CustomerEntity {
	var row entities.CustomerEntity
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		log.Println("Error find customer by id:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	decrypted, err := r.decryptAll(ctx, []entities.CustomerEntity{row})
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	crypto.LogAccess(ctx, r.db, crypto.ActorFromContext(ctx), "decrypt", "customers", len(decrypted))
	return &decrypted[0]
}

// FindOneByIdForDisplay is FindOneById with PII masked, for anything that
// returns straight to a client. FindOneById itself must stay unmasked --
// see the interface doc comment for why.
func (r *CustomerQueryRepository) FindOneByIdForDisplay(ctx context.Context, id uuid.UUID) *entities.CustomerEntity {
	entity := r.FindOneById(ctx, id)
	if entity == nil {
		return nil
	}
	maskCustomerPII(entity)
	return entity
}

// FindOneByEmail is an exact search via blind index. The OR on
// email_blind_index_next covers a blind-index rotation in progress --
// without it, a partially backfilled rotation would silently return no
// match for some rows instead of an error.
func (r *CustomerQueryRepository) FindOneByEmail(ctx context.Context, email string) *entities.CustomerEntity {
	normalizedEmail := crypto.NormEmail(email)
	current, err := r.bidx.ComputeUnique(r.bidx.ActiveVersion(), "customers.email", normalizedEmail)
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}

	query := r.db.WithContext(ctx).Where("email_blind_index = ?", current)
	if r.bidx.ActiveVersion() > 1 {
		if previous, err := r.bidx.ComputeUnique(r.bidx.ActiveVersion()-1, "customers.email", normalizedEmail); err == nil {
			query = r.db.WithContext(ctx).Where("email_blind_index = ? OR email_blind_index_next = ?", current, previous)
		}
	}

	var rows []entities.CustomerEntity
	if err := query.Limit(2).Find(&rows).Error; err != nil {
		log.Println("Error find customer by email:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	decrypted, err := r.decryptAll(ctx, rows)
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	crypto.LogAccess(ctx, r.db, crypto.ActorFromContext(ctx), "search", "customers", len(decrypted))

	// A truncated blind index can produce a false positive -- verify after decrypt.
	for i := range decrypted {
		if crypto.NormEmail(decrypted[i].Email) == normalizedEmail {
			maskCustomerPII(&decrypted[i])
			return &decrypted[i]
		}
	}
	return nil
}

// FindOneByPhone is an exact search via blind index, same shape as
// FindOneByEmail but without the uniqueness constraint.
func (r *CustomerQueryRepository) FindOneByPhone(ctx context.Context, phone string) *entities.CustomerEntity {
	normalizedPhone := crypto.NormPhone(phone)
	blindIndex, err := r.bidx.Compute(r.bidx.ActiveVersion(), "customers.phone", normalizedPhone)
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}

	var rows []entities.CustomerEntity
	if err := r.db.WithContext(ctx).Where("phone_blind_index = ?", blindIndex).Limit(2).Find(&rows).Error; err != nil {
		log.Println("Error find customer by phone:", err)
		panic(*exceptions.ServerErrorException(err))
	}

	decrypted, err := r.decryptAll(ctx, rows)
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	crypto.LogAccess(ctx, r.db, crypto.ActorFromContext(ctx), "search", "customers", len(decrypted))

	for i := range decrypted {
		if crypto.NormPhone(decrypted[i].Phone) == normalizedPhone {
			maskCustomerPII(&decrypted[i])
			return &decrypted[i]
		}
	}
	return nil
}

// IsExistByEmail checks existence via blind index only -- no need to
// unwrap a DEK just to answer yes/no.
func (r *CustomerQueryRepository) IsExistByEmail(ctx context.Context, email string) bool {
	normalizedEmail := crypto.NormEmail(email)
	blindIndex, err := r.bidx.ComputeUnique(r.bidx.ActiveVersion(), "customers.email", normalizedEmail)
	if err != nil {
		panic(*exceptions.ServerErrorException(err))
	}
	var count int64
	err = r.db.WithContext(ctx).Model(&entities.CustomerEntity{}).
		Where("email_blind_index = ?", blindIndex).Count(&count).Error
	if err != nil {
		log.Println("Error count customer by email:", err)
		panic(*exceptions.ServerErrorException(err))
	}
	return count > 0
}

// decryptAll collects key IDs first, batch-unwraps once, then decrypts.
// Without batching, listing 50 rows with a per-customer DEK means 50 KMS
// calls; with batching + cache, it's effectively zero.
func (r *CustomerQueryRepository) decryptAll(ctx context.Context, rows []entities.CustomerEntity) ([]entities.CustomerEntity, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.EncryptionKeyId)
	}
	deks, err := r.keys.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}

	out := make([]entities.CustomerEntity, 0, len(rows))
	for _, row := range rows {
		dek, ok := deks[row.EncryptionKeyId]
		if !ok {
			// Key was shredded: row exists, content is no longer readable.
			out = append(out, row)
			continue
		}
		dec := func(col string, ct []byte) (string, error) {
			if len(ct) == 0 {
				return "", nil
			}
			pt, err := crypto.Decrypt(dek, customerPurpose(col), customerAad(col, row.Id), ct)
			if err != nil {
				return "", fmt.Errorf("decrypt %s id=%s: %w", col, row.Id, err)
			}
			return string(pt), nil
		}
		var derr error
		if row.FullName, derr = dec("full_name", row.FullNameEncrypted); derr != nil {
			return nil, derr
		}
		if row.Email, derr = dec("email", row.EmailEncrypted); derr != nil {
			return nil, derr
		}
		if row.Phone, derr = dec("phone", row.PhoneEncrypted); derr != nil {
			return nil, derr
		}
		if row.Address, derr = dec("address", row.AddressEncrypted); derr != nil {
			return nil, derr
		}
		if row.DateOfBirth, derr = dec("date_of_birth", row.DateOfBirthEncrypted); derr != nil {
			return nil, derr
		}
		out = append(out, row)
	}
	return out, nil
}

// maskCustomerPII redacts the fields the caller asked to have masked in
// API responses. address and date_of_birth are left as-is, out of scope.
func maskCustomerPII(entity *entities.CustomerEntity) {
	entity.FullName = masking.Mask(entity.FullName)
	entity.Email = masking.Mask(entity.Email)
	entity.Phone = masking.Mask(entity.Phone)
}
