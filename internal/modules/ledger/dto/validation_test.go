package dto_test

import (
	"math"
	"strings"
	"testing"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func validRequest() dto.PostingRequest {
	return dto.PostingRequest{
		IdempotencyKey:  "posting-001",
		TransactionType: "internal_transfer",
		Entries: []dto.PostingEntry{
			{
				AccountID:   uuid.New(),
				Direction:   model.EntryDirectionDebit,
				AmountMinor: 500000,
				Currency:    "NGN",
			},
			{
				AccountID:   uuid.New(),
				Direction:   model.EntryDirectionCredit,
				AmountMinor: 500000,
				Currency:    "NGN",
			},
		},
	}
}

func TestValidPostingRequest(t *testing.T) {
	request := validRequest()

	require.NoError(t, request.Validate())
}

func TestInvalidPostingRequest(t *testing.T) {
	tests := []struct {
		name     string
		modify   func(*dto.PostingRequest)
		expected error
	}{
		{
			name: "missing idempotency key",
			modify: func(r *dto.PostingRequest) {
				r.IdempotencyKey = ""
			},
			expected: dto.ErrInvalidPostingRequest,
		},
		{
			name: "missing transaction type",
			modify: func(r *dto.PostingRequest) {
				r.TransactionType = ""
			},
			expected: dto.ErrInvalidPostingRequest,
		},
		{
			name: "invalid reference",
			modify: func(r *dto.PostingRequest) {
				reference := strings.Repeat("a", 256)
				r.Reference = &reference
			},
			expected: dto.ErrInvalidPostingRequest,
		},
		{
			name: "single entry",
			modify: func(r *dto.PostingRequest) {
				r.Entries = r.Entries[:1]
			},
			expected: dto.ErrInvalidPostingRequest,
		},
		{
			name: "zero amount",
			modify: func(r *dto.PostingRequest) {
				r.Entries[0].AmountMinor = 0
			},
			expected: dto.ErrInvalidPostingEntry,
		},
		{
			name: "negative amount",
			modify: func(r *dto.PostingRequest) {
				r.Entries[0].AmountMinor = -100
			},
			expected: dto.ErrInvalidPostingEntry,
		},
		{
			name: "missing account ID",
			modify: func(r *dto.PostingRequest) {
				r.Entries[0].AccountID = uuid.Nil
			},
			expected: dto.ErrInvalidPostingEntry,
		},
		{
			name: "invalid direction",
			modify: func(r *dto.PostingRequest) {
				r.Entries[0].Direction = "invalid"
			},
			expected: dto.ErrInvalidPostingEntry,
		},
		{
			name: "invalid currency",
			modify: func(r *dto.PostingRequest) {
				r.Entries[0].Currency = "ngn"
			},
			expected: dto.ErrInvalidPostingEntry,
		},
		{
			name: "unbalanced entries",
			modify: func(r *dto.PostingRequest) {
				r.Entries[1].AmountMinor = 400000
			},
			expected: dto.ErrUnbalancedPosting,
		},
		{
			name: "unbalanced currencies",
			modify: func(r *dto.PostingRequest) {
				r.Entries[1].Currency = "USD"
			},
			expected: dto.ErrUnbalancedPosting,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := validRequest()

			tt.modify(&request)

			require.ErrorIs(t, request.Validate(), tt.expected)
		})
	}
}

func TestNormalizePostingRequest(t *testing.T) {
	request := validRequest()

	request.IdempotencyKey = "  posting-001  "
	request.TransactionType = "  internal_transfer  "

	reference := "  reference-001  "
	request.Reference = &reference

	normalized := request.Normalize()

	require.Equal(t, "posting-001", normalized.IdempotencyKey)

	require.Equal(t, "internal_transfer", normalized.TransactionType)

	require.Equal(t, "reference-001", *normalized.Reference)

	require.NoError(t, normalized.Validate())

	normalized.Entries[0].AmountMinor = 100

	require.Equal(
		t,
		int64(500000),
		request.Entries[0].AmountMinor,
	)
}

func TestPostingValidationDoesNotOverflow(t *testing.T) {
	request := validRequest()

	request.Entries[0].AmountMinor = math.MaxInt64
	request.Entries[1].AmountMinor = math.MaxInt64

	request.Entries = append(
		request.Entries,
		request.Entries[0],
		request.Entries[1],
	)

	require.NoError(t, request.Validate())
}
