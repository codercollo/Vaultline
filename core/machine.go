package core

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidAmount      = errors.New("amount must be positive")
	ErrCurrencyMismatch   = errors.New("currency mismatch")
	ErrSameWallet         = errors.New("from and to wallets must differ")
	ErrWalletNotFound     = errors.New("wallet not found")
	ErrWalletInactive     = errors.New("wallet is not active")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrUnauthorizedActor  = errors.New("actor does not own source wallet")
	ErrUnknownCommandType = errors.New("unknown command type")
	ErrUnknownEventType   = errors.New("unknown event type")
)

func Decide(cmd Command, state State) ([]Event, error) {
	if cmd.Amount <= 0 {
		return nil, ErrInvalidAmount
	}

	switch cmd.Type {
	case CommandBalanceTransfer:
		if cmd.FromWalletID == cmd.ToWalletID {
			return nil, ErrSameWallet
		}

		fromWallet, ok := state.Wallets[cmd.FromWalletID]
		if !ok {
			return nil, fmt.Errorf("%w: %d", ErrWalletNotFound, cmd.FromWalletID)
		}
		if fromWallet.Status != WalletActive {
			return nil, fmt.Errorf("%w: %d", ErrWalletInactive, cmd.FromWalletID)
		}
		if cmd.Actor != "" && fromWallet.Owner != cmd.Actor {
			return nil, ErrUnauthorizedActor
		}

		toWallet, ok := state.Wallets[cmd.ToWalletID]
		if !ok {
			return nil, fmt.Errorf("%w: %d", ErrWalletNotFound, cmd.ToWalletID)
		}
		if toWallet.Status != WalletActive {
			return nil, fmt.Errorf("%w: %d", ErrWalletInactive, cmd.ToWalletID)
		}

		if fromWallet.Currency != cmd.Currency || toWallet.Currency != cmd.Currency {
			return nil, ErrCurrencyMismatch
		}

		if fromWallet.Balance < cmd.Amount {
			return nil, ErrInsufficientFunds
		}

		debitAfter := fromWallet.Balance - cmd.Amount
		creditAfter := toWallet.Balance + cmd.Amount

		return []Event{
			{
				TransactionID: cmd.TransactionID,
				WalletID:      fromWallet.ID,
				Type:          EventDebited,
				Amount:        cmd.Amount,
				BalanceAfter:  debitAfter,
			},
			{
				TransactionID: cmd.TransactionID,
				WalletID:      toWallet.ID,
				Type:          EventCredited,
				Amount:        cmd.Amount,
				BalanceAfter:  creditAfter,
			},
		}, nil

	case CommandCredit:
		wallet, ok := state.Wallets[cmd.ToWalletID]
		if !ok {
			return nil, fmt.Errorf("%w: %d", ErrWalletNotFound, cmd.ToWalletID)
		}
		if wallet.Status != WalletActive {
			return nil, fmt.Errorf("%w: %d", ErrWalletInactive, cmd.ToWalletID)
		}
		if wallet.Currency != cmd.Currency {
			return nil, ErrCurrencyMismatch
		}

		return []Event{
			{
				TransactionID: cmd.TransactionID,
				WalletID:      wallet.ID,
				Type:          EventCredited,
				Amount:        cmd.Amount,
				BalanceAfter:  wallet.Balance + cmd.Amount,
			},
		}, nil

	default:
		return nil, fmt.Errorf("%w: %s", ErrUnknownCommandType, cmd.Type)
	}
}

func Apply(state State, ev Event) (State, error) {
	next := state.Clone()
	wallet, ok := next.Wallets[ev.WalletID]
	if !ok {
		return State{}, fmt.Errorf("%w: %d", ErrWalletNotFound, ev.WalletID)
	}

	switch ev.Type {
	case EventDebited:
		if wallet.Balance < ev.Amount {
			return State{}, ErrInsufficientFunds
		}
		wallet.Balance -= ev.Amount
	case EventCredited:
		wallet.Balance += ev.Amount
	default:
		return State{}, fmt.Errorf("%w: %s", ErrUnknownEventType, ev.Type)
	}

	if ev.Seq > 0 {
		wallet.Version = ev.Seq
	} else {
		wallet.Version++
	}
	next.Wallets[ev.WalletID] = wallet
	return next, nil
}
