package model

import (
	"encoding/json"
	"time"

	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
)

type WalletAccountType string

const (
	WalletAccountTypeInternal WalletAccountType = "internal"
	WalletAccountTypeVirtua   WalletAccountType = "virtual"
)

type WalletAccountStatus string

const (
	WalletAccountStatusPending   WalletAccountStatus = "pending"
	WalletAccountStatusActive    WalletAccountStatus = "active"
	WalletAccountStatusSuspended WalletAccountStatus = "suspended"
	WalletAccountStatusRevoked   WalletAccountStatus = "revoked"
)

type WalletAccountNumber struct {
	database.TimestampModel

	WalletID          uuid.UUID             `gorm:"column:wallet_id;type:uuid;not null;index" json:"wallet_id"`
	InstitutionID     uuid.UUID             `gorm:"column:institution_id;type:uuid;not null;index" json:"institution_id"`
	AccountNumber     string                `gorm:"column:account_number;size:34;not null" json:"account_number"`
	AccountName       string                `gorm:"column:account_name;size:150;not null" json:"account_name"`
	Currency          string                `gorm:"size:3;not null" json:"currency"`
	AccountType       WalletAccountType     `gorm:"column:account_type;size:20;not null" json:"account_type"`
	Status            WalletAccountStatus   `gorm:"size:20;not null" json:"status"`
	IsPrimary         bool                  `gorm:"column:is_primary;not null" json:"is_primary"`
	ProviderName      *string               `gorm:"column:provider_name;size:150;" json:"provider_name,omitempty"`
	ProviderCode      *string               `gorm:"column:provider_code;size:50;" json:"provider_code,omitempty"`
	ProviderReference *string               `gorm:"column:provider_reference;size:150" json:"provider_reference,omitempty"`
	VerifiedAt        *time.Time            `gorm:"column:verified_at" json:"verified_at,omitempty"`
	Metadata          json.RawMessage       `gorm:"column:metadata;type:jsonb;not null" json:"metadata,omitempty"`
	Institution       *FinancialInstitution `gorm:"foreignKey:InstitutionID" json:"institution,omitempty"`
}

func (WalletAccountNumber) TableName() string {
	return "wallet_account_numbers"
}
