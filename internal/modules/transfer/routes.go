package transfer

import (
	authMiddleware "github.com/fredele20/nimbus/internal/modules/auth/middleware"
	"github.com/fredele20/nimbus/internal/modules/transfer/controller"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(
	router *gin.RouterGroup,
	transferController controller.ControllerInterface,
	jwtSecret string,
	db *gorm.DB,
) {
	transfers := router.Group("/transfers")
	transfers.Use(
		authMiddleware.AuthMiddleware(jwtSecret),
		authMiddleware.LoadUser(db),
		authMiddleware.RequireActiveUser(),
	)

	transfers.GET("/lookup", transferController.Lookup)
	transfers.POST("", transferController.Create)
}
