package model

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var ErrInvalidAccountType = errors.New("invalid ledger account type")

type AccountBalance struct {
	AccountID        uuid.UUID       `gorm:"column:account_id;type:uuid;primaryKey" json:"account_id"`
	DebitTotalMinor  decimal.Decimal `gorm:"column:debit_total_minor;type:numeric(38,0);not null" json:"debit_total_minor"`
	CreditTotalMinor decimal.Decimal `gorm:"column:credit_total_minor;type:numeric(38,0);not null" json:"credit_total_minor"`
	Version          int64           `gorm:"column:version;not null" json:"version"`
	UpdatedAt        time.Time       `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (AccountBalance) TableName() string {
	return "ledger_account_balances"
}

func (a AccountBalance) Balance(accountType AccountType) (decimal.Decimal, error) {
	switch accountType {
	case AccountTypeAsset, AccountTypeExpense:
		return a.DebitTotalMinor.Sub(a.CreditTotalMinor), nil
	case AccountTypeLiability, AccountTypeEquity, AccountTypeRevenue:
		return a.CreditTotalMinor.Sub(a.DebitTotalMinor), nil
	default:
		return decimal.Zero, ErrInvalidAccountType
	}
}
