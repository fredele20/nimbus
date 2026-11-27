package model

import (
	"time"

	"github.com/fredele20/nimbus/internal/platform/database"
)

type TransactionStatus string

const (
	TransactionStatusPending TransactionStatus = "pending"
	TransactionStatusPosted  TransactionStatus = "posted"
	TransactionStatusFailed  TransactionStatus = "failed"
)

type Transaction struct {
	database.CreatedModel

	IdempotencyKey  string            `gorm:"column:idempotency_key;size:255;not null;uniqueIndex" json:"idempotency_key"`
	TransactionType string            `gorm:"column:transaction_type;size:50;not null" json:"transaction_type"`
	Status          TransactionStatus `gorm:"column:status;size:20;not null;default:pending" json:"status"`
	Reference       *string           `gorm:"column:reference;size:255" json:"reference,omitempty"`
	PostedAt        *time.Time        `gorm:"column:posted_at" json:"posted_at,omitempty"`
}

func (Transaction) TableName() string {
	return "ledger_transactions"
}
