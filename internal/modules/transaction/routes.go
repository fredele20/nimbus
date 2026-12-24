package transaction

import (
	"github.com/fredele20/nimbus/internal/modules/auth/middleware"
	"github.com/fredele20/nimbus/internal/modules/transaction/controller"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(router *gin.RouterGroup, controller controller.Controller, jwtSecret string, db *gorm.DB) {
	transactions := router.Group("/transactions")

	transactions.Use(
		middleware.AuthMiddleware(jwtSecret),
		middleware.LoadUser(db),
		middleware.RequireActiveUser(),
	)

	transactions.GET("", controller.List)
	transactions.GET("/:id", controller.FindByID)
}
