package replay

import (
	"context"
	"fmt"
	"time"

	"github.com/codercollo/vaultline/core"
	"github.com/codercollo/vaultline/db"
)

type Engine struct {
	store     db.Store
	snapshots SnapshotStore
}

func NewEngine(store db.Store, snapshots SnapshotStore) *Engine {
	return &Engine{
		store:     store,
		snapshots: snapshots,
	}
}

func (e *Engine) ReplayUntilSeq(ctx context.Context, targetSeq int64) (core.State, int64, error) {
	if targetSeq < 0 {
		return core.State{}, 0, fmt.Errorf("targetSeq must be non-negative: %d", targetSeq)
	}

	state := core.NewState()
	var fromSeq int64

	if e.snapshots != nil {
		snap, snapState, err := e.snapshots.LoadLatestBeforeSeq(ctx, targetSeq)
		if err == nil && snap != nil {
			state = snapState.Clone()
			fromSeq = snap.AsOfSeq
		}
	}

	events, err := e.store.ListEventsRange(ctx, db.ListEventsRangeParams{
		Seq:   fromSeq,
		Seq_2: targetSeq,
	})
	if err != nil {
		return core.State{}, 0, fmt.Errorf("list events range (%d..%d]: %w", fromSeq, targetSeq, err)
	}

	lastSeq := fromSeq
	for _, ev := range events {
		state, err = e.applyEvent(ctx, state, ev)
		if err != nil {
			return core.State{}, 0, fmt.Errorf("apply event seq %d: %w", ev.Seq, err)
		}
		lastSeq = ev.Seq
	}

	return state, lastSeq, nil
}

func (e *Engine) ReplayUntilTime(ctx context.Context, until time.Time) (core.State, int64, error) {
	state := core.NewState()
	var fromSeq int64

	if e.snapshots != nil {
		snap, snapState, err := e.snapshots.LoadLatestBeforeTime(ctx, until)
		if err == nil && snap != nil {
			state = snapState.Clone()
			fromSeq = snap.AsOfSeq
		}
	}

	events, err := e.store.ListEventsAfterSeq(ctx, fromSeq)
	if err != nil {
		return core.State{}, 0, fmt.Errorf("list events after seq %d: %w", fromSeq, err)
	}

	lastSeq := fromSeq
	for _, ev := range events {
		if ev.CreatedAt.After(until) {
			break
		}
		state, err = e.applyEvent(ctx, state, ev)
		if err != nil {
			return core.State{}, 0, fmt.Errorf("apply event seq %d: %w", ev.Seq, err)
		}
		lastSeq = ev.Seq
	}

	return state, lastSeq, nil
}

func (e *Engine) ReplayAll(ctx context.Context) (core.State, int64, error) {
	state := core.NewState()
	events, err := e.store.ListEventsAfterSeq(ctx, 0)
	if err != nil {
		return core.State{}, 0, fmt.Errorf("list all events: %w", err)
	}

	var lastSeq int64
	for _, ev := range events {
		state, err = e.applyEvent(ctx, state, ev)
		if err != nil {
			return core.State{}, 0, fmt.Errorf("apply event seq %d: %w", ev.Seq, err)
		}
		lastSeq = ev.Seq
	}

	return state, lastSeq, nil
}

func toCoreEvent(ev db.Event) core.Event {
	return core.Event{
		Seq:           ev.Seq,
		TransactionID: ev.TransactionID,
		WalletID:      ev.WalletID,
		Type:          core.EventType(ev.Type),
		Amount:        ev.Amount,
		BalanceAfter:  ev.BalanceAfter,
	}
}

func (e *Engine) applyEvent(ctx context.Context, state core.State, ev db.Event) (core.State, error) {
	if _, ok := state.Wallets[ev.WalletID]; !ok {
		if e.store != nil {
			if w, err := e.store.GetWallet(ctx, ev.WalletID); err == nil {
				state.Wallets[w.ID] = core.WalletView{
					ID:       w.ID,
					Owner:    w.Owner,
					Currency: w.Currency,
					Balance:  0,
					Version:  0,
					Status:   core.WalletStatus(w.Status),
				}
			}
		}
		if _, ok := state.Wallets[ev.WalletID]; !ok {
			state.Wallets[ev.WalletID] = core.WalletView{
				ID:       ev.WalletID,
				Currency: "USD",
				Status:   core.WalletActive,
			}
		}
	}
	return core.Apply(state, toCoreEvent(ev))
}
