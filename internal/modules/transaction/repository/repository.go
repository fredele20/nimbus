package repository

import (
	"context"
	"errors"
	"time"

	"github.com/fredele20/nimbus/internal/modules/transaction/dto"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrTransactionNotFound = errors.New("transaction not found")

type repository struct {
	db *gorm.DB
}

type Repository interface {
	List(ctx context.Context, userID uuid.UUID, filter dto.ListFilter) ([]dto.Transaction, int64, error)
	FindByID(ctx context.Context, userID, transactionID uuid.UUID) (dto.Transaction, error)
}

func New(db *gorm.DB) Repository {
	return &repository{db: db}
}

type transactionRow struct {
	ID        uuid.UUID  `gorm:"column:id"`
	Type      string     `gorm:"column:transaction_type"`
	Status    string     `gorm:"column:status"`
	Reference *string    `gorm:"column:reference"`
	PostedAt  *time.Time `gorm:"column:posted_at"`
}

type movementRow struct {
	TransactionID uuid.UUID `gorm:"column:transaction_id"`
	WalletID      uuid.UUID `gorm:"column:wallet_id"`
	Direction     string    `gorm:"column:direction"`
	AmountMinor   int64     `gorm:"column:amount_minor"`
	Currency      string    `gorm:"column:currency"`
}

func (r *repository) List(ctx context.Context, userID uuid.UUID, filter dto.ListFilter) ([]dto.Transaction, int64, error) {
	query := r.ownedTransactionsQuery(ctx, userID, filter)

	var total int64

	if err := query.
		Distinct("t.id").
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []transactionRow

	if err := r.ownedTransactionsQuery(ctx, userID, filter).
		Select(`
			t.id AS id,
			t.transaction_type AS transaction_type,
			t.status AS status,
			t.reference AS reference,
			t.posted_at AS posted_at
			`).
		Distinct().
		Order("t.posted_at DESC").
		Order("t.id DESC").
		Limit(filter.Limit).
		Offset(filter.Offset).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	transactions := make([]dto.Transaction, 0, len(rows))
	transactionIDs := make([]uuid.UUID, 0, len(rows))

	for _, row := range rows {
		transactions = append(transactions, dto.Transaction{
			ID:        row.ID,
			Type:      row.Type,
			Status:    row.Status,
			Reference: row.Reference,
			PostedAt:  row.PostedAt,
			Movement:  []dto.Movement{},
		})

		transactionIDs = append(transactionIDs, row.ID)
	}

	if len(transactionIDs) == 0 {
		return transactions, total, nil
	}

	movements, err := r.findMovements(ctx, userID, transactionIDs)
	if err != nil {
		return nil, 0, err
	}

	for i := range transactions {
		transactions[i].Movement = movements[transactions[i].ID]
	}

	return transactions, total, nil
}

func (r *repository) FindByID(ctx context.Context, userID, transactionID uuid.UUID) (dto.Transaction, error) {
	var row transactionRow

	err := r.ownedTransactionsQuery(ctx, userID, dto.ListFilter{}).
		Where("t.id = ?", transactionID).
		Select(`
			t.id AS id,
			t.transaction_type AS transaction_type,
			t.status AS status,
			t.reference AS reference,
			t.posted_at AS posted_at
			`).
		Take(&row).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.Transaction{}, ErrTransactionNotFound
	}

	if err != nil {
		return dto.Transaction{}, err
	}

	movements, err := r.findMovements(ctx, userID, []uuid.UUID{transactionID})
	if err != nil {
		return dto.Transaction{}, err
	}

	return dto.Transaction{
		ID:        row.ID,
		Type:      row.Type,
		Status:    row.Status,
		Reference: row.Reference,
		PostedAt:  row.PostedAt,
		Movement:  movements[row.ID],
	}, nil
}

func (r *repository) ownedTransactionsQuery(ctx context.Context, userID uuid.UUID, filter dto.ListFilter) *gorm.DB {
	query := r.db.WithContext(ctx).
		Table("ledger_transactions AS t").
		Joins(`
				INNER JOIN ledger_entries AS e
					ON e.transaction_id = t.id
			`).
		Joins(`
				INNER JOIN ledger_accounts AS a
					ON a.id = e.account_id
			`).
		Joins(`
				INNER JOIN wallets AS w
					ON w.id = a.wallet_id
			`).
		Where("w.user_id = ?", userID).
		Where("w.deleted_at IS NULL").
		Where("t.status = ?", "posted")

	if filter.Type != "" {
		query = query.Where("t.transaction_type = ?", filter.Type)
	}

	if filter.Currency != "" {
		query = query.Where("e.currency = ?", filter.Currency)
	}

	if filter.From != nil {
		query = query.Where("t.posted_at >= ?", *filter.From)
	}

	if filter.To != nil {
		query = query.Where("t.posted_at <= ?", *filter.To)
	}

	return query
}

func (r *repository) findMovements(ctx context.Context, userID uuid.UUID, transactionIDs []uuid.UUID) (map[uuid.UUID][]dto.Movement, error) {
	var rows []movementRow

	err := r.db.WithContext(ctx).
		Table("ledger_entries AS e").
		Select(`
			e.transaction_id AS transaction_id,
			w.id AS wallet_id,
			e.direction AS direction,
			SUM(e.amount_minor)::bigint AS amount_minor,
			e.currency AS currency
			`).
		Joins(`
			INNER JOIN ledger_accounts AS a
				ON a.id = e.account_id
			`).
		Joins(`
			INNER JOIN wallets AS w
				ON w.id = a.wallet_id
			`).
		Where("e.transaction_id IN ?", transactionIDs).
		Where("w.user_id = ?", userID).
		Where("w.deleted_at IS NULL").
		Group(`
			e.transaction_id,
			w.id,
			e.direction,
			e.currency
			`).
		Order("w.id ASC").
		Order("e.direction ASC").
		Order("e.currency ASC").
		Scan(&rows).Error

	if err != nil {
		return nil, err
	}

	result := make(map[uuid.UUID][]dto.Movement, len(transactionIDs))

	for _, row := range rows {
		result[row.TransactionID] = append(result[row.TransactionID], dto.Movement{
			Wallet:      row.WalletID,
			Direction:   row.Direction,
			AmountMinor: row.AmountMinor,
			Currency:    row.Currency,
		})
	}

	return result, nil
}
