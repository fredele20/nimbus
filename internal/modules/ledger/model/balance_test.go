package model_test

import (
	"testing"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestAccountBalance(t *testing.T) {
	balance := model.AccountBalance{
		DebitTotalMinor:  decimal.NewFromInt(100000),
		CreditTotalMinor: decimal.NewFromInt(250000),
	}

	tests := []struct {
		name        string
		accountType model.AccountType
		expected    int64
	}{
		{
			name:        "asset",
			accountType: model.AccountTypeAsset,
			expected:    -150000,
		},
		{
			name:        "expense",
			accountType: model.AccountTypeExpense,
			expected:    -150000,
		},
		{
			name:        "liability",
			accountType: model.AccountTypeLiability,
			expected:    150000,
		},
		{
			name:        "revenue",
			accountType: model.AccountTypeRevenue,
			expected:    150000,
		},
		{
			name:        "equity",
			accountType: model.AccountTypeEquity,
			expected:    150000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := balance.Balance(tt.accountType)

			require.NoError(t, err)

			require.True(t, result.Equal(decimal.NewFromInt(tt.expected)),
			)
		})
	}
}

func TestAccountBalanceInvalidAccountType(t *testing.T) {
	balance := model.AccountBalance{}

	_, err := balance.Balance("invalid")

	require.ErrorIs(t, err, model.ErrInvalidAccountType)
}

func TestAccountBalanceLargeAmounts(t *testing.T) {
	balance := model.AccountBalance{
		DebitTotalMinor: decimal.RequireFromString(
			"100000000000000000000",
		),
		CreditTotalMinor: decimal.RequireFromString(
			"100000000000000500000",
		),
	}

	result, err := balance.Balance(
		model.AccountTypeLiability,
	)

	require.NoError(t, err)

	require.Equal(t, "500000", result.String())
}
