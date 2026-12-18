package controller

import (
	"errors"
	"net/http"

	authCtx "github.com/fredele20/nimbus/internal/modules/auth/context"
	ledgerPostingRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	transferDTO "github.com/fredele20/nimbus/internal/modules/transfer/dto"
	transferService "github.com/fredele20/nimbus/internal/modules/transfer/service"
	"github.com/fredele20/nimbus/internal/shared/http/response"
	"github.com/fredele20/nimbus/internal/shared/validation"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type controller struct {
	service transferService.Service
}

type ControllerInterface interface {
	Create(ctx *gin.Context)
	Lookup(ctx *gin.Context)
}

func New(service transferService.Service) ControllerInterface {
	return &controller{
		service: service,
	}
}

func (c *controller) Lookup(ctx *gin.Context) {
	var request transferDTO.LookupAccountRequest

	if err := validation.Validate(ctx, &request); err != nil {
		response.JsonBadRequestResponse(ctx, "invalid account lookup request")
		return
	}

	result, err := c.service.Lookup(ctx.Request.Context(), request)
	if err != nil {
		switch {
		case errors.Is(err, transferService.ErrInvalidAccountLookup):
			response.JsonBadRequestResponse(ctx, err.Error())

		case errors.Is(err, transferService.ErrRecipientAccountNotFound):
			response.JsonNotFoundErrorResponse(ctx, err.Error())

		default:
			response.JsonErrorResponse(ctx, "account lookup could not be completed")
		}
		return
	}

	response.JsonSuccessResponse(ctx, result, "successfully fetch account details")
}

func (c *controller) Create(ctx *gin.Context) {
	userID, err := authCtx.UserIDFromContext(ctx)
	if err != nil || userID == uuid.Nil {
		response.JsonStatusErrorResponse(ctx, http.StatusUnauthorized, "authentication required")
		return
	}

	var request transferDTO.CreateTransferRequest
	if err := validation.Validate(ctx, &request); err != nil {
		response.JsonBadRequestResponse(ctx, err.Error())
		return
	}

	result, err := c.service.Create(ctx.Request.Context(), userID, request)
	if err != nil {
		switch {
		case errors.Is(err, transferService.ErrInvalidTransfer),
			errors.Is(err, transferService.ErrSameWallet):
			response.JsonBadRequestResponse(ctx, err.Error())

		case errors.Is(err, transferService.ErrSourceWalletNotFound),
			errors.Is(err, transferService.ErrRecipientNotFound):
			response.JsonNotFoundErrorResponse(ctx, err.Error())
		case errors.Is(err, transferService.ErrCurrencyMismatch):
			response.JsonStatusErrorResponse(ctx, http.StatusUnprocessableEntity, err.Error())

		case errors.Is(err, transferService.ErrInvalidLedgerAccount),
			errors.Is(err, ledgerPostingRepository.ErrLedgerAccountNotFound),
			errors.Is(err, ledgerPostingRepository.ErrWalletUnavailable),
			errors.Is(err, ledgerPostingRepository.ErrLedgerAccountInactive),
			errors.Is(err, ledgerPostingRepository.ErrInsufficientFunds),
			errors.Is(err, ledgerPostingRepository.ErrIdempotencyConflict),
			errors.Is(err, ledgerPostingRepository.ErrTransactionNotPosted),
			errors.Is(err, ledgerPostingRepository.ErrPostingFailed):
			response.JsonStatusErrorResponse(ctx, http.StatusConflict, err.Error())

		case errors.Is(err, ledgerPostingRepository.ErrAccountCurrencyMismatch):
			response.JsonStatusErrorResponse(ctx, http.StatusUnprocessableEntity, err.Error())

		default:
			response.JsonErrorResponse(ctx, "transfer could not be completed")
		}
		return
	}

	response.JsonCreatedResponse(ctx, result, "transfer completed successfully")
}

func writeLedgerError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, ledgerPostingRepository.ErrInsufficientFunds):
		response.JsonStatusErrorResponse(ctx, http.StatusConflict, "insufficient funds")

	case errors.Is(err, ledgerPostingRepository.ErrWalletUnavailable),
		errors.Is(err, ledgerPostingRepository.ErrLedgerAccountInactive):
		response.JsonStatusErrorResponse(ctx, http.StatusConflict, "wallet or ledger account is unavailable")

	case errors.Is(err, ledgerPostingRepository.ErrIdempotencyConflict):
		response.JsonStatusErrorResponse(ctx, http.StatusConflict, "idempotency key was already used for a different transfer")

	case errors.Is(err, ledgerPostingRepository.ErrTransactionNotPosted),
		errors.Is(err, ledgerPostingRepository.ErrPostingFailed):
		response.JsonStatusErrorResponse(ctx, http.StatusConflict, "transfer could not be posted")

	case errors.Is(err, ledgerPostingRepository.ErrLedgerAccountNotFound):
		response.JsonStatusErrorResponse(ctx, http.StatusConflict, "wallet ledger account was not found")

	case errors.Is(err, ledgerPostingRepository.ErrAccountCurrencyMismatch):
		response.JsonStatusErrorResponse(ctx, http.StatusUnprocessableEntity, "ledger account currency mismatch")

	default:
		response.JsonErrorResponse(ctx, "transfer could not be completed")
	}
}
