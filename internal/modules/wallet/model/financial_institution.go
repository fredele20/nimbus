package model

import "github.com/fredele20/nimbus/internal/platform/database"

type InstitutionType string

const (
	InstitutionTypeBank               InstitutionType = "bank"
	InstitutionTypeMicrofinanceBank   InstitutionType = "microfinance_bank"
	InstitutionTypePaymentServiceBank InstitutionType = "payment_service_bank"
	InstitutionTypeInternalPlatform   InstitutionType = "internal_platform"
	InstitutionTypeOther              InstitutionType = "other"
)

type InstitutionStatus string

const (
	InstitutionStatusActive   InstitutionStatus = "active"
	InstitutionStatusInactive InstitutionStatus = "inactive"
)

type FinancialInstitution struct {
	database.TimestampModel

	Name            string            `gorm:"size:10;not null" json:"name"`
	Code            string            `gorm:"size:30;not null" json:"code"`
	CountryCode     string            `gorm:"columm:country_code;size:2;not null" json:"country_code"`
	InstitutionType InstitutionType   `gorm:"column:institution_type;size:30;not null" json:"institution_type"`
	Status          InstitutionStatus `gorm:"size:20;not null" json:"status"`
}

func (FinancialInstitution) TableName() string {
	return "financial_institutions"
}
