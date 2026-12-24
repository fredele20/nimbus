package repository_test

import (
	"context"
	"testing"

	ledgerDTO "github.com/fredele20/nimbus/internal/modules/ledger/dto"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	transactionDTO "github.com/fredele20/nimbus/internal/modules/transaction/dto"
	transactionRepository "github.com/fredele20/nimbus/internal/modules/transaction/repository"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"
	"github.com/fredele20/nimbus/internal/platform/testdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type TransactionRepositorySuite struct {
	suite.Suite

	db          *gorm.DB
	repo        transactionRepository.Repository
	ledgerRepo  ledgerRepository.Repository
	postingRepo ledgerRepository.PostingRepository
	walletRepo  walletRepository.Repository
	ctx         context.Context
}

func TestTransactionRepositorySuite(t *testing.T) {
	suite.Run(t, new(TransactionRepositorySuite))
}

func (s *TransactionRepositorySuite) SetupSuite() {
	s.db = testdb.NewPostgres(s.T())
	s.repo = transactionRepository.New(s.db)
	s.ledgerRepo = ledgerRepository.New(s.db)
	s.postingRepo = ledgerRepository.NewPostingRepository(s.db)
	s.walletRepo = walletRepository.New(s.db)
	s.ctx = context.Background()
}

func (s *TransactionRepositorySuite) SetupTest() {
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

func (s *TransactionRepositorySuite) createUser() uuid.UUID {
	s.T().Helper()

	userID := uuid.New()

	err := s.db.Exec(`
		INSERT INTO users (
			id,
			first_name,
			last_name,
			email,
			password
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		userID,
		"Transaction",
		"Tester",
		userID.String()+"@example.com",
		"hashed-password",
	).Error

	s.Require().NoError(err)

	return userID
}

func (s *TransactionRepositorySuite) createWallet(userID uuid.UUID) (walletModel.Wallet, ledgerModel.Account) {
	s.T().Helper()

	wallet := walletModel.Wallet{
		UserID:   userID,
		Currency: "NGN",
	}

	s.Require().NoError(s.walletRepo.Create(s.ctx, &wallet))
	s.Require().NotEqual(uuid.Nil, wallet.ID)

	var account ledgerModel.Account

	s.Require().NoError(
		s.db.Raw(`
			SELECT id, wallet_id, account_type, currency, status
			FROM ledger_accounts
			WHERE wallet_id = ?
		`, wallet.ID).Scan(&account).Error,
	)

	s.Require().NotEqual(uuid.Nil, account.ID)

	return wallet, account
}

func (s *TransactionRepositorySuite) createSettlementAccount() ledgerModel.Account {
	s.T().Helper()

	code := "TEST_SETTLEMENT_" + uuid.NewString()

	account := ledgerModel.Account{
		Code:        &code,
		AccountType: ledgerModel.AccountTypeAsset,
		Currency:    "NGN",
		Status:      ledgerModel.AccountStatusActive,
	}

	s.Require().NoError(s.ledgerRepo.CreateAccount(s.ctx, &account))
	s.Require().NotEqual(uuid.Nil, account.ID)

	return account
}

func (s *TransactionRepositorySuite) post(
	transactionType string,
	debitAccountID uuid.UUID,
	creditAccountID uuid.UUID,
	amount int64,
) uuid.UUID {
	s.T().Helper()

	request := ledgerDTO.PostingRequest{
		IdempotencyKey:  uuid.NewString(),
		TransactionType: transactionType,
		Entries: []ledgerDTO.PostingEntry{
			{
				AccountID:   debitAccountID,
				Direction:   ledgerModel.EntryDirectionDebit,
				AmountMinor: amount,
				Currency:    "NGN",
			},
			{
				AccountID:   creditAccountID,
				Direction:   ledgerModel.EntryDirectionCredit,
				AmountMinor: amount,
				Currency:    "NGN",
			},
		},
	}

	result, err := s.postingRepo.Post(s.ctx, request)

	s.Require().NoError(err)
	s.Require().NotEqual(uuid.Nil, result.Transaction.ID)
	s.Require().Equal(
		ledgerModel.TransactionStatusPosted,
		result.Transaction.Status,
	)

	return result.Transaction.ID
}

func (s *TransactionRepositorySuite) fundWallet(accountID uuid.UUID, amount int64) uuid.UUID {
	s.T().Helper()

	settlement := s.createSettlementAccount()

	return s.post(
		"wallet_funding",
		settlement.ID,
		accountID,
		amount,
	)
}

func (s *TransactionRepositorySuite) findTransaction(transactions []transactionDTO.Transaction, transactionID uuid.UUID) (transactionDTO.Transaction, bool) {
	s.T().Helper()

	for _, transaction := range transactions {
		if transaction.ID == transactionID {
			return transaction, true
		}
	}

	return transactionDTO.Transaction{}, false
}

func (s *TransactionRepositorySuite) TestListScopesTransactionsAndMovementsToUser() {
	userA := s.createUser()
	userB := s.createUser()

	walletA, accountA := s.createWallet(userA)
	walletB, accountB := s.createWallet(userB)

	fundingA := s.fundWallet(accountA.ID, 100000)
	fundingB := s.fundWallet(accountB.ID, 200000)

	transferID := s.post(
		"internal_transfer",
		accountA.ID,
		accountB.ID,
		30000,
	)

	resultA, totalA, err := s.repo.List(
		s.ctx,
		userA,
		transactionDTO.ListFilter{Limit: 20},
	)

	s.Require().NoError(err)
	s.Require().Equal(int64(2), totalA)
	s.Require().Len(resultA, 2)

	_, foundFundingA := s.findTransaction(resultA, fundingA)
	_, foundFundingB := s.findTransaction(resultA, fundingB)

	s.Require().True(foundFundingA)
	s.Require().False(foundFundingB)

	transferA, found := s.findTransaction(resultA, transferID)

	s.Require().True(found)
	s.Require().Len(transferA.Movement, 1)
	s.Require().Equal(walletA.ID, transferA.Movement[0].Wallet)
	s.Require().Equal("debit", transferA.Movement[0].Direction)
	s.Require().Equal(int64(30000), transferA.Movement[0].AmountMinor)

	resultB, totalB, err := s.repo.List(
		s.ctx,
		userB,
		transactionDTO.ListFilter{Limit: 20},
	)

	s.Require().NoError(err)
	s.Require().Equal(int64(2), totalB)
	s.Require().Len(resultB, 2)

	_, foundFundingA = s.findTransaction(resultB, fundingA)
	_, foundFundingB = s.findTransaction(resultB, fundingB)

	s.Require().False(foundFundingA)
	s.Require().True(foundFundingB)

	transferB, found := s.findTransaction(resultB, transferID)

	s.Require().True(found)
	s.Require().Len(transferB.Movement, 1)
	s.Require().Equal(walletB.ID, transferB.Movement[0].Wallet)
	s.Require().Equal("credit", transferB.Movement[0].Direction)
	s.Require().Equal(int64(30000), transferB.Movement[0].AmountMinor)
}

func (s *TransactionRepositorySuite) TestListAppliesFiltersAndPagination() {
	userID := s.createUser()
	wallet, account := s.createWallet(userID)

	s.fundWallet(account.ID, 10000)
	s.fundWallet(account.ID, 20000)
	s.fundWallet(account.ID, 30000)

	transactions, total, err := s.repo.List(
		s.ctx,
		userID,
		transactionDTO.ListFilter{
			Limit:    2,
			Offset:   1,
			Type:     "wallet_funding",
			Currency: "NGN",
		},
	)

	s.Require().NoError(err)
	s.Require().Equal(int64(3), total)
	s.Require().Len(transactions, 2)

	for _, transaction := range transactions {
		s.Require().Equal("wallet_funding", transaction.Type)
		s.Require().Equal("posted", transaction.Status)
		s.Require().NotNil(transaction.PostedAt)
		s.Require().NotEmpty(transaction.Movement)

		for _, movement := range transaction.Movement {
			s.Require().Equal("NGN", movement.Currency)
			s.Require().Equal(wallet.ID, movement.Wallet)
		}
	}
}

func (s *TransactionRepositorySuite) TestFindByIDEnforcesOwnership() {
	ownerID := s.createUser()
	otherUserID := s.createUser()

	ownerWallet, ownerAccount := s.createWallet(ownerID)
	transactionID := s.fundWallet(ownerAccount.ID, 100000)

	found, err := s.repo.FindByID(s.ctx, ownerID, transactionID)

	s.Require().NoError(err)
	s.Require().Equal(transactionID, found.ID)
	s.Require().Equal("wallet_funding", found.Type)
	s.Require().Equal("posted", found.Status)
	s.Require().Len(found.Movement, 1)
	s.Require().Equal(ownerWallet.ID, found.Movement[0].Wallet)

	_, err = s.repo.FindByID(s.ctx, otherUserID, transactionID)

	s.Require().ErrorIs(err, transactionRepository.ErrTransactionNotFound)

	_, err = s.repo.FindByID(s.ctx, ownerID, uuid.New())

	s.Require().ErrorIs(err, transactionRepository.ErrTransactionNotFound)
}
