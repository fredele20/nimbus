package repository

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"

	auditModel "github.com/fredele20/nimbus/internal/modules/audit/model"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	userModel "github.com/fredele20/nimbus/internal/modules/user/model"
	"github.com/fredele20/nimbus/internal/modules/wallet/model"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidAction      = errors.New("invalid wallet restriction action")
	ErrTransitionConflict = errors.New("wallet restriction transition conflict")
	ErrInvalidActor       = errors.New("invalid wallet restriction actor")
)

type RestrictionAction string

const (
	ActionUserFreeze    RestrictionAction = "user_freeze"
	ActionUserUnfreeze  RestrictionAction = "user_unfreeze"
	ActionAdminFreeze   RestrictionAction = "admin_freeze"
	ActionAdminUnfreeze RestrictionAction = "admin_unfreeze"
)

type RestrictionCommand struct {
	WalletID uuid.UUID
	OwnerID  uuid.UUID
	ActorID  uuid.UUID
	Action   RestrictionAction
	Reason   string
}

type Repository interface {
	Create(ctx context.Context, wallet *model.Wallet) error
	FindByID(ctx context.Context, walletID, userID uuid.UUID) (model.Wallet, error)
	FindByWalletID(ctx context.Context, walletID uuid.UUID) (model.Wallet, error)
	FindByUserAndCurrency(ctx context.Context, userID uuid.UUID, currency string) (model.Wallet, error)
	FindByUserID(ctx context.Context, userID uuid.UUID) ([]model.Wallet, error)
	FindAccountNumberForLookup(ctx context.Context, countryCode, institutionCode, accountNumber string) (model.WalletAccountNumber, error)
	ApplyRestriction(ctx context.Context, restrictionCommand RestrictionCommand) error
}

type repository struct {
	*database.Repository[model.Wallet]
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repository{
		Repository: database.NewRepository[model.Wallet](db),
		db:         db,
	}
}

func (r *repository) Create(ctx context.Context, wallet *model.Wallet) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(wallet).Error; err != nil {
			return err
		}

		var user userModel.User
		if err := tx.
			Select("id", "first_name", "last_name").
			First(&user, "id = ?", wallet.UserID).Error; err != nil {
			return fmt.Errorf("find wallet owner: %w", err)
		}

		accountName := strings.TrimSpace(user.FirstName + " " + user.LastName)

		if accountName == "" || utf8.RuneCountInString(accountName) > 150 {
			return errors.New("wallet owner name is invalid for account provisioning")
		}

		// Every customer wallet gets one corresponding liability account
		account := ledgerModel.Account{
			WalletID:    &wallet.ID,
			AccountType: ledgerModel.AccountTypeLiability,
			Currency:    wallet.Currency,
			Status:      ledgerModel.AccountStatusActive,
		}
		if err := tx.Create(&account).Error; err != nil {
			return fmt.Errorf("create wallet ledger account: %v", err)
		}

		var institution model.FinancialInstitution

		if err := tx.
			Where(
				"country_code = ? AND code = ? AND status = ?",
				"NG",
				"NIMBUS",
				model.InstitutionStatusActive,
			).First(&institution).Error; err != nil {
			return fmt.Errorf("find nimbus internal institution: %w", err)
		}

		accountNumber, err := generateInternalAccountNumber()
		if err != nil {
			return err
		}

		internalAccount := model.WalletAccountNumber{
			WalletID:      wallet.ID,
			InstitutionID: institution.ID,
			AccountNumber: accountNumber,
			AccountName:   accountName,
			Currency:      wallet.Currency,
			AccountType:   model.WalletAccountTypeInternal,
			Status:        model.WalletAccountStatusActive,
			IsPrimary:     true,
			Metadata:      []byte("{}"),
		}

		if err := tx.Create(&internalAccount).Error; err != nil {
			return fmt.Errorf("create wallet internal account number: %w", err)
		}

		if err := tx.
			Preload("AccountNumbers.Institution").
			First(wallet, "id = ?", wallet.ID).Error; err != nil {
			return fmt.Errorf("load create wallet: %w", err)
		}

		return nil
	})

	return database.CheckUniqueConstraintErr(err)
}

func (r *repository) FindByID(ctx context.Context, walletID, userID uuid.UUID) (model.Wallet, error) {
	var wallet model.Wallet

	err := r.db.WithContext(ctx).
		Preload("AccountNumbers.Institution").
		Where("id = ? AND user_id = ?", walletID, userID).
		First(&wallet).Error

	return wallet, err
}

func (r *repository) FindByWalletID(ctx context.Context, walletID uuid.UUID) (model.Wallet, error) {
	var wallet model.Wallet

	err := r.db.WithContext(ctx).
		Preload("AccountNumbers.Institution").
		First(&wallet, "id = ?", walletID).Error

	return wallet, err
}

func (r *repository) FindByUserAndCurrency(ctx context.Context, userID uuid.UUID, currency string) (model.Wallet, error) {
	var wallet model.Wallet

	err := r.db.WithContext(ctx).
		Preload("AccountNumbers.Institution").
		Where("user_id = ? AND currency = ?", userID, currency).
		First(&wallet).Error

	return wallet, err
}

func (r *repository) FindByUserID(ctx context.Context, userID uuid.UUID) ([]model.Wallet, error) {
	var wallets []model.Wallet

	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&wallets).Error

	if err != nil {
		return nil, err
	}

	return wallets, nil
}

func (r *repository) FindAccountNumberForLookup(ctx context.Context, countryCode, institutionCode, accountNumber string) (model.WalletAccountNumber, error) {
	var account model.WalletAccountNumber

	err := r.db.WithContext(ctx).
		Model(&model.WalletAccountNumber{}).
		Select("wallet_account_numbers.*").
		Joins(`
				JOIN financial_institutions
					ON financial_institutions.id = wallet_account_numbers.institution_id
			`).
		Joins(`
				JOIN wallets
					ON wallets.id = wallet_account_numbers.wallet_id
					AND wallets.currency = wallet_account_numbers.currency
			`).
		Where("financial_institutions.country_code = ? AND financial_institutions.code = ?",
			countryCode,
			institutionCode,
		).
		Where("wallet_account_numbers.account_number = ?", accountNumber).
		Where("wallet_account_numbers.status = ?", model.WalletAccountStatusActive).
		Where("financial_institutions.status = ?", model.InstitutionStatusActive).
		Where("wallets.status = ?", "active").
		Where("wallets.deleted_at IS NULL").
		Preload("Institution").
		First(&account).Error

	return account, err
}

func (r *repository) ApplyRestriction(ctx context.Context, restrictionCommand RestrictionCommand) error {
	if restrictionCommand.WalletID == uuid.Nil || restrictionCommand.OwnerID == uuid.Nil || restrictionCommand.ActorID == uuid.Nil {
		return ErrInvalidActor
	}

	switch restrictionCommand.Action {
	case ActionUserFreeze, ActionUserUnfreeze:
		if restrictionCommand.ActorID != restrictionCommand.OwnerID {
			return ErrInvalidActor
		}
	case ActionAdminFreeze, ActionAdminUnfreeze:
		// The service must verify the actor's admin permission
	default:
		return ErrInvalidAction
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query, args, err := restrictionUpdate(restrictionCommand)
		if err != nil {
			return err
		}

		result := tx.Exec(query, args...)
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			var count int64
			err := tx.Model(&model.Wallet{}).
				Where("id = ? AND user_id = ?", restrictionCommand.WalletID, restrictionCommand.OwnerID).
				Count(&count).Error

			if err != nil {
				return err
			}
			if count == 0 {
				return gorm.ErrRecordNotFound
			}
			return ErrTransitionConflict
		}

		metadata, err := json.Marshal(map[string]any{
			"restriction_action": restrictionCommand.Action,
			"reason":             strings.TrimSpace(restrictionCommand.Reason),
		})
		if err != nil {
			return fmt.Errorf("marshal wallet audit metadata: %w", err)
		}

		audit := auditModel.AuditLog{
			ActorID:  restrictionCommand.ActorID.String(),
			UserID:   restrictionCommand.OwnerID.String(),
			Action:   string(restrictionCommand.Action),
			Entity:   "wallet",
			EntityID: restrictionCommand.WalletID.String(),
			Metadata: metadata,
		}
		if err := tx.Create(&audit).Error; err != nil {
			return fmt.Errorf("create wallet restriction audit: %w", err)
		}
		return nil
	})
}

func restrictionUpdate(restrictionCmd RestrictionCommand) (string, []any, error) {
	base := `
		UPDATE wallets
		SET status = ?,
			restriction_type = ?,
			restriction_reason = ?,
			restricted_by = ?,
			restricted_at = NOW(),
			updated_at = NOW()
		WHERE id = ?
			AND user_id = ?
			AND deleted_at IS NULL
	`

	switch restrictionCmd.Action {
	case ActionUserFreeze:
		return base + `
			AND status = 'active'
			AND restriction_type IS NULL
		`, []any{
			model.WalletStatusFrozen,
			model.RestrictionTypeUser,
			nil,
			restrictionCmd.ActorID,
			restrictionCmd.WalletID,
			restrictionCmd.OwnerID,
		}, nil
	case ActionAdminFreeze:
		reason := strings.TrimSpace(restrictionCmd.Reason)
		if reason == "" {
			return "", nil, errors.New("admin restriction reason is required")
		}

		return base + `
				AND (
					status = 'active'
					OR (
						status = 'frozen'
						AND restriction_type = 'user'
					)
				)
			`, []any{
			model.WalletStatusFrozen,
			model.RestrictionTypeAdmin,
			reason,
			restrictionCmd.ActorID,
			restrictionCmd.WalletID,
			restrictionCmd.OwnerID,
		}, nil

	case ActionUserUnfreeze, ActionAdminUnfreeze:
		restrictionType := model.RestrictionTypeUser
		if restrictionCmd.Action == ActionAdminUnfreeze {
			restrictionType = model.RestrictionTypeAdmin
		}

		return `
				UPDATE wallets
				SET status = 'active',
					restriction_type = NULL,
					restriction_reason = NULL,
					restricted_by = NULL,
					restricted_at = NULL,
					updated_at = NOW()
				WHERE id = ?
					AND user_id = ?
					AND deleted_at IS NULL
					AND status = 'frozen'
					AND restriction_type = ?
			`, []any{
			restrictionCmd.WalletID,
			restrictionCmd.OwnerID,
			restrictionType,
		}, nil

	default:
		return "", nil, ErrInvalidAction
	}
}

func generateInternalAccountNumber() (string, error) {
	limit := big.NewInt(10_000_000_000)

	number, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", fmt.Errorf("generate internal account number: %w", err)
	}

	return fmt.Sprintf("%010d", number.Int64()), nil
}
