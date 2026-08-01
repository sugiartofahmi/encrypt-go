package entities

import "time"

// EncryptionKeyEntity holds only the wrapped DEK -- a full DB dump alone
// can't decrypt anything without KMS access.
type EncryptionKeyEntity struct {
	Id          int64      `gorm:"primaryKey;autoIncrement"        json:"id"`
	Scope       string     `gorm:"size:255;not null"               json:"scope"`
	WrappedDek  []byte     `gorm:"column:wrapped_dek;type:bytea"   json:"-"`
	KekId       string     `gorm:"column:kek_id;size:255;not null" json:"kek_id"`
	Version     int        `gorm:"not null"                        json:"version"`
	Status      string     `gorm:"size:32;not null"                json:"status"`
	CreatedAt   *time.Time `gorm:"autoCreateTime"                  json:"created_at"`
	DestroyedAt *time.Time `json:"destroyed_at"`
}

func (EncryptionKeyEntity) TableName() string { return "encryption_keys" }
