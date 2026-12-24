package transaction_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fredele20/nimbus/internal/modules/auth/token"
	ledgerDTO "github.com/fredele20/nimbus/internal/modules/ledger/dto"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/fredele20/nimbus/internal/modules/transaction"
	transactionController "github.com/fredele20/nimbus/internal/modules/transaction/controller"
	transactionDTO "github.com/fredele20/nimbus/internal/modules/transaction/dto"
	transactionRepository "github.com/fredele20/nimbus/internal/modules/transaction/repository"
	transactionService "github.com/fredele20/nimbus/internal/modules/transaction/service"
	"github.com/fredele20/nimbus/internal/modules/wallet/model"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"
	"github.com/fredele20/nimbus/internal/platform/testdb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const testJWTSecret = "nimbus-transaction-integration-test-secret"

type transactionHTTPTest struct {
	t           *testing.T
	db          *gorm.DB
	router      *gin.Engine
	walletRepo  walletRepository.Repository
	ledgerRepo  ledgerRepository.Repository
	postingRepo ledgerRepository.PostingRepository
}

func newTransactionHTTPTest(t *testing.T) *transactionHTTPTest {
	t.Helper()

	db := testdb.NewPostgres(t)

	gin.SetMode(gin.TestMode)

	router := gin.New()
	v1 := router.Group("/api/v1")

	repo := transactionRepository.New(db)
	controller := transactionController.NewController(
		transactionService.New(repo),
	)

	transaction.RegisterRoutes(v1, controller, testJWTSecret, db)

	return &transactionHTTPTest{
		t:           t,
		db:          db,
		router:      router,
		walletRepo:  walletRepository.New(db),
		ledgerRepo:  ledgerRepository.New(db),
		postingRepo: ledgerRepository.NewPostingRepository(db),
	}
}

func (s *transactionHTTPTest) createUser(role, status string) uuid.UUID {
	s.t.Helper()

	userID := uuid.New()

	err := s.db.Exec(`
		INSERT INTO users (
			id,
			first_name,
			last_name,
			email,
			password,
			role,
			status
		)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`,
		userID,
		"Transaction",
		"HTTP Tester",
		userID.String()+"@example.com",
		"hashed-password",
		role,
		status,
	).Error

	require.NoError(s.t, err)

	return userID
}

func (s *transactionHTTPTest) createWallet(userID uuid.UUID) (model.Wallet, ledgerModel.Account) {
	s.t.Helper()

	wallet := model.Wallet{
		UserID:   userID,
		Currency: "NGN",
	}

	require.NoError(
		s.t,
		s.walletRepo.Create(context.Background(), &wallet),
	)

	var account ledgerModel.Account

	require.NoError(
		s.t,
		s.db.Raw(`
			SELECT id, wallet_id, account_type, currency, status
			FROM ledger_accounts
			WHERE wallet_id = ?
		`, wallet.ID).Scan(&account).Error,
	)

	require.NotEqual(s.t, uuid.Nil, account.ID)

	return wallet, account
}

func (s *transactionHTTPTest) createSettlementAccount() ledgerModel.Account {
	s.t.Helper()

	code := "TEST_SETTLEMENT_" + uuid.NewString()

	account := ledgerModel.Account{
		Code:        &code,
		AccountType: ledgerModel.AccountTypeAsset,
		Currency:    "NGN",
		Status:      ledgerModel.AccountStatusActive,
	}

	require.NoError(
		s.t,
		s.ledgerRepo.CreateAccount(context.Background(), &account),
	)

	return account
}

func (s *transactionHTTPTest) fundWallet(accountID uuid.UUID, amount int64) uuid.UUID {
	s.t.Helper()

	settlement := s.createSettlementAccount()

	result, err := s.postingRepo.Post(
		context.Background(),
		ledgerDTO.PostingRequest{
			IdempotencyKey:  uuid.NewString(),
			TransactionType: "wallet_funding",
			Entries: []ledgerDTO.PostingEntry{
				{
					AccountID:   settlement.ID,
					Direction:   ledgerModel.EntryDirectionDebit,
					AmountMinor: amount,
					Currency:    "NGN",
				},
				{
					AccountID:   accountID,
					Direction:   ledgerModel.EntryDirectionCredit,
					AmountMinor: amount,
					Currency:    "NGN",
				},
			},
		},
	)

	require.NoError(s.t, err)
	require.NotEqual(s.t, uuid.Nil, result.Transaction.ID)
	require.Equal(
		s.t,
		ledgerModel.TransactionStatusPosted,
		result.Transaction.Status,
	)

	return result.Transaction.ID
}

func (s *transactionHTTPTest) postTransfer(
	debitAccountID uuid.UUID,
	creditAccountID uuid.UUID,
	amount int64,
) uuid.UUID {
	s.t.Helper()

	result, err := s.postingRepo.Post(
		context.Background(),
		ledgerDTO.PostingRequest{
			IdempotencyKey:  uuid.NewString(),
			TransactionType: "internal_transfer",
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
		},
	)

	require.NoError(s.t, err)
	require.NotEqual(s.t, uuid.Nil, result.Transaction.ID)

	return result.Transaction.ID
}

func (s *transactionHTTPTest) accessToken(userID uuid.UUID) string {
	s.t.Helper()

	value, err := token.New(testJWTSecret).GenerateAccessToken(userID.String())

	require.NoError(s.t, err)

	return value
}

func (s *transactionHTTPTest) request(
	method string,
	path string,
	userID uuid.UUID,
) *httptest.ResponseRecorder {
	s.t.Helper()

	req := httptest.NewRequest(method, path, bytes.NewBuffer(nil))

	if userID != uuid.Nil {
		req.Header.Set("Authorization", "Bearer "+s.accessToken(userID))
	}

	recorder := httptest.NewRecorder()
	s.router.ServeHTTP(recorder, req)

	return recorder
}

type transactionHTTPResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		Items      []transactionDTO.Transaction `json:"items"`
		Pagination transactionDTO.Pagination    `json:"pagination"`
	} `json:"data"`
}

type transactionDetailHTTPResponse struct {
	Success bool                       `json:"success"`
	Message string                     `json:"message"`
	Data    transactionDTO.Transaction `json:"data"`
}

func TestTransactionHTTPAuthentication(t *testing.T) {
	s := newTransactionHTTPTest(t)

	t.Run("missing JWT", func(t *testing.T) {
		res := s.request(http.MethodGet, "/api/v1/transactions", uuid.Nil)

		require.Equal(t, http.StatusUnauthorized, res.Code)
	})

	t.Run("invalid JWT", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/api/v1/transactions",
			nil,
		)
		req.Header.Set("Authorization", "Bearer invalid-token")

		recorder := httptest.NewRecorder()
		s.router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	})

	t.Run("suspended user", func(t *testing.T) {
		userID := s.createUser("customer", "suspended")

		res := s.request(
			http.MethodGet,
			"/api/v1/transactions",
			userID,
		)

		require.Equal(t, http.StatusForbidden, res.Code)
	})
}

func TestTransactionHTTPList(t *testing.T) {
	s := newTransactionHTTPTest(t)

	userA := s.createUser("customer", "active")
	userB := s.createUser("customer", "active")

	walletA, accountA := s.createWallet(userA)
	_, accountB := s.createWallet(userB)

	fundingA := s.fundWallet(accountA.ID, 100000)
	fundingB := s.fundWallet(accountB.ID, 200000)

	transferID := s.postTransfer(accountA.ID, accountB.ID, 30000)

	t.Run("lists only the authenticated user's transactions", func(t *testing.T) {
		res := s.request(
			http.MethodGet,
			"/api/v1/transactions",
			userA,
		)

		require.Equal(t, http.StatusOK, res.Code)

		var body transactionHTTPResponse
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))

		require.True(t, body.Success)
		require.Len(t, body.Data.Items, 2)
		require.Equal(t, int64(2), body.Data.Pagination.Total)
		require.Equal(t, 20, body.Data.Pagination.Limit)
		require.Equal(t, 0, body.Data.Pagination.Offset)
		require.False(t, body.Data.Pagination.HasMore)

		foundFunding := false
		foundTransfer := false

		for _, item := range body.Data.Items {
			require.Equal(t, "posted", item.Status)

			switch item.ID {
			case fundingA:
				foundFunding = true
			case transferID:
				foundTransfer = true
				require.Len(t, item.Movement, 1)
				require.Equal(t, walletA.ID, item.Movement[0].Wallet)
				require.Equal(t, "debit", item.Movement[0].Direction)
				require.Equal(t, int64(30000), item.Movement[0].AmountMinor)
			case fundingB:
				t.Fatal("user A must not see user B's funding transaction")
			}
		}

		require.True(t, foundFunding)
		require.True(t, foundTransfer)
	})

	t.Run("filters by transaction type and currency", func(t *testing.T) {
		res := s.request(
			http.MethodGet,
			"/api/v1/transactions?type=wallet_funding&currency=ngn",
			userA,
		)

		require.Equal(t, http.StatusOK, res.Code)

		var body transactionHTTPResponse
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))

		require.Len(t, body.Data.Items, 1)
		require.Equal(t, fundingA, body.Data.Items[0].ID)
		require.Equal(t, "wallet_funding", body.Data.Items[0].Type)
	})

	t.Run("applies pagination", func(t *testing.T) {
		res := s.request(
			http.MethodGet,
			"/api/v1/transactions?limit=1&offset=0",
			userA,
		)

		require.Equal(t, http.StatusOK, res.Code)

		var body transactionHTTPResponse
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))

		require.Len(t, body.Data.Items, 1)
		require.Equal(t, 1, body.Data.Pagination.Limit)
		require.Equal(t, 0, body.Data.Pagination.Offset)
		require.Equal(t, int64(2), body.Data.Pagination.Total)
		require.True(t, body.Data.Pagination.HasMore)
	})
}

func TestTransactionHTTPDetail(t *testing.T) {
	s := newTransactionHTTPTest(t)

	ownerID := s.createUser("customer", "active")
	otherUserID := s.createUser("customer", "active")

	_, account := s.createWallet(ownerID)
	transactionID := s.fundWallet(account.ID, 100000)

	path := "/api/v1/transactions/" + transactionID.String()

	t.Run("owner can retrieve transaction", func(t *testing.T) {
		res := s.request(http.MethodGet, path, ownerID)

		require.Equal(t, http.StatusOK, res.Code)

		var body transactionDetailHTTPResponse
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))

		require.True(t, body.Success)
		require.Equal(t, transactionID, body.Data.ID)
		require.Equal(t, "wallet_funding", body.Data.Type)
		require.Equal(t, "posted", body.Data.Status)
		require.Len(t, body.Data.Movement, 1)
	})

	t.Run("another user receives not found", func(t *testing.T) {
		res := s.request(http.MethodGet, path, otherUserID)

		require.Equal(t, http.StatusNotFound, res.Code)
	})

	t.Run("unknown transaction receives not found", func(t *testing.T) {
		unknownPath := "/api/v1/transactions/" + uuid.NewString()

		res := s.request(http.MethodGet, unknownPath, ownerID)

		require.Equal(t, http.StatusNotFound, res.Code)
	})

	t.Run("invalid transaction ID returns bad request", func(t *testing.T) {
		res := s.request(
			http.MethodGet,
			"/api/v1/transactions/not-a-uuid",
			ownerID,
		)

		require.Equal(t, http.StatusBadRequest, res.Code)
	})
}

func TestTransactionHTTPInvalidFilters(t *testing.T) {
	s := newTransactionHTTPTest(t)

	userID := s.createUser("customer", "active")

	tests := []struct {
		name string
		path string
	}{
		{
			name: "non-numeric limit",
			path: "/api/v1/transactions?limit=abc",
		},
		{
			name: "limit exceeds maximum",
			path: "/api/v1/transactions?limit=101",
		},
		{
			name: "negative offset",
			path: "/api/v1/transactions?offset=-1",
		},
		{
			name: "invalid currency",
			path: "/api/v1/transactions?currency=NG",
		},
		{
			name: "invalid date",
			path: "/api/v1/transactions?from=not-a-date",
		},
		{
			name: "from is after to",
			path: "/api/v1/transactions?from=2026-12-20T00:00:00Z&to=2026-12-10T00:00:00Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := s.request(http.MethodGet, tt.path, userID)

			require.Equal(t, http.StatusBadRequest, res.Code)
		})
	}
}
