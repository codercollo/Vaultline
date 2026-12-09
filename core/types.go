package core

import "github.com/google/uuid"

type CommandType string

const (
	CommandBalanceTransfer CommandType = "balance_transfer"
	CommandCredit          CommandType = "credit"
)

type EventType string

const (
	EventDebited  EventType = "debited"
	EventCredited EventType = "credited"
)

type WalletStatus string

const (
	WalletActive WalletStatus = "active"
	WalletFrozen WalletStatus = "frozen"
)

type WalletView struct {
	ID       int64
	Owner    string
	Currency string
	Balance  int64
	Version  int64
	Status   WalletStatus
}

type State struct {
	Wallets map[int64]WalletView
}

func NewState() State {
	return State{
		Wallets: make(map[int64]WalletView),
	}
}

func (s State) Clone() State {
	out := State{
		Wallets: make(map[int64]WalletView, len(s.Wallets)),
	}
	for id, w := range s.Wallets {
		out.Wallets[id] = w
	}
	return out
}

type Command struct {
	TransactionID uuid.UUID
	Type          CommandType
	Actor         string
	FromWalletID  int64
	ToWalletID    int64
	Amount        int64
	Currency      string
}

type Event struct {
	Seq           int64
	TransactionID uuid.UUID
	WalletID      int64
	Type          EventType
	Amount        int64
	BalanceAfter  int64
}
