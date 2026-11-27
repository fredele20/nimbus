package database

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type IdentityModel struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
}

type CreatedModel struct {
	IdentityModel

	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

type TimestampModel struct {
	CreatedModel

	UpdatedAt time.Time `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

type BaseModel struct {
	TimestampModel

	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index" json:"deleted_at"`
}
