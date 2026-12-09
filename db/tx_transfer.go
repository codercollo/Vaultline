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

func (store *SQLStore) TransferTx(ctx context.Context, arg TransferTxParams) (TransferTxResult, error) {
	payloadBytes, err := marshalCommandPayload(arg)
	if err != nil {
		return TransferTxResult{}, fmt.Errorf("marshal transfer payload: %w", err)
	}
	sum := sha256.Sum256(payloadBytes)
	payloadHash := sum[:]

	var result TransferTxResult

	err = store.execTx(ctx, func(q *Queries) error {
		insertedCmd, err := q.CreateCommandIfNotExists(ctx, CreateCommandIfNotExistsParams{
			TransactionID: arg.TransactionID,
			Type:          string(core.CommandBalanceTransfer),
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
				if ev.Type == EventTypeDebited {
					result.DebitEvent = ev
				} else if ev.Type == EventTypeCredited {
					result.CreditEvent = ev
				}
			}
			if wFrom, wErr := q.GetWallet(ctx, arg.FromWalletID); wErr == nil {
				result.FromWallet = wFrom
			}
			if wTo, wErr := q.GetWallet(ctx, arg.ToWalletID); wErr == nil {
				result.ToWallet = wTo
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

		if arg.FromWalletID == arg.ToWalletID {
			reason := ErrSameWallet.Error()
			updated, uErr := q.UpdateCommandOutcome(ctx, UpdateCommandOutcomeParams{
				TransactionID: arg.TransactionID,
				Status:        CommandStatusRejected,
				RejectReason:  &reason,
			})
			if uErr != nil {
				return uErr
			}
			result.Command = updated
			return ErrSameWallet
		}

		lockedWallets, err := q.GetWalletsForUpdateOrdered(ctx, []int64{arg.FromWalletID, arg.ToWalletID})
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
			Type:          core.CommandBalanceTransfer,
			Actor:         arg.Actor,
			FromWalletID:  arg.FromWalletID,
			ToWalletID:    arg.ToWalletID,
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

		// Append events: debit first, then credit
		var persistedEvents []Event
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
			persistedEvents = append(persistedEvents, appended)
		}

		for _, ev := range persistedEvents {
			if ev.Type == EventTypeDebited {
				result.DebitEvent = ev
			} else if ev.Type == EventTypeCredited {
				result.CreditEvent = ev
			}
		}

		for _, wID := range []int64{arg.FromWalletID, arg.ToWalletID} {
			nextView := state.Wallets[wID]
			updatedWallet, upErr := q.UpdateWalletState(ctx, UpdateWalletStateParams{
				ID:      wID,
				Balance: nextView.Balance,
				Version: nextView.Version,
			})
			if upErr != nil {
				return upErr
			}
			if wID == arg.FromWalletID {
				result.FromWallet = updatedWallet
			} else {
				result.ToWallet = updatedWallet
			}
		}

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
			return TransferTxResult{}, fmt.Errorf("transfer retryable contention: %w", err)
		}
		return TransferTxResult{}, err
	}

	return result, nil
}

func mapDomainErrorToStore(err error) error {
	switch {
	case errors.Is(err, core.ErrInvalidAmount):
		return fmt.Errorf("%w: %w", ErrInvalidAmount, err)
	case errors.Is(err, core.ErrSameWallet):
		return fmt.Errorf("%w: %w", ErrSameWallet, err)
	case errors.Is(err, core.ErrWalletNotFound):
		return fmt.Errorf("%w: %w", ErrWalletNotFound, err)
	case errors.Is(err, core.ErrWalletInactive):
		return fmt.Errorf("%w: %w", ErrWalletInactive, err)
	case errors.Is(err, core.ErrInsufficientFunds):
		return fmt.Errorf("%w: %w", ErrInsufficientFunds, err)
	case errors.Is(err, core.ErrUnauthorizedActor):
		return fmt.Errorf("%w: %w", ErrUnauthorizedOwner, err)
	case errors.Is(err, core.ErrCurrencyMismatch):
		return fmt.Errorf("%w: %w", ErrCurrencyMismatch, err)
	default:
		return err
	}
}
