package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type WalletBalance struct {
	WalletID     uuid.UUID       `gorm:"column:wallet_id" json:"wallet_id"`
	AccountID    uuid.UUID       `gorm:"column:account_id" json:"account_id"`
	Currency     string          `gorm:"column:currency" json:"currency"`
	BalanceMinor decimal.Decimal `gorm:"column:balance_minor" json:"balance_minor"`
	Version      int64           `gorm:"column:version" json:"version"`
	UpdatedAt    time.Time       `gorm:"column:updated_at" json:"updated_at"`
}
