package base

import (
	"log/slog"

	authController "github.com/fredele20/nimbus/internal/modules/auth/controller"
	transactionController "github.com/fredele20/nimbus/internal/modules/transaction/controller"
	transferController "github.com/fredele20/nimbus/internal/modules/transfer/controller"
	userController "github.com/fredele20/nimbus/internal/modules/user/controller"
	walletController "github.com/fredele20/nimbus/internal/modules/wallet/controller"
	"github.com/fredele20/nimbus/internal/platform/config"
	"gorm.io/gorm"
)

type base struct {
	db     *gorm.DB
	logger *slog.Logger
	conf   config.Config
}

type baseControllers struct {
	AuthC        authController.ControllerInterface
	UserC        userController.ControllerInterface
	WalletC      walletController.ControllerInterface
	TransferC    transferController.ControllerInterface
	TransactionC transactionController.Controller
}
