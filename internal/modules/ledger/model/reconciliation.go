package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type ReconciliationIssueType string

const (
	ReconciliationIssueMissingBalance        ReconciliationIssueType = "missing_balance"
	ReconciliationIssueDebitMismatch         ReconciliationIssueType = "debit_mismatch"
	ReconciliationIssueCreditMismatch        ReconciliationIssueType = "credit_mismatch"
	ReconciliationIssueInsufficientEntries   ReconciliationIssueType = "insufficient_entries"
	ReconciliationIssueUnbalancedTransaction ReconciliationIssueType = "unbalanced_transaction"
)

type AccountBalanceDiscrepancy struct {
	AccountID           uuid.UUID               `json:"account_id"`
	Currency            string                  `json:"currency"`
	IssueType           ReconciliationIssueType `json:"issue_type"`
	ExpectedDebitMinor  decimal.Decimal         `json:"expected_debit_minor"`
	ActualDebitMinor    *decimal.Decimal        `json:"actual_debit_minor"`
	ExpectedCreditMinor decimal.Decimal         `json:"expected_credit_minor"`
	ActualCreditMinor   *decimal.Decimal        `json:"actual_credit_minor"`
}

type TransactionDiscrepancy struct {
	TransactionID    uuid.UUID               `json:"transaction_id"`
	Currency         string                  `json:"currency,omitempty"`
	IssueType        ReconciliationIssueType `json:"issue_type"`
	EntryCount       int64                   `json:"entry_count"`
	DebitTotalMinor  decimal.Decimal         `json:"debit_total_minor"`
	CreditTotalMinor decimal.Decimal         `json:"credit_total_minor"`
}

type ReconciliationReport struct {
	StartedAt                time.Time                   `json:"started_at"`
	CompletedAt              time.Time                   `json:"completed_at"`
	AccountsChecked          int64                       `json:"accounts_checked"`
	TransactionsChecked      int64                       `json:"transactions_checked"`
	AccountDiscrepancies     []AccountBalanceDiscrepancy `json:"account_discrepancies"`
	TransactionDiscrepancies []TransactionDiscrepancy    `json:"transaction_discrepancies"`
}

func (r ReconciliationReport) IsConsistent() bool {
	return len(r.AccountDiscrepancies) == 0 &&
		len(r.TransactionDiscrepancies) == 0
}
