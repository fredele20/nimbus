package model

import (
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
)

type EntryDirection string

const (
	EntryDirectionDebit  EntryDirection = "debit"
	EntryDirectionCredit EntryDirection = "credit"
)

type Entry struct {
	database.CreatedModel

	TransactionID uuid.UUID      `gorm:"column:transaction_id;type:uuid;not null;index" json:"transaction_id"`
	AccountID     uuid.UUID      `gorm:"column:account_id;type:uuid;not null;index" json:"account_id"`
	Direction     EntryDirection `gorm:"column:direction;size:6;not null" json:"direction"`
	AmountMinor   int64          `gorm:"column:amount_minor;not null" json:"amount_minor"`
	Currency      string         `gorm:"column:currency;size:3;not null" json:"currency"`
}

func (Entry) TableName() string {
	return "ledger_entries"
}
