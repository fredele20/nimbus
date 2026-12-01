package dto

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalidPostingRequest = errors.New("invalid posting request")
	ErrInvalidPostingEntry   = errors.New("invalid posting entry")
	ErrUnbalancedPosting     = errors.New("ledger posting is not balanced")
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

const MaxPostingEntries = 100

func (r PostingRequest) Normalize() PostingRequest {
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	r.TransactionType = strings.TrimSpace(r.TransactionType)

	if r.Reference != nil {
		reference := strings.TrimSpace(*r.Reference)
		r.Reference = &reference
	}

	r.Entries = append([]PostingEntry(nil), r.Entries...)

	return r
}

func (r PostingRequest) Validate() error {
	if r.IdempotencyKey == "" ||
		utf8.RuneCountInString(r.IdempotencyKey) > 255 {
		return ErrInvalidPostingRequest
	}

	if r.TransactionType == "" ||
		utf8.RuneCountInString(r.TransactionType) > 50 {
		return ErrInvalidPostingRequest
	}

	if r.Reference != nil &&
		utf8.RuneCountInString(*r.Reference) > 255 {
		return ErrInvalidPostingRequest
	}

	if len(r.Entries) < 2 ||
		len(r.Entries) > MaxPostingEntries {
		return ErrInvalidPostingRequest
	}

	currencyTotals := make(map[string]decimal.Decimal)

	for _, entry := range r.Entries {
		if entry.AccountID == uuid.Nil {
			return ErrInvalidPostingEntry
		}

		if entry.AmountMinor <= 0 {
			return ErrInvalidPostingEntry
		}

		if !currencyPattern.MatchString(entry.Currency) {
			return ErrInvalidPostingEntry
		}

		amount := decimal.NewFromInt(entry.AmountMinor)

		switch entry.Direction {
		case model.EntryDirectionDebit:
			currencyTotals[entry.Currency] =
				currencyTotals[entry.Currency].Add(amount)

		case model.EntryDirectionCredit:
			currencyTotals[entry.Currency] =
				currencyTotals[entry.Currency].Sub(amount)

		default:
			return ErrInvalidPostingEntry
		}
	}

	for _, total := range currencyTotals {
		if !total.IsZero() {
			return ErrUnbalancedPosting
		}
	}

	return nil
}
