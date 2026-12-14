package dto

import (
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/google/uuid"
)

type ReconciliationExecutionResult struct {
	RunID      uuid.UUID                     `json:"run_id"`
	Status     model.ReconciliationRunStatus `json:"status"`
	Skipped    bool                          `json:"skipped"`
	SkipReason string                        `json:"skip_reason,omitempty"`
	Report     *model.ReconciliationReport   `json:"report,omitempty"`
}
