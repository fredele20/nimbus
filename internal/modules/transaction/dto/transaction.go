package dto

import (
	"time"

	"github.com/google/uuid"
)

type Movement struct {
	Wallet      uuid.UUID `json:"wallet_id"`
	Direction   string    `json:"direction"`
	AmountMinor int64     `json:"amount_minor"`
	Currency    string    `json:"currency"`
}

type Transaction struct {
	ID        uuid.UUID  `json:"id"`
	Type      string     `json:"type"`
	Status    string     `json:"status"`
	Reference *string    `json:"reference,omitempty"`
	PostedAt  *time.Time `json:"posted_at,omitempty"`
	Movement  []Movement `json:"movements"`
}

type Pagination struct {
	Limit   int   `json:"limit"`
	Offset  int   `json:"offset"`
	Total   int64 `json:"total"`
	HasMore bool  `json:"has_more"`
}

type TransactionListResponse struct {
	Items      []Transaction `json:"items"`
	Pagination Pagination    `json:"pagination"`
}

type ListFilter struct {
	Limit    int
	Offset   int
	Type     string
	Currency string
	From     *time.Time
	To       *time.Time
}
