package repository

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrLedgerAccountNotFound    = errors.New("ledger account not found")
	ErrLedgerAccountInactive    = errors.New("ledger account is not active")
	ErrAccountCurrencyMismatch  = errors.New("ledger account currency mismatch")
	ErrWalletUnavailable        = errors.New("wallet is unavailable for posting")
	ErrInsufficientFunds        = errors.New("insufficient funds")
	ErrBalanceProjectionMissing = errors.New("ledger account balance projection missing")
	ErrIdempotencyConflict      = errors.New("idempotency key already used with a different request")
	ErrTransactionNotPosted     = errors.New("existing ledger transaction is not posted")
	ErrPostingFailed            = errors.New("ledger transaction could not be posted")
)

type PostingRepository interface {
	Post(ctx context.Context, request dto.PostingRequest) (dto.PostingResult, error)
}

type postingRepository struct {
	db           *gorm.DB
	transactions *database.Repository[model.Transaction]
	entries      *database.Repository[model.Entry]
}

func NewPostingRepository(db *gorm.DB) PostingRepository {
	return &postingRepository{
		db:           db,
		transactions: database.NewRepository[model.Transaction](db),
		entries:      database.NewRepository[model.Entry](db),
	}
}

func (r *postingRepository) Post(ctx context.Context, request dto.PostingRequest) (dto.PostingResult, error) {
	request = request.Normalize()

	if err := request.Validate(); err != nil {
		return dto.PostingResult{}, err
	}

	var result dto.PostingResult

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		transaction, newlyCreated, err := r.claimTransaction(ctx, tx, request)
		if err != nil {
			return err
		}

		if !newlyCreated {
			replayed, err := r.replayTransaction(ctx, tx, transaction, request)
			if err != nil {
				return err
			}

			result = replayed

			return nil
		}

		accountIDs := collectAccountIDs(request.Entries)

		accounts, err := r.lockAccounts(ctx, tx, accountIDs)
		if err != nil {
			return err
		}

		balances, err := r.lockBalances(ctx, tx, accountIDs)
		if err != nil {
			return err
		}

		if err := validatePostingAccounts(request.Entries, accounts, balances); err != nil {
			return err
		}

		entries := make([]*model.Entry, 0, len(request.Entries))

		for _, item := range request.Entries {
			entries = append(entries, &model.Entry{
				TransactionID: transaction.ID,
				AccountID:     item.AccountID,
				Direction:     item.Direction,
				AmountMinor:   item.AmountMinor,
				Currency:      item.Currency,
			})
		}

		if err := r.entries.WithTrx(tx).CreateMany(ctx, entries...); err != nil {
			return err
		}

		postedAt := time.Now().UTC()

		update := tx.WithContext(ctx).
			Model(&model.Transaction{}).
			Where("id = ?", transaction.ID).
			Where("status = ?", model.TransactionStatusPending).
			Updates(map[string]any{
				"status":    model.TransactionStatusPosted,
				"posted_at": postedAt,
			})
		if update.Error != nil {
			return update.Error
		}

		if update.RowsAffected != 1 {
			return ErrPostingFailed
		}

		postedTransaction, err := r.transactions.WithTrx(tx).FindOneByID(ctx, transaction.ID)
		if err != nil {
			return err
		}

		postedEntries, err := r.entries.WithTrx(tx).FindMany(ctx, "transaction_id = ?", transaction.ID)
		if err != nil {
			return err
		}

		result = dto.PostingResult{
			Transaction: postedTransaction,
			Entries:     postedEntries,
			Replayed:    false,
		}

		return nil
	},
	)

	if err != nil {
		return dto.PostingResult{}, err
	}

	return result, nil
}

func (r *postingRepository) claimTransaction(ctx context.Context, tx *gorm.DB, request dto.PostingRequest) (model.Transaction, bool, error) {
	transaction := model.Transaction{
		IdempotencyKey:  request.IdempotencyKey,
		TransactionType: request.TransactionType,
		Reference:       request.Reference,
		Status:          model.TransactionStatusPending,
	}

	result := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "idempotency_key"},
		},
		DoNothing: true,
	}).Create(&transaction)

	if result.Error != nil {
		return model.Transaction{}, false, result.Error
	}

	if result.RowsAffected == 1 {
		return transaction, true, nil
	}

	existing, err := r.transactions.WithTrx(tx).FindOne(ctx, "idempotency_key = ?", request.IdempotencyKey)
	if err != nil {
		return model.Transaction{}, false, err
	}

	return existing, false, nil
}

func (r *postingRepository) replayTransaction(ctx context.Context, tx *gorm.DB, transaction model.Transaction, request dto.PostingRequest) (dto.PostingResult, error) {
	if transaction.Status != model.TransactionStatusPosted {
		return dto.PostingResult{}, ErrTransactionNotPosted
	}

	entries, err := r.entries.WithTrx(tx).FindMany(ctx, "transaction_id = ?", transaction.ID)
	if err != nil {
		return dto.PostingResult{}, err
	}

	if transaction.TransactionType != request.TransactionType ||
		!equalReferences(transaction.Reference, request.Reference) ||
		!equalPostingEntries(entries, request.Entries) {
		return dto.PostingResult{}, ErrIdempotencyConflict
	}

	return dto.PostingResult{
		Transaction: transaction,
		Entries:     entries,
		Replayed:    true,
	}, nil
}

func collectAccountIDs(entries []dto.PostingEntry) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{})

	for _, entry := range entries {
		seen[entry.AccountID] = struct{}{}
	}

	ids := make([]uuid.UUID, 0, len(seen))

	for id := range seen {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return ids[i].String() < ids[j].String()
	})

	return ids
}

func (r *postingRepository) lockAccounts(ctx context.Context, tx *gorm.DB, accountIDs []uuid.UUID) (map[uuid.UUID]model.Account, error) {
	var discovered []model.Account

	err := tx.WithContext(ctx).Where("id IN ?", accountIDs).Find(&discovered).Error
	if err != nil {
		return nil, err
	}

	if len(discovered) != len(accountIDs) {
		return nil, ErrLedgerAccountNotFound
	}

	walletIDs := make([]uuid.UUID, 0)

	for _, account := range discovered {
		if account.WalletID != nil {
			walletIDs = append(walletIDs, *account.WalletID)
		}
	}

	// Wallets are locked before ledger accounts.
	// Other financial workflows must follow this order.
	if len(walletIDs) > 0 {
		var wallets []walletModel.Wallet

		err := tx.WithContext(ctx).Clauses(clause.Locking{
			Strength: "UPDATE",
		}).Where("id IN ?", walletIDs).Order("id ASC").Find(&wallets).Error
		if err != nil {
			return nil, err
		}

		if len(wallets) != len(walletIDs) {
			return nil, ErrWalletUnavailable
		}

		for _, wallet := range wallets {
			if wallet.Status != walletModel.WalletStatusActive {
				return nil, ErrWalletUnavailable
			}
		}
	}

	var locked []model.Account

	err = tx.WithContext(ctx).Clauses(clause.Locking{
		Strength: "UPDATE",
	}).Where("id IN ?", accountIDs).Order("id ASC").Find(&locked).Error
	if err != nil {
		return nil, err
	}

	if len(locked) != len(accountIDs) {
		return nil, ErrLedgerAccountNotFound
	}

	accounts := make(map[uuid.UUID]model.Account, len(locked))

	for _, account := range locked {
		if account.Status != model.AccountStatusActive {
			return nil, ErrLedgerAccountInactive
		}

		accounts[account.ID] = account
	}

	return accounts, nil
}

func (r *postingRepository) lockBalances(ctx context.Context, tx *gorm.DB, accountIDs []uuid.UUID) (map[uuid.UUID]model.AccountBalance, error) {
	var locked []model.AccountBalance

	err := tx.WithContext(ctx).Clauses(clause.Locking{
		Strength: "UPDATE",
	}).Where("account_id IN ?", accountIDs).Order("account_id ASC").Find(&locked).Error
	if err != nil {
		return nil, err
	}

	if len(locked) != len(accountIDs) {
		return nil, ErrBalanceProjectionMissing
	}

	balances := make(map[uuid.UUID]model.AccountBalance, len(locked))

	for _, balance := range locked {
		balances[balance.AccountID] = balance
	}

	return balances, nil
}

func validatePostingAccounts(entries []dto.PostingEntry, accounts map[uuid.UUID]model.Account, balances map[uuid.UUID]model.AccountBalance) error {
	type accountDelta struct {
		debit  decimal.Decimal
		credit decimal.Decimal
	}

	deltas := make(map[uuid.UUID]accountDelta)

	for _, entry := range entries {
		account, found := accounts[entry.AccountID]
		if !found {
			return ErrLedgerAccountNotFound
		}

		if account.Currency != entry.Currency {
			return ErrAccountCurrencyMismatch
		}

		delta := deltas[entry.AccountID]
		amount := decimal.NewFromInt(entry.AmountMinor)

		switch entry.Direction {
		case model.EntryDirectionDebit:
			delta.debit = delta.debit.Add(amount)

		case model.EntryDirectionCredit:
			delta.credit = delta.credit.Add(amount)

		default:
			return dto.ErrInvalidPostingEntry
		}

		deltas[entry.AccountID] = delta
	}

	for accountID, delta := range deltas {
		account := accounts[accountID]

		balance, found := balances[accountID]

		if !found {
			return ErrBalanceProjectionMissing
		}

		// Platform accounts can have different balance
		// policies. For now, overdraft prevention applies
		// specifically to customer wallet accounts.
		if account.WalletID == nil {
			continue
		}

		currentBalance, err := balance.Balance(account.AccountType)
		if err != nil {
			return err
		}

		projectedBalance := currentBalance.Add(delta.credit).Sub(delta.debit)
		if projectedBalance.IsNegative() {
			return ErrInsufficientFunds
		}
	}

	return nil
}

func equalReferences(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}

func equalPostingEntries(existing []model.Entry, requested []dto.PostingEntry) bool {
	if len(existing) != len(requested) {
		return false
	}

	counts := make(map[dto.PostingEntry]int)

	for _, entry := range existing {
		key := dto.PostingEntry{
			AccountID:   entry.AccountID,
			Direction:   entry.Direction,
			AmountMinor: entry.AmountMinor,
			Currency:    entry.Currency,
		}

		counts[key]++
	}

	for _, entry := range requested {
		if counts[entry] == 0 {
			return false
		}

		counts[entry]--
	}

	return true
}
