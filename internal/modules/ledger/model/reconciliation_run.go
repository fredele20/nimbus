package model

import (
	"time"

	"github.com/fredele20/nimbus/internal/platform/database"
)

type ReconciliationRunStatus string

const (
	ReconciliationRunStatusRunning      ReconciliationRunStatus = "running"
	ReconciliationRunStatusConsistent   ReconciliationRunStatus = "consistent"
	ReconciliationRunStatusInconsistent ReconciliationRunStatus = "inconsistent"
	ReconciliationRunStatusFailed       ReconciliationRunStatus = "failed"
	ReconciliationRunStatusAbandoned    ReconciliationRunStatus = "abandoned"
)

type ReconciliationTriggerType string

const (
	ReconciliationTriggerScheduled ReconciliationTriggerType = "scheduled"
	ReconciliationTriggerManual    ReconciliationTriggerType = "manual"
)

type ReconciliationRun struct {
	database.IdentityModel
	Status                      ReconciliationRunStatus   `gorm:"column:status;type:varchar(20);not null;default:running" json:"status"`
	TriggerType                 ReconciliationTriggerType `gorm:"column:trigger_type;type:varchar(20);not null" json:"trigger_type"`
	StartedAt                   time.Time                 `gorm:"column:started_at;type:timestamptz;not null;default:now()" json:"started_at"`
	CompletedAt                 *time.Time                `gorm:"column:completed_at;type:timestamptz" json:"completed_at"`
	AccountsChecked             int64                     `gorm:"column:accounts_checked;not null;default:0" json:"accounts_checked"`
	TransactionsChecked         int64                     `gorm:"column:transactions_checked;not null;default:0" json:"transactions_checked"`
	AccountDiscrepancyCount     int64                     `gorm:"column:account_discrepancy_count;not null;default:0" json:"account_discrepancy_count"`
	TransactionDiscrepancyCount int64                     `gorm:"column:transaction_discrepancy_count;not null;default:0" json:"transaction_discrepancy_count"`
	FailureReason               *string                   `gorm:"column:failure_reason;type:text" json:"failure_reason,omitempty"`
}

func (ReconciliationRun) TableName() string {
	return "ledger_reconciliation_runs"
}

func (r ReconciliationRun) IsTerminal() bool {
	switch r.Status {
	case ReconciliationRunStatusConsistent,
		ReconciliationRunStatusInconsistent,
		ReconciliationRunStatusFailed,
		ReconciliationRunStatusAbandoned:
		return true

	default:
		return false
	}
}
