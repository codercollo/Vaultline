package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/codercollo/vaultline/core"
	"github.com/jackc/pgx/v5"
)

// CreditTx atomically records a credit command, appends a credited event, and
// updates the target wallet balance and version, with idempotency by transaction_id.
func (store *SQLStore) CreditTx(ctx context.Context, arg CreditTxParams) (CreditTxResult, error) {
	payloadBytes, err := marshalCommandPayload(arg)
	if err != nil {
		return CreditTxResult{}, fmt.Errorf("marshal credit payload: %w", err)
	}
	sum := sha256.Sum256(payloadBytes)
	payloadHash := sum[:]

	var result CreditTxResult

	err = store.execTx(ctx, func(q *Queries) error {
		insertedCmd, err := q.CreateCommandIfNotExists(ctx, CreateCommandIfNotExistsParams{
			TransactionID: arg.TransactionID,
			Type:          string(core.CommandCredit),
			Payload:       payloadBytes,
			PayloadHash:   payloadHash,
			Status:        CommandStatusReceived,
			RejectReason:  nil,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if errors.Is(err, pgx.ErrNoRows) {
			existingCmd, getErr := q.GetCommand(ctx, arg.TransactionID)
			if getErr != nil {
				return getErr
			}
			if !bytes.Equal(existingCmd.PayloadHash, payloadHash) {
				return ErrConflictDifferentPayload
			}
			result.Command = existingCmd
			result.IdempotentHit = true

			evs, evErr := q.ListEventsByTransaction(ctx, arg.TransactionID)
			if evErr != nil {
				return evErr
			}
			for _, ev := range evs {
				if ev.Type == EventTypeCredited {
					result.CreditEvent = ev
				}
			}
			if w, wErr := q.GetWallet(ctx, arg.WalletID); wErr == nil {
				result.Wallet = w
			}
			return nil
		}

		result.Command = insertedCmd

		if arg.Amount <= 0 {
			reason := ErrInvalidAmount.Error()
			updated, uErr := q.UpdateCommandOutcome(ctx, UpdateCommandOutcomeParams{
				TransactionID: arg.TransactionID,
				Status:        CommandStatusRejected,
				RejectReason:  &reason,
			})
			if uErr != nil {
				return uErr
			}
			result.Command = updated
			return ErrInvalidAmount
		}

		lockedWallets, err := q.GetWalletsForUpdateOrdered(ctx, []int64{arg.WalletID})
		if err != nil {
			return err
		}

		state := core.NewState()
		for _, w := range lockedWallets {
			state.Wallets[w.ID] = core.WalletView{
				ID:       w.ID,
				Owner:    w.Owner,
				Currency: w.Currency,
				Balance:  w.Balance,
				Version:  w.Version,
				Status:   core.WalletStatus(w.Status),
			}
		}

		domainEvents, decideErr := core.Decide(core.Command{
			TransactionID: arg.TransactionID,
			Type:          core.CommandCredit,
			ToWalletID:    arg.WalletID,
			Amount:        arg.Amount,
			Currency:      arg.Currency,
		}, state)
		if decideErr != nil {
			reason := decideErr.Error()
			updated, uErr := q.UpdateCommandOutcome(ctx, UpdateCommandOutcomeParams{
				TransactionID: arg.TransactionID,
				Status:        CommandStatusRejected,
				RejectReason:  &reason,
			})
			if uErr != nil {
				return uErr
			}
			result.Command = updated
			return mapDomainErrorToStore(decideErr)
		}

		for _, dev := range domainEvents {
			appended, appErr := q.AppendEvent(ctx, AppendEventParams{
				TransactionID: arg.TransactionID,
				WalletID:      dev.WalletID,
				Type:          string(dev.Type),
				Amount:        dev.Amount,
				BalanceAfter:  dev.BalanceAfter,
			})
			if appErr != nil {
				return appErr
			}
			dev.Seq = appended.Seq
			var applyErr error
			state, applyErr = core.Apply(state, dev)
			if applyErr != nil {
				return applyErr
			}
			if appended.Type == EventTypeCredited {
				result.CreditEvent = appended
			}
		}

		nextView := state.Wallets[arg.WalletID]
		updatedWallet, upErr := q.UpdateWalletState(ctx, UpdateWalletStateParams{
			ID:      arg.WalletID,
			Balance: nextView.Balance,
			Version: nextView.Version,
		})
		if upErr != nil {
			return upErr
		}
		result.Wallet = updatedWallet

		finalCmd, cmdErr := q.UpdateCommandOutcome(ctx, UpdateCommandOutcomeParams{
			TransactionID: arg.TransactionID,
			Status:        CommandStatusApplied,
			RejectReason:  nil,
		})
		if cmdErr != nil {
			return cmdErr
		}
		result.Command = finalCmd
		return nil
	})

	if err != nil {
		if isSerializationOrDeadlock(err) {
			return CreditTxResult{}, fmt.Errorf("credit retryable contention: %w", err)
		}
		return CreditTxResult{}, err
	}

	return result, nil
}
