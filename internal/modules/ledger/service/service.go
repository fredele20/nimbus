package service

import (
	"context"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
)

type Service interface {
	Post(ctx context.Context, request dto.PostingRequest) (dto.PostingResult, error)
}

type service struct {
	repo repository.PostingRepository
}

func New(repo repository.PostingRepository) Service {
	return &service{
		repo: repo,
	}
}

func (s *service) Post(ctx context.Context, request dto.PostingRequest) (dto.PostingResult, error) {
	request = request.Normalize()

	if err := request.Validate(); err != nil {
		return dto.PostingResult{}, err
	}

	return s.repo.Post(ctx, request)
}
