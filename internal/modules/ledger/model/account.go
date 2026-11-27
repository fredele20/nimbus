package model

import (
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
)

type AccountType string

const (
	AccountTypeAsset     AccountType = "asset"
	AccountTypeLiability AccountType = "liability"
	AccountTypeEquity    AccountType = "equity"
	AccountTypeRevenue   AccountType = "revenue"
	AccountTypeExpense   AccountType = "expense"
)

type AccountStatus string

const (
	AccountStatusActive AccountStatus = "active"
	AccountStatusClosed AccountStatus = "closed"
)

type Account struct {
	database.TimestampModel
	WalletID    *uuid.UUID    `gorm:"column:wallet_id;type:uuid;uniqueIndex" json:"wallet_id,omitempty"`
	Code        *string       `gorm:"column:code;size:100;uniqueIndex" json:"code,omitempty"`
	AccountType AccountType   `gorm:"column:account_type;size:20;not null" json:"account_type"`
	Currency    string        `gorm:"column:currency;size:3;not null" json:"currency"`
	Status      AccountStatus `gorm:"column:status;size:20;not null;default:active" json:"status"`
}

func (Account) TableName() string {
	return "ledger_accounts"
}
