package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	sqlc "github.com/codercollo/vaultline/db/sqlc"
	"github.com/codercollo/vaultline/core"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/google/uuid"
)

// Re-export sqlc generated types and constructors in package db so callers
// and transaction helpers can use db.<Type> consistently.
type (
	DBTX                           = sqlc.DBTX
	Queries                        = sqlc.Queries
	Querier                        = sqlc.Querier
	Command                        = sqlc.Command
	Event                          = sqlc.Event
	Session                        = sqlc.Session
	User                           = sqlc.User
	Wallet                         = sqlc.Wallet
	AppendEventParams              = sqlc.AppendEventParams
	CreateCommandIfNotExistsParams = sqlc.CreateCommandIfNotExistsParams
	CreateSessionParams            = sqlc.CreateSessionParams
	CreateUserParams               = sqlc.CreateUserParams
	CreateWalletParams             = sqlc.CreateWalletParams
	GetWalletByOwnerCurrencyParams = sqlc.GetWalletByOwnerCurrencyParams
	ListEventsRangeParams          = sqlc.ListEventsRangeParams
	ListWalletsParams              = sqlc.ListWalletsParams
	UpdateCommandOutcomeParams     = sqlc.UpdateCommandOutcomeParams
	UpdateUserParams               = sqlc.UpdateUserParams
	UpdateWalletStateParams        = sqlc.UpdateWalletStateParams
)

// New creates a sqlc Queries instance backed by db.
func New(db DBTX) *Queries {
	return sqlc.New(db)
}

const (
	CommandStatusReceived = "received"
	CommandStatusApplied  = "applied"
	CommandStatusRejected = "rejected"

	EventTypeDebited  = string(core.EventDebited)
	EventTypeCredited = string(core.EventCredited)
)

var (
	ErrInvalidAmount            = errors.New("amount must be positive")
	ErrSameWallet               = errors.New("from and to wallets must differ")
	ErrWalletNotFound           = errors.New("wallet not found")
	ErrWalletInactive           = errors.New("wallet is not active")
	ErrInsufficientFunds        = errors.New("insufficient funds")
	ErrUnauthorizedOwner        = errors.New("unauthorized wallet owner")
	ErrCurrencyMismatch         = errors.New("currency mismatch")
	ErrConflictDifferentPayload = errors.New("transaction_id already used with different payload")
)

// Store defines all database query and transactional operations.
type Store interface {
	Querier
	TransferTx(ctx context.Context, arg TransferTxParams) (TransferTxResult, error)
	CreditTx(ctx context.Context, arg CreditTxParams) (CreditTxResult, error)
}

// SQLStore provides all functions to execute SQL queries and transactions.
type SQLStore struct {
	connPool *pgxpool.Pool
	*Queries
}

// NewStore creates a new PostgreSQL-backed Store.
func NewStore(connPool *pgxpool.Pool) Store {
	return &SQLStore{
		connPool: connPool,
		Queries:  sqlc.New(connPool),
	}
}

// TransferTxParams holds input parameters for an atomic wallet transfer.
type TransferTxParams struct {
	TransactionID uuid.UUID `json:"transaction_id"`
	Actor         string    `json:"actor"`
	FromWalletID  int64     `json:"from_wallet_id"`
	ToWalletID    int64     `json:"to_wallet_id"`
	Amount        int64     `json:"amount"`
	Currency      string    `json:"currency"`
}

// TransferTxResult contains the persisted command, wallets, and ledger events.
type TransferTxResult struct {
	Command       Command `json:"command"`
	FromWallet    Wallet  `json:"from_wallet"`
	ToWallet      Wallet  `json:"to_wallet"`
	DebitEvent    Event   `json:"debit_event"`
	CreditEvent   Event   `json:"credit_event"`
	IdempotentHit bool    `json:"idempotent_hit"`
}

// CreditTxParams holds input parameters for a banker credit transaction.
type CreditTxParams struct {
	TransactionID uuid.UUID `json:"transaction_id"`
	WalletID      int64     `json:"wallet_id"`
	Amount        int64     `json:"amount"`
	Currency      string    `json:"currency"`
}

// CreditTxResult contains the persisted command, credited wallet, and event.
type CreditTxResult struct {
	Command       Command `json:"command"`
	Wallet        Wallet  `json:"wallet"`
	CreditEvent   Event   `json:"credit_event"`
	IdempotentHit bool    `json:"idempotent_hit"`
}

func (store *SQLStore) execTx(ctx context.Context, fn func(*Queries) error) error {
	const maxAttempts = 3
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		err = store.execTxOnce(ctx, fn)
		if err == nil || !isSerializationOrDeadlock(err) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

func (store *SQLStore) execTxOnce(ctx context.Context, fn func(*Queries) error) error {
	tx, err := store.connPool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}

	q := New(tx)
	err = fn(q)
	if err != nil {
		// Business rejections update commands.status='rejected' before returning
		// and must be committed so the rejected command state is preserved.
		if isBusinessRejection(err) {
			if cmErr := tx.Commit(ctx); cmErr != nil {
				return fmt.Errorf("tx err: %v, commit rejected command err: %w", err, cmErr)
			}
			return err
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("tx err: %v, rb err: %w", err, rbErr)
		}
		return err
	}

	return tx.Commit(ctx)
}

func isBusinessRejection(err error) bool {
	return errors.Is(err, ErrInvalidAmount) ||
		errors.Is(err, ErrSameWallet) ||
		errors.Is(err, ErrWalletNotFound) ||
		errors.Is(err, ErrWalletInactive) ||
		errors.Is(err, ErrInsufficientFunds) ||
		errors.Is(err, ErrUnauthorizedOwner) ||
		errors.Is(err, ErrCurrencyMismatch)
}

func isSerializationOrDeadlock(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

func marshalCommandPayload(v any) ([]byte, error) {
	return json.Marshal(v)
}
