package model

import (
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type ReconciliationDiscrepancy struct {
	database.CreatedModel
	RunID               uuid.UUID               `gorm:"column:run_id;type:uuid;not null" json:"run_id"`
	AccountID           *uuid.UUID              `gorm:"column:account_id;type:uuid" json:"account_id,omitempty"`
	TransactionID       *uuid.UUID              `gorm:"column:transaction_id;type:uuid" json:"transaction_id,omitempty"`
	IssueType           ReconciliationIssueType `gorm:"column:issue_type;type:varchar(40);not null" json:"issue_type"`
	Currency            *string                 `gorm:"column:currency;type:varchar(3)" json:"currency,omitempty"`
	ExpectedDebitMinor  *decimal.Decimal        `gorm:"column:expected_debit_minor;type:numeric" json:"expected_debit_minor,omitempty"`
	ActualDebitMinor    *decimal.Decimal        `gorm:"column:actual_debit_minor;type:numeric" json:"actual_debit_minor,omitempty"`
	ExpectedCreditMinor *decimal.Decimal        `gorm:"column:expected_credit_minor;type:numeric" json:"expected_credit_minor,omitempty"`
	ActualCreditMinor   *decimal.Decimal        `gorm:"column:actual_credit_minor;type:numeric" json:"actual_credit_minor,omitempty"`
	EntryCount          *int64                  `gorm:"column:entry_count" json:"entry_count,omitempty"`
	DebitTotalMinor     *decimal.Decimal        `gorm:"column:debit_total_minor;type:numeric" json:"debit_total_minor,omitempty"`
	CreditTotalMinor    *decimal.Decimal        `gorm:"column:credit_total_minor;type:numeric" json:"credit_total_minor,omitempty"`
}

func (ReconciliationDiscrepancy) TableName() string {
	return "ledger_reconciliation_discrepancies"
}
