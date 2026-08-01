package entities

import "time"

// CryptoAccessLogEntity records crypto operations for audit. Only row
// count and actor are stored -- never plaintext.
type CryptoAccessLogEntity struct {
	Id       int64      `gorm:"primaryKey;autoIncrement"            json:"id"`
	Actor    string     `gorm:"size:255;not null"                   json:"actor"`
	Action   string     `gorm:"size:32;not null"                    json:"action"`
	Table    string     `gorm:"column:table_name;size:255;not null" json:"table_name"`
	RowCount int        `gorm:"column:row_count;not null"           json:"row_count"`
	At       *time.Time `gorm:"autoCreateTime"                      json:"at"`
}

func (CryptoAccessLogEntity) TableName() string { return "crypto_access_log" }
