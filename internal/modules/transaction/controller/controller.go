package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/fredele20/nimbus/internal/modules/auth/context"
	"github.com/fredele20/nimbus/internal/modules/transaction/dto"
	"github.com/fredele20/nimbus/internal/modules/transaction/repository"
	"github.com/fredele20/nimbus/internal/modules/transaction/service"
	"github.com/fredele20/nimbus/internal/shared/http/response"
	"github.com/fredele20/nimbus/internal/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type controller struct {
	service service.Service
}

type Controller interface {
	List(*gin.Context)
	FindByID(*gin.Context)
}

func NewController(service service.Service) Controller {
	return &controller{service: service}
}

func (c *controller) List(ctx *gin.Context) {
	userID, err := context.UserIDFromContext(ctx)
	if err != nil || userID == uuid.Nil {
		response.JsonUnauthenticatedUserResponse(ctx, "unauthenticated user")
		return
	}

	filter := dto.ListFilter{
		Type:     ctx.Query("type"),
		Currency: ctx.Query("currency"),
	}

	if ctx.Query("limit") != "" {
		limit, err := parseIntegerQuery(ctx.Query("limit"))
		if err != nil {
			response.JsonBadRequestResponse(ctx, "invalid limit")
			return
		}

		filter.Limit = limit
	}

	if ctx.Query("offset") != "" {
		offset, err := parseIntegerQuery(ctx.Query("offset"))
		if err != nil {
			response.JsonBadRequestResponse(ctx, "invalid offset")
			return
		}

		filter.Offset = offset
	}

	from, err := utils.ParseDateFilter(ctx.Query("from"))
	if err != nil {
		response.JsonBadRequestResponse(ctx, "invalid date format; expected RFC3339")
		return
	}

	to, err := utils.ParseDateFilter(ctx.Query("to"))
	if err != nil {
		response.JsonBadRequestResponse(ctx, "invalid date format; expected RFC3339")
		return
	}

	filter.From = from
	filter.To = to

	res, err := c.service.List(ctx.Request.Context(), userID, filter)
	if err != nil {
		if errors.Is(err, service.ErrInvalidFilter) {
			response.JsonBadRequestResponse(ctx, err.Error())
			return
		}

		response.JsonStatusErrorResponse(ctx, http.StatusInternalServerError, "could not retrieve transactions")
		return
	}

	response.JsonSuccessResponse(ctx, res, "transactions retrieved successfully")
}

func (c *controller) FindByID(ctx *gin.Context) {
	userID, err := context.UserIDFromContext(ctx)

	if err != nil || userID == uuid.Nil {
		response.JsonUnauthenticatedUserResponse(ctx, "unauthenticated user")
		return
	}

	transactionID, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		response.JsonBadRequestResponse(ctx, "invalid transaction id")
		return
	}

	res, err := c.service.FindByID(ctx.Request.Context(), userID, transactionID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrTransactionNotFound):
			response.JsonNotFoundErrorResponse(ctx, "transaction not found")

		case errors.Is(err, service.ErrInvalidFilter):
			response.JsonBadRequestResponse(ctx, err.Error())

		default:
			response.JsonStatusErrorResponse(
				ctx,
				http.StatusInternalServerError,
				"could not retrieve transaction",
			)
		}
		return
	}

	response.JsonSuccessResponse(ctx, res, "transaction retrieved successfully")
}

func parseIntegerQuery(value string) (int, error) {
	return strconv.Atoi(value)
}
