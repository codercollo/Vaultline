package core

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDecideAndApply_TableDriven(t *testing.T) {
	initState := State{
		Wallets: map[int64]WalletView{
			1: {ID: 1, Owner: "alice", Currency: "USD", Balance: 1000, Status: WalletActive},
			2: {ID: 2, Owner: "bob", Currency: "USD", Balance: 250, Status: WalletActive},
			3: {ID: 3, Owner: "carol", Currency: "EUR", Balance: 500, Status: WalletActive},
			4: {ID: 4, Owner: "dave", Currency: "USD", Balance: 500, Status: WalletFrozen},
		},
	}

	txID := uuid.New()

	events, err := Decide(Command{
		TransactionID: txID,
		Type:          CommandBalanceTransfer,
		Actor:         "alice",
		FromWalletID:  1,
		ToWalletID:    2,
		Amount:        400,
		Currency:      "USD",
	}, initState)
	require.NoError(t, err)
	require.Len(t, events, 2)
	require.Equal(t, EventDebited, events[0].Type)
	require.Equal(t, int64(600), events[0].BalanceAfter)
	require.Equal(t, EventCredited, events[1].Type)
	require.Equal(t, int64(650), events[1].BalanceAfter)

	next := initState
	for _, ev := range events {
		next, err = Apply(next, ev)
		require.NoError(t, err)
	}
	require.Equal(t, int64(600), next.Wallets[1].Balance)
	require.Equal(t, int64(650), next.Wallets[2].Balance)

	// Reject insufficient funds
	_, err = Decide(Command{
		TransactionID: uuid.New(),
		Type:          CommandBalanceTransfer,
		Actor:         "alice",
		FromWalletID:  1,
		ToWalletID:    2,
		Amount:        5000,
		Currency:      "USD",
	}, initState)
	require.ErrorIs(t, err, ErrInsufficientFunds)

	// Reject currency mismatch
	_, err = Decide(Command{
		TransactionID: uuid.New(),
		Type:          CommandBalanceTransfer,
		Actor:         "alice",
		FromWalletID:  1,
		ToWalletID:    3,
		Amount:        100,
		Currency:      "USD",
	}, initState)
	require.ErrorIs(t, err, ErrCurrencyMismatch)

	// Reject frozen wallet
	_, err = Decide(Command{
		TransactionID: uuid.New(),
		Type:          CommandBalanceTransfer,
		Actor:         "alice",
		FromWalletID:  1,
		ToWalletID:    4,
		Amount:        100,
		Currency:      "USD",
	}, initState)
	require.ErrorIs(t, err, ErrWalletInactive)

	// Reject non-owner actor
	_, err = Decide(Command{
		TransactionID: uuid.New(),
		Type:          CommandBalanceTransfer,
		Actor:         "bob",
		FromWalletID:  1,
		ToWalletID:    2,
		Amount:        100,
		Currency:      "USD",
	}, initState)
	require.ErrorIs(t, err, ErrUnauthorizedActor)
}

func TestProperty_ConservationAndDeterministicReplay(t *testing.T) {
	base := State{
		Wallets: map[int64]WalletView{
			1: {ID: 1, Owner: "w1", Currency: "USD", Balance: 10000, Status: WalletActive},
			2: {ID: 2, Owner: "w2", Currency: "USD", Balance: 5000, Status: WalletActive},
			3: {ID: 3, Owner: "w3", Currency: "USD", Balance: 2500, Status: WalletActive},
		},
	}

	sumUSD := func(s State) int64 {
		var total int64
		for _, w := range s.Wallets {
			if w.Currency == "USD" {
				require.GreaterOrEqual(t, w.Balance, int64(0))
				total += w.Balance
			}
		}
		return total
	}

	initialSum := sumUSD(base)
	pairs := [][2]int64{{1, 2}, {2, 3}, {3, 1}, {1, 3}, {2, 1}}
	amounts := []int64{120, 350, 99999, 75, 410}

	stateA := base.Clone()
	var logEvents []Event
	var seq int64

	for i := range pairs {
		cmd := Command{
			TransactionID: uuid.New(),
			Type:          CommandBalanceTransfer,
			FromWalletID:  pairs[i][0],
			ToWalletID:    pairs[i][1],
			Amount:        amounts[i],
			Currency:      "USD",
		}
		evs, err := Decide(cmd, stateA)
		if err != nil {
			continue
		}
		for _, ev := range evs {
			seq++
			ev.Seq = seq
			stateA, err = Apply(stateA, ev)
			require.NoError(t, err)
			logEvents = append(logEvents, ev)
		}
		require.Equal(t, initialSum, sumUSD(stateA))
	}

	// Deterministic replay from scratch
	stateB := base.Clone()
	for _, ev := range logEvents {
		var err error
		stateB, err = Apply(stateB, ev)
		require.NoError(t, err)
	}
	require.Equal(t, stateA, stateB)
	require.Equal(t, initialSum, sumUSD(stateB))
}
