package entities

import (
	"time"

	"github.com/google/uuid"
)

// CustomerEntity has two field groups: gorm-tagged fields are the on-disk
// form (ciphertext/blind-index/metadata), touched by GORM's Find/Create/
// Save. The gorm:"-" fields are plaintext, set only by code in
// domain/customer/repositories -- never by GORM. A query that bypasses
// the repository sees ciphertext and empty plaintext fields, not silently
// wrong data.
//
// Id is generated client-side (uuid.New()) before insert, not via a DB
// default, because AAD and DEK scope need it before encryption happens.
type CustomerEntity struct {
	Id uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`

	FullNameEncrypted    []byte `gorm:"column:full_name_encrypted;type:bytea;not null"   json:"-"`
	EmailEncrypted       []byte `gorm:"column:email_encrypted;type:bytea;not null"       json:"-"`
	PhoneEncrypted       []byte `gorm:"column:phone_encrypted;type:bytea;not null"       json:"-"`
	AddressEncrypted     []byte `gorm:"column:address_encrypted;type:bytea"              json:"-"`
	DateOfBirthEncrypted []byte `gorm:"column:date_of_birth_encrypted;type:bytea"        json:"-"`

	EmailBlindIndex       []byte `gorm:"column:email_blind_index;type:bytea;not null" json:"-"`
	EmailBlindIndexNext   []byte `gorm:"column:email_blind_index_next;type:bytea"     json:"-"`
	PhoneBlindIndex       []byte `gorm:"column:phone_blind_index;type:bytea;not null" json:"-"`
	PhoneBlindIndexNext   []byte `gorm:"column:phone_blind_index_next;type:bytea"     json:"-"`

	Status               string `gorm:"size:32;not null;default:active"        json:"status"`
	EncryptionKeyId      int64  `gorm:"column:encryption_key_id;not null"      json:"-"`
	BlindIndexVersion    int    `gorm:"column:blind_index_version;not null"    json:"-"`
	NormalizationVersion int    `gorm:"column:normalization_version;not null"  json:"-"`

	CreatedAt *time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt *time.Time `gorm:"autoUpdateTime" json:"updated_at"`

	// Plaintext -- see note above. Set only in the repository layer.
	FullName    string `gorm:"-" json:"full_name,omitempty"`
	Email       string `gorm:"-" json:"email,omitempty"`
	Phone       string `gorm:"-" json:"phone,omitempty"`
	Address     string `gorm:"-" json:"address,omitempty"`
	DateOfBirth string `gorm:"-" json:"date_of_birth,omitempty"`
}

func (CustomerEntity) TableName() string { return "customers" }
