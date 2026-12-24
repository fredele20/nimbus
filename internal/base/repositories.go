package base

import (
	auditRepository "github.com/fredele20/nimbus/internal/modules/audit/repository"
	authRepository "github.com/fredele20/nimbus/internal/modules/auth/repository"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	transactionRepository "github.com/fredele20/nimbus/internal/modules/transaction/repository"
	userRepository "github.com/fredele20/nimbus/internal/modules/user/repository"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"
)

func (b *base) WithUserRepository() userRepository.Repository {
	return userRepository.New(b.db)
}

func (b *base) WithRefreshTokenRepository() authRepository.RefreshTokenRepository {
	return authRepository.NewRefreshTokenRepository(b.db)
}

func (b *base) WithAuditRepository() auditRepository.Repository {
	return auditRepository.New(b.db)
}

func (b *base) WithWalletRepository() walletRepository.Repository {
	return walletRepository.New(b.db)
}

func (b *base) WithLedgerRepository() ledgerRepository.Repository {
	return ledgerRepository.New(b.db)
}

func (b *base) WithLedgerPostingRepository() ledgerRepository.PostingRepository {
	return ledgerRepository.NewPostingRepository(b.db)
}

func (b *base) WithTransactionRepository() transactionRepository.Repository {
	return transactionRepository.New(b.db)
}
