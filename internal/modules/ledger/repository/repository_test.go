package repository_test

import (
	"context"
	"errors"
	"testing"

	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"
	"github.com/fredele20/nimbus/internal/platform/testdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type LedgerRepositorySuite struct {
	suite.Suite

	db                    *gorm.DB
	repo                  repository.Repository
	walletRepo            walletRepository.Repository
	postingRepo           repository.PostingRepository
	reconciliationRepo    repository.ReconciliationRepository
	reconciliationRunRepo repository.ReconciliationRunRepository
	ctx                   context.Context
}

func TestLedgerRepositorySuite(t *testing.T) {
	suite.Run(t, new(LedgerRepositorySuite))
}

func (s *LedgerRepositorySuite) SetupSuite() {
	s.db = testdb.NewPostgres(s.T())
	s.repo = repository.New(s.db)
	s.walletRepo = walletRepository.New(s.db)
	s.postingRepo = repository.NewPostingRepository(s.db)
	s.reconciliationRepo = repository.NewReconciliationRepository(s.db)
	s.reconciliationRunRepo = repository.NewReconciliationRunRepository(s.db)
	s.ctx = context.Background()
}

func (s *LedgerRepositorySuite) SetupTest() {
	s.Require().NoError(
		s.db.Exec(`
			TRUNCATE TABLE
				ledger_reconciliation_discrepancies,
				ledger_reconciliation_runs,
				ledger_entries,
				ledger_transactions,
				ledger_accounts,
				wallets,
				users
			CASCADE
		`).Error,
	)
}

func (s *LedgerRepositorySuite) createUser() uuid.UUID {
	userID := uuid.New()

	err := s.db.Exec(`
		INSERT INTO users (
			id, first_name, last_name, email, password
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		userID,
		"Ledger",
		"Tester",
		userID.String()+"@example.com",
		"hashed-password",
	).Error

	s.Require().NoError(err)

	return userID
}

func (s *LedgerRepositorySuite) createWallet(userID uuid.UUID, currency string) (walletModel.Wallet, ledgerModel.Account) {
	wallet := walletModel.Wallet{
		UserID:   userID,
		Currency: currency,
	}

	err := s.walletRepo.Create(s.ctx, &wallet)

	s.Require().NoError(err)
	s.Require().NotEqual(uuid.Nil, wallet.ID)

	var account ledgerModel.Account
	err = s.db.Raw(`
		SELECT id, wallet_id, account_type, currency, status
		FROM ledger_accounts
		WHERE wallet_id = ?
	`, wallet.ID).Scan(&account).Error

	return wallet, account
}

func (s *LedgerRepositorySuite) createPlatformAccount(code string, currency string, accountType ledgerModel.AccountType) ledgerModel.Account {
	account := ledgerModel.Account{
		Code:        &code,
		AccountType: accountType,
		Currency:    currency,
		Status:      ledgerModel.AccountStatusActive,
	}

	err := s.repo.CreateAccount(s.ctx, &account)

	s.Require().NoError(err)
	s.Require().NotEqual(uuid.Nil, account.ID)

	return account
}

func (s *LedgerRepositorySuite) createWalletAccount(walletID uuid.UUID, currency string) ledgerModel.Account {
	account := ledgerModel.Account{
		WalletID:    &walletID,
		AccountType: ledgerModel.AccountTypeLiability,
		Currency:    currency,
		Status:      ledgerModel.AccountStatusActive,
	}

	err := s.repo.CreateAccount(s.ctx, &account)

	s.Require().NoError(err)
	s.Require().NotEqual(uuid.Nil, account.ID)

	return account
}

func (s *LedgerRepositorySuite) createTransaction(key string) ledgerModel.Transaction {
	transaction := ledgerModel.Transaction{
		IdempotencyKey:  key,
		TransactionType: "internal_transfer",
		Status:          ledgerModel.TransactionStatusPending,
	}

	// Test fixture only. Production journal creation must go
	// through the atomic posting repository.
	err := s.db.Create(&transaction).Error

	s.Require().NoError(err)
	s.Require().NotEqual(uuid.Nil, transaction.ID)

	return transaction
}

func (s *LedgerRepositorySuite) TestCreatePlatformAccount() {
	account := s.createPlatformAccount(
		"PLATFORM_NGN_SETTLEMENT",
		"NGN",
		ledgerModel.AccountTypeAsset,
	)

	found, err := s.repo.FindAccountByID(
		s.ctx,
		account.ID,
	)

	s.Require().NoError(err)
	s.Require().Equal(account.ID, found.ID)
	s.Require().Equal("NGN", found.Currency)
	s.Require().Equal(ledgerModel.AccountTypeAsset, found.AccountType)
	s.Require().Equal(ledgerModel.AccountStatusActive, found.Status)
	s.Require().Nil(found.WalletID)
	s.Require().NotNil(found.Code)
	s.Require().Equal("PLATFORM_NGN_SETTLEMENT", *found.Code)
}

func (s *LedgerRepositorySuite) TestCreateWalletLinkedAccount() {
	userID := s.createUser()
	wallet, account := s.createWallet(userID, "NGN")

	found, err := s.repo.FindAccountByWalletID(s.ctx, wallet.ID)

	s.Require().NoError(err)
	s.Require().Equal(account.ID, found.ID)
	s.Require().NotNil(found.WalletID)
	s.Require().Equal(wallet.ID, *found.WalletID)
	s.Require().Equal("NGN", found.Currency)
	s.Require().Equal(ledgerModel.AccountTypeLiability, found.AccountType)
}

func (s *LedgerRepositorySuite) TestDuplicateWalletAccount() {
	userID := s.createUser()
	wallet, _ := s.createWallet(userID, "NGN")

	duplicate := ledgerModel.Account{
		WalletID:    &wallet.ID,
		AccountType: ledgerModel.AccountTypeLiability,
		Currency:    "NGN",
	}

	err := s.repo.CreateAccount(s.ctx, &duplicate)

	s.Require().Error(err)
}

func (s *LedgerRepositorySuite) TestDuplicatePlatformCode() {
	s.createPlatformAccount("PLATFORM_NGN_CLEARING", "NGN", ledgerModel.AccountTypeAsset)

	code := "PLATFORM_NGN_CLEARING"

	duplicate := ledgerModel.Account{
		Code:        &code,
		AccountType: ledgerModel.AccountTypeAsset,
		Currency:    "NGN",
	}

	err := s.repo.CreateAccount(s.ctx, &duplicate)

	s.Require().Error(err)
}

func (s *LedgerRepositorySuite) TestInvalidAccountInput() {
	tests := []struct {
		name    string
		account *ledgerModel.Account
	}{
		{
			name:    "nil account",
			account: nil,
		},
		{
			name: "missing wallet and code",
			account: &ledgerModel.Account{
				AccountType: ledgerModel.AccountTypeAsset,
				Currency:    "NGN",
			},
		},
		{
			name: "both wallet and code",
			account: func() *ledgerModel.Account {
				id := uuid.New()
				code := "INVALID"

				return &ledgerModel.Account{
					WalletID:    &id,
					Code:        &code,
					AccountType: ledgerModel.AccountTypeLiability,
					Currency:    "NGN",
				}
			}(),
		},
		{
			name: "invalid currency",
			account: func() *ledgerModel.Account {
				code := "INVALID_CURRENCY"

				return &ledgerModel.Account{
					Code:        &code,
					AccountType: ledgerModel.AccountTypeAsset,
					Currency:    "ngn",
				}
			}(),
		},
		{
			name: "invalid account type",
			account: func() *ledgerModel.Account {
				code := "INVALID_TYPE"

				return &ledgerModel.Account{
					Code:        &code,
					AccountType: "unknown",
					Currency:    "NGN",
				}
			}(),
		},
		{
			name: "wallet account must be liability",
			account: func() *ledgerModel.Account {
				id := uuid.New()

				return &ledgerModel.Account{
					WalletID:    &id,
					AccountType: ledgerModel.AccountTypeAsset,
					Currency:    "NGN",
				}
			}(),
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			err := s.repo.CreateAccount(s.ctx, tt.account)

			s.Require().ErrorIs(err, repository.ErrInvalidAccount)
		})
	}
}

func (s *LedgerRepositorySuite) TestNonexistentWalletReference() {
	walletID := uuid.New()

	account := ledgerModel.Account{
		WalletID:    &walletID,
		AccountType: ledgerModel.AccountTypeLiability,
		Currency:    "NGN",
	}

	err := s.repo.CreateAccount(s.ctx, &account)

	s.Require().Error(err)
}

func (s *LedgerRepositorySuite) TestFindNonexistentAccount() {
	_, err := s.repo.FindAccountByID(s.ctx, uuid.New())

	s.Require().ErrorIs(err, gorm.ErrRecordNotFound)
}

func (s *LedgerRepositorySuite) TestFindTransactionByID() {
	transaction := s.createTransaction("transfer-001")

	found, err := s.repo.FindTransactionByID(s.ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Equal(transaction.ID, found.ID)
	s.Require().Equal("transfer-001", found.IdempotencyKey)
	s.Require().Equal(ledgerModel.TransactionStatusPending, found.Status)
}

func (s *LedgerRepositorySuite) TestFindTransactionByIdempotencyKey() {
	transaction := s.createTransaction("transfer-002")

	found, err := s.repo.FindTransactionByIdempotencyKey(s.ctx, "transfer-002")

	s.Require().NoError(err)
	s.Require().Equal(transaction.ID, found.ID)
}

func (s *LedgerRepositorySuite) TestInvalidIdempotencyKey() {
	_, err := s.repo.FindTransactionByIdempotencyKey(s.ctx, " ")

	s.Require().True(errors.Is(err, repository.ErrInvalidIdempotencyKey))
}

func (s *LedgerRepositorySuite) TestDuplicateIdempotencyKey() {
	s.createTransaction("transfer-003")

	duplicate := ledgerModel.Transaction{
		IdempotencyKey:  "transfer-003",
		TransactionType: "internal_transfer",
		Status:          ledgerModel.TransactionStatusPending,
	}

	err := s.db.Create(&duplicate).Error

	s.Require().Error(err)
}

func (s *LedgerRepositorySuite) TestFindEntriesByTransactionID() {
	account := s.createPlatformAccount("PLATFORM_NGN_TEST", "NGN", ledgerModel.AccountTypeAsset)

	transaction := s.createTransaction("transfer-004")

	entries := []ledgerModel.Entry{
		{
			TransactionID: transaction.ID,
			AccountID:     account.ID,
			Direction:     ledgerModel.EntryDirectionDebit,
			AmountMinor:   500000,
			Currency:      "NGN",
		},
		{
			TransactionID: transaction.ID,
			AccountID:     account.ID,
			Direction:     ledgerModel.EntryDirectionCredit,
			AmountMinor:   500000,
			Currency:      "NGN",
		},
	}

	// Fixture setup only. This is not a production
	// journal posting implementation.
	err := s.db.Create(&entries).Error
	s.Require().NoError(err)

	found, err := s.repo.FindEntriesByTransactionID(s.ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Len(found, 2)

	var debitCount, creditCount int

	for _, entry := range found {
		s.Require().Equal(transaction.ID, entry.TransactionID)
		s.Require().Equal(account.ID, entry.AccountID)
		s.Require().Equal(int64(500000), entry.AmountMinor)

		switch entry.Direction {
		case ledgerModel.EntryDirectionDebit:
			debitCount++
		case ledgerModel.EntryDirectionCredit:
			creditCount++
		}
	}

	s.Require().Equal(1, debitCount)
	s.Require().Equal(1, creditCount)
}

func (s *LedgerRepositorySuite) TestLedgerEntriesImmutable() {
	account := s.createPlatformAccount("PLATFORM_IMMUTABILITY_TEST", "NGN", ledgerModel.AccountTypeAsset)

	transaction := s.createTransaction("immutable-001")

	entry := ledgerModel.Entry{
		TransactionID: transaction.ID,
		AccountID:     account.ID,
		Direction:     ledgerModel.EntryDirectionDebit,
		AmountMinor:   1000,
		Currency:      "NGN",
	}

	s.Require().NoError(s.db.Create(&entry).Error)

	updateErr := s.db.Exec(`
		UPDATE ledger_entries
		SET amount_minor = ?
		WHERE id = ?
	`, 2000, entry.ID).Error

	s.Require().Error(updateErr)

	deleteErr := s.db.Exec(`
		DELETE FROM ledger_entries
		WHERE id = ?
	`, entry.ID).Error

	s.Require().Error(deleteErr)
}
