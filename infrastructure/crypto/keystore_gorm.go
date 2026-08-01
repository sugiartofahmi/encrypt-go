package crypto

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"go-service/entities"
)

// GormKeyStore backs the encryption_keys table. Only the wrapped DEK is
// stored here -- a full DB dump alone can't decrypt anything, the attacker
// also needs KMS access.
type GormKeyStore struct {
	db *gorm.DB
}

func NewGormKeyStore(db *gorm.DB) *GormKeyStore { return &GormKeyStore{db: db} }

func (s *GormKeyStore) GetMany(ctx context.Context, ids []int64) ([]KeyRecord, error) {
	var rows []entities.EncryptionKeyEntity
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]KeyRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, toKeyRecord(r))
	}
	return out, nil
}

func (s *GormKeyStore) ActiveFor(ctx context.Context, scope string) (KeyRecord, error) {
	var row entities.EncryptionKeyEntity
	err := s.db.WithContext(ctx).
		Where("scope = ? AND status = ?", scope, string(KeyActive)).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return KeyRecord{}, ErrNoActiveKey
	}
	if err != nil {
		return KeyRecord{}, err
	}
	return toKeyRecord(row), nil
}

// Insert creates a new key and deprecates the old one in a single
// transaction. The partial unique index on (scope) WHERE status='active'
// prevents two active keys for the same scope under a create race.
func (s *GormKeyStore) Insert(ctx context.Context, rec KeyRecord) (KeyRecord, error) {
	var out entities.EncryptionKeyEntity
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&entities.EncryptionKeyEntity{}).
			Where("scope = ? AND status = ?", rec.Scope, string(KeyActive)).
			Update("status", string(KeyDeprecated)).Error; err != nil {
			return err
		}
		out = entities.EncryptionKeyEntity{
			Scope:      rec.Scope,
			WrappedDek: rec.Wrapped,
			KekId:      rec.KEKID,
			Version:    rec.Version,
			Status:     string(KeyActive),
		}
		return tx.Create(&out).Error
	})
	if err != nil {
		return KeyRecord{}, err
	}
	return toKeyRecord(out), nil
}

// MarkDestroyed implements crypto-shredding: wrapped_dek is nulled, the
// row stays for audit. Every ciphertext under this key -- including in
// old backups -- becomes permanently unreadable.
func (s *GormKeyStore) MarkDestroyed(ctx context.Context, id int64) error {
	tag := s.db.WithContext(ctx).Model(&entities.EncryptionKeyEntity{}).
		Where("id = ? AND status <> ?", id, string(KeyDestroyed)).
		Updates(map[string]any{
			"status":       string(KeyDestroyed),
			"wrapped_dek":  nil,
			"destroyed_at": gorm.Expr("now()"),
		})
	if tag.Error != nil {
		return tag.Error
	}
	if tag.RowsAffected == 0 {
		return errors.New("crypto: key not found or already destroyed")
	}
	return nil
}

func toKeyRecord(r entities.EncryptionKeyEntity) KeyRecord {
	return KeyRecord{
		ID:      r.Id,
		Scope:   r.Scope,
		Wrapped: r.WrappedDek,
		KEKID:   r.KekId,
		Version: r.Version,
		Status:  KeyStatus(r.Status),
	}
}
