package service

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/fredele20/nimbus/internal/modules/transaction/dto"
	"github.com/fredele20/nimbus/internal/modules/transaction/repository"
	"github.com/google/uuid"
)

var ErrInvalidFilter = errors.New("invalid transaction filter")

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

type service struct {
	repo repository.Repository
}

type Service interface {
	List(ctx context.Context, userID uuid.UUID, filter dto.ListFilter) (dto.TransactionListResponse, error)
	FindByID(ctx context.Context, userID, transactionID uuid.UUID) (dto.Transaction, error)
}

func New(repo repository.Repository) Service {
	return &service{repo: repo}
}

func (s *service) List(ctx context.Context, userID uuid.UUID, filter dto.ListFilter) (dto.TransactionListResponse, error) {
	if userID == uuid.Nil {
		return dto.TransactionListResponse{}, ErrInvalidFilter
	}

	filter, err := normalizeFilter(filter)
	if err != nil {
		return dto.TransactionListResponse{}, err
	}

	items, total, err := s.repo.List(ctx, userID, filter)
	if err != nil {
		return dto.TransactionListResponse{}, err
	}

	return dto.TransactionListResponse{
		Items: items,
		Pagination: dto.Pagination{
			Limit:   filter.Limit,
			Offset:  filter.Offset,
			Total:   total,
			HasMore: int64(filter.Offset+len(items)) < total,
		},
	}, nil
}

func (s *service) FindByID(ctx context.Context, userID, transactionID uuid.UUID) (dto.Transaction, error) {
	if userID == uuid.Nil || transactionID == uuid.Nil {
		return dto.Transaction{}, ErrInvalidFilter
	}

	return s.repo.FindByID(ctx, userID, transactionID)
}

func normalizeFilter(filter dto.ListFilter) (dto.ListFilter, error) {
	if filter.Limit == 0 {
		filter.Limit = DefaultPageSize
	}

	if filter.Limit < 1 || filter.Limit > MaxPageSize {
		return dto.ListFilter{}, ErrInvalidFilter
	}

	if filter.Offset < 0 {
		return dto.ListFilter{}, ErrInvalidFilter
	}

	filter.Type = strings.TrimSpace(filter.Type)
	filter.Currency = strings.ToUpper(strings.TrimSpace(filter.Currency))

	if len(filter.Type) > 50 {
		return dto.ListFilter{}, ErrInvalidFilter
	}

	if filter.Currency != "" {
		if len(filter.Currency) != 3 {
			return dto.ListFilter{}, ErrInvalidFilter
		}

		for _, character := range filter.Currency {
			if !unicode.IsLetter(character) || !unicode.IsUpper(character) {
				return dto.ListFilter{}, ErrInvalidFilter
			}
		}
	}

	if filter.From != nil && filter.To != nil {
		if filter.From.After(*filter.To) {
			return dto.ListFilter{}, ErrInvalidFilter
		}
	}

	if filter.From != nil {
		utc := filter.From.UTC()
		filter.From = &utc
	}

	if filter.To != nil {
		utc := filter.To.UTC()
		filter.To = &utc
	}

	return filter, nil
}
