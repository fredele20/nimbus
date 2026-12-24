package base

import (
	auditService "github.com/fredele20/nimbus/internal/modules/audit/service"
	"github.com/fredele20/nimbus/internal/modules/auth/password"
	authService "github.com/fredele20/nimbus/internal/modules/auth/service"
	"github.com/fredele20/nimbus/internal/modules/auth/token"
	ledgerService "github.com/fredele20/nimbus/internal/modules/ledger/service"
	transactionService "github.com/fredele20/nimbus/internal/modules/transaction/service"
	transferService "github.com/fredele20/nimbus/internal/modules/transfer/service"
	userService "github.com/fredele20/nimbus/internal/modules/user/service"
	walletService "github.com/fredele20/nimbus/internal/modules/wallet/service"
)

func (b *base) WithUserService() userService.Service {
	return userService.New(b.WithUserRepository(), b.WithAuditService(), b.logger)
}

func (b *base) WithAuditService() auditService.Service {
	return auditService.New(b.WithAuditRepository())
}

func (b *base) WithAuthService() authService.Service {
	return authService.New(
		b.WithUserRepository(),
		b.WithPasswordHasher(),
		b.WithRefreshTokenRepository(),
		b.WithAuditService(),
		b.WithTokenManager(),
		b.logger,
	)
}

func (b *base) WithWalletService() walletService.Service {
	return walletService.New(b.WithWalletRepository())
}

func (b *base) WithAdminWalletService() walletService.AdminService {
	return walletService.NewAdmin(b.WithWalletRepository())
}

func (b *base) WithPasswordHasher() password.PasswordHasher {
	return password.New()
}

func (b *base) WithTokenManager() token.TokenManager {
	return token.New(b.conf.JWT.Secret)
}

func (b *base) WithLedgerService() ledgerService.Service {
	return ledgerService.New(b.WithLedgerPostingRepository())
}

func (b *base) WithTransferService() transferService.Service {
	return transferService.New(
		b.WithWalletRepository(),
		b.WithLedgerRepository(),
		b.WithLedgerPostingRepository(),
	)
}

func (b *base) WithWalletFundingService() walletService.FundingInterface {
	return walletService.NewFunding(
		b.WithWalletRepository(),
		b.WithLedgerRepository(),
		b.WithLedgerService(),
	)
}

func (b *base) WithTransactionService() transactionService.Service {
	return transactionService.New(b.WithTransactionRepository())
}
