package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/platform/database"
	"gorm.io/gorm"
)

const reconciliationScanLockRetryInterval = 50 * time.Millisecond

var errReconciliationScanLockUnavailable = errors.New("reconciliation scan lock unavailable")

type ReconciliationRepository interface {
	Reconcile(ctx context.Context) (model.ReconciliationReport, error)
}

type reconciliationRepository struct {
	db *gorm.DB
}

func NewReconciliationRepository(db *gorm.DB) ReconciliationRepository {
	return &reconciliationRepository{db: db}
}

func (r *reconciliationRepository) Reconcile(ctx context.Context) (model.ReconciliationReport, error) {
	for {
		if err := ctx.Err(); err != nil {
			return model.ReconciliationReport{}, err
		}

		report := model.ReconciliationReport{
			AccountDiscrepancies:     make([]model.AccountBalanceDiscrepancy, 0),
			TransactionDiscrepancies: make([]model.TransactionDiscrepancy, 0),
		}

		err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Acquire the transaction-scoped scan lock before executing
			// any reconciliation queries.
			var acquired bool

			if err := tx.Raw(
				"SELECT pg_try_advisory_xact_lock(?)",
				database.AdvisoryLockKeyLedgerReconciliationScan,
			).Scan(&acquired).Error; err != nil {
				return err
			}

			if !acquired {
				return errReconciliationScanLockUnavailable
			}

			// The scan lock has been acquired. Record the actual start
			// of this successful reconciliation attempt.
			report.StartedAt = time.Now().UTC()

			if err := tx.Model(&model.Account{}).
				Count(&report.AccountsChecked).Error; err != nil {
				return err
			}

			if err := tx.Model(&model.Transaction{}).
				Where("status = ?", model.TransactionStatusPosted).
				Count(&report.TransactionsChecked).Error; err != nil {
				return err
			}

			accountDiscrepancies, err := r.reconcileAccountBalances(ctx, tx)
			if err != nil {
				return err
			}

			report.AccountDiscrepancies = accountDiscrepancies

			transactionDiscrepancies, err := r.reconcilePostedTransactions(ctx, tx)
			if err != nil {
				return err
			}

			report.TransactionDiscrepancies = transactionDiscrepancies

			return nil
		}, &sql.TxOptions{
			Isolation: sql.LevelRepeatableRead,
			ReadOnly:  true,
		})

		if errors.Is(err, errReconciliationScanLockUnavailable) {
			// The transaction has been rolled back. Wait before trying
			// again with a completely new transaction and snapshot.
			timer := time.NewTimer(reconciliationScanLockRetryInterval)

			select {
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}

				return model.ReconciliationReport{}, ctx.Err()

			case <-timer.C:
				continue
			}
		}

		if err != nil {
			return model.ReconciliationReport{}, err
		}

		report.CompletedAt = time.Now().UTC()

		return report, nil
	}
}

func (r *reconciliationRepository) reconcileAccountBalances(ctx context.Context, tx *gorm.DB) ([]model.AccountBalanceDiscrepancy, error) {
	discrepancies := make([]model.AccountBalanceDiscrepancy, 0)

	const query = `
		WITH expected_balances AS (
			SELECT
				a.id AS account_id,
				a.currency,
				COALESCE(
					SUM(e.amount_minor) FILTER (
						WHERE e.direction = 'debit'
						AND t.status = 'posted'
					),
					0
				) AS expected_debit_minor,
				COALESCE(
					SUM(e.amount_minor) FILTER (
						WHERE e.direction = 'credit'
						AND t.status = 'posted'
					),
					0
				) AS expected_credit_minor
			FROM ledger_accounts AS a

			LEFT JOIN ledger_entries AS e
				ON e.account_id = a.id

			LEFT JOIN ledger_transactions AS t
				ON t.id = e.transaction_id

			GROUP BY a.id, a.currency
		),

		compared_balances AS (
			SELECT
				e.account_id,
				e.currency,
				e.expected_debit_minor,
				e.expected_credit_minor,
				b.account_id IS NULL AS missing_balance,
				b.debit_total_minor AS actual_debit_minor,
				b.credit_total_minor AS actual_credit_minor

			FROM expected_balances AS e
			LEFT JOIN ledger_account_balances AS b
				ON b.account_id = e.account_id
		)

		SELECT
			account_id,
			currency,
			'missing_balance' AS issue_type,
			expected_debit_minor,
			actual_debit_minor,
			expected_credit_minor,
			actual_credit_minor

		FROM compared_balances

		WHERE missing_balance

		UNION ALL

		SELECT
			account_id,
			currency,
			'debit_mismatch' AS issue_type,
			expected_debit_minor,
			actual_debit_minor,
			expected_credit_minor,
			actual_credit_minor

		FROM compared_balances

		WHERE NOT missing_balance
			AND expected_debit_minor <> actual_debit_minor

		UNION ALL

		SELECT
			account_id,
			currency,
			'credit_mismatch' AS issue_type,
			expected_debit_minor,
			actual_debit_minor,
			expected_credit_minor,
			actual_credit_minor

		FROM compared_balances

		WHERE NOT missing_balance
			AND expected_credit_minor <> actual_credit_minor

		ORDER BY account_id, issue_type
	`

	err := tx.WithContext(ctx).Raw(query).Scan(&discrepancies).Error
	if err != nil {
		return nil, err
	}

	return discrepancies, nil
}

func (r *reconciliationRepository) reconcilePostedTransactions(ctx context.Context, tx *gorm.DB) ([]model.TransactionDiscrepancy, error) {
	discrepancies := make([]model.TransactionDiscrepancy, 0)

	const query = `
		WITH posted_transactions AS (
			SELECT id

			FROM ledger_transactions

			WHERE status = 'posted'
		),

		transaction_totals AS (
			SELECT
				t.id AS transaction_id,
				COUNT(e.id) AS entry_count,
				COALESCE(
					SUM(e.amount_minor) FILTER (
						WHERE e.direction = 'debit'
					), 0
				) AS debit_total_minor,

				COALESCE(
					SUM(e.amount_minor) FILTER (
						WHERE e.direction = 'credit'
					), 0
				) AS credit_total_minor

			FROM posted_transactions AS t

			LEFT JOIN ledger_entries AS e
				ON e.transaction_id = t.id

			GROUP BY t.id
		),

		currency_totals AS (
			SELECT
				t.id AS transaction_id,
				e.currency,
				COUNT(e.id) AS entry_count,
				COALESCE(
					SUM(e.amount_minor) FILTER (
						WHERE e.direction = 'debit'
					), 0
				) AS debit_total_minor,
				COALESCE(
					SUM(e.amount_minor) FILTER (
						WHERE e.direction = 'credit'
					), 0
				) AS credit_total_minor
			FROM posted_transactions AS t

			INNER JOIN ledger_entries AS e
				ON e.transaction_id = t.id

			GROUP BY t.id, e.currency
		)

		SELECT
			transaction_id,
			'' AS currency,
			'insufficient_entries' AS issue_type,
			entry_count,
			debit_total_minor,
			credit_total_minor

		FROM transaction_totals
		WHERE entry_count < 2
		UNION ALL

		SELECT
			transaction_id,
			currency,
			'unbalanced_transaction' AS issue_type,
			entry_count,
			debit_total_minor,
			credit_total_minor

		FROM currency_totals

		WHERE debit_total_minor <> credit_total_minor

		ORDER BY transaction_id, currency, issue_type
	`

	err := tx.WithContext(ctx).Raw(query).Scan(&discrepancies).Error
	if err != nil {
		return nil, err
	}

	return discrepancies, nil
}
