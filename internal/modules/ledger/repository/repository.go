package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidAccount        = errors.New("invalid ledger account")
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	ErrInvalidWalletID       = errors.New("invalid wallet ID")
	ErrInvalidUserID         = errors.New("invalid user ID")
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

type Repository interface {
	CreateAccount(ctx context.Context, account *model.Account) error
	FindAccountByID(ctx context.Context, accountID uuid.UUID) (model.Account, error)
	FindAccountByWalletID(ctx context.Context, walletID uuid.UUID) (model.Account, error)
	FindTransactionByID(ctx context.Context, transactionID uuid.UUID) (model.Transaction, error)
	FindTransactionByIdempotencyKey(ctx context.Context, key string) (model.Transaction, error)
	FindEntriesByTransactionID(ctx context.Context, transactionID uuid.UUID) ([]model.Entry, error)
	FindAccountBalance(ctx context.Context, accountID uuid.UUID) (model.AccountBalance, error)
	FindWalletBalance(ctx context.Context, walletID, userID uuid.UUID) (model.WalletBalance, error)
	FindAccountByCode(ctx context.Context, code string) (model.Account, error)
}

type repository struct {
	accounts     *database.Repository[model.Account]
	transactions *database.Repository[model.Transaction]
	entries      *database.Repository[model.Entry]
	balances     *database.Repository[model.AccountBalance]
	db           *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repository{
		accounts:     database.NewRepository[model.Account](db),
		transactions: database.NewRepository[model.Transaction](db),
		entries:      database.NewRepository[model.Entry](db),
		balances:     database.NewRepository[model.AccountBalance](db),
		db:           db,
	}
}

func (r *repository) CreateAccount(ctx context.Context, account *model.Account) error {
	if account == nil {
		return ErrInvalidAccount
	}

	hasWallet := account.WalletID != nil
	hasCode := account.Code != nil

	if hasWallet == hasCode {
		return ErrInvalidAccount
	}

	if hasWallet {
		if *account.WalletID == uuid.Nil {
			return ErrInvalidAccount
		}

		if account.AccountType != model.AccountTypeLiability {
			return ErrInvalidAccount
		}
	}

	if hasCode {
		code := strings.TrimSpace(*account.Code)

		if code == "" {
			return ErrInvalidAccount
		}

		account.Code = &code
	}

	if !currencyPattern.MatchString(account.Currency) {
		return ErrInvalidAccount
	}

	switch account.AccountType {
	case model.AccountTypeAsset,
		model.AccountTypeLiability,
		model.AccountTypeEquity,
		model.AccountTypeRevenue,
		model.AccountTypeExpense:
	default:
		return ErrInvalidAccount
	}

	if account.Status == "" {
		account.Status = model.AccountStatusActive
	}

	if account.Status != model.AccountStatusActive &&
		account.Status != model.AccountStatusClosed {
		return ErrInvalidAccount
	}

	return r.accounts.Create(ctx, account)
}

func (r *repository) FindAccountByID(ctx context.Context, accountID uuid.UUID) (model.Account, error) {
	if accountID == uuid.Nil {
		return model.Account{}, ErrInvalidAccount
	}

	return r.accounts.FindOneByID(ctx, accountID)
}

func (r *repository) FindAccountByWalletID(ctx context.Context, walletID uuid.UUID) (model.Account, error) {
	if walletID == uuid.Nil {
		return model.Account{}, ErrInvalidAccount
	}

	return r.accounts.FindOne(ctx, "wallet_id = ?", walletID)
}

func (r *repository) FindEntriesByTransactionID(ctx context.Context, transactionID uuid.UUID) ([]model.Entry, error) {
	if transactionID == uuid.Nil {
		return nil, gorm.ErrRecordNotFound
	}

	return r.entries.FindMany(
		ctx,
		"transaction_id = ?",
		transactionID,
	)
}

func (r *repository) FindTransactionByID(ctx context.Context, transactionID uuid.UUID) (model.Transaction, error) {
	if transactionID == uuid.Nil {
		return model.Transaction{}, gorm.ErrRecordNotFound
	}

	return r.transactions.FindOneByID(ctx, transactionID)
}

func (r *repository) FindTransactionByIdempotencyKey(ctx context.Context, key string) (model.Transaction, error) {
	key = strings.TrimSpace(key)

	if key == "" || len(key) > 255 {
		return model.Transaction{}, ErrInvalidIdempotencyKey
	}

	return r.transactions.FindOne(
		ctx,
		"idempotency_key = ?",
		key,
	)
}

func (r *repository) FindAccountBalance(ctx context.Context, accountID uuid.UUID) (model.AccountBalance, error) {
	if accountID == uuid.Nil {
		return model.AccountBalance{}, ErrInvalidAccount
	}

	return r.balances.FindOne(ctx, "account_id = ?", accountID)
}

func (r *repository) FindWalletBalance(ctx context.Context, walletID, userID uuid.UUID) (model.WalletBalance, error) {
	var balance model.WalletBalance

	if walletID == uuid.Nil {
		return balance, ErrInvalidWalletID
	}

	if userID == uuid.Nil {
		return balance, ErrInvalidUserID
	}

	result := r.db.WithContext(ctx).Table("wallets AS w").Select(`
		w.id AS wallet_id,
		a.id AS account_id,
		w.currency,
		b.credit_total_minor - b.debit_total_minor AS balance_minor,
		b.version,
		b.updated_at
	`).
		Joins(`
		INNER JOIN ledger_accounts AS a
			ON a.wallet_id = w.id
	`).
		Joins(`
		INNER JOIN ledger_account_balances AS b
			ON b.account_id = a.id
	`).
		Where("w.id = ?", walletID).
		Where("w.user_id = ?", userID).
		Where("w.deleted_at IS NULL").
		Take(&balance)

	if result.Error != nil {
		return balance, result.Error
	}

	return balance, nil
}

func (r *repository) FindAccountByCode(ctx context.Context, code string) (model.Account, error) {
	code = strings.TrimSpace(code)

	if code == "" {
		return model.Account{}, ErrInvalidAccount
	}

	return r.accounts.FindOne(ctx, "code = ?", code)
}
