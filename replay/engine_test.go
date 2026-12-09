package replay

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/codercollo/vaultline/core"
	"github.com/codercollo/vaultline/db"
	"github.com/stretchr/testify/require"
)

type stubReplayStore struct {
	db.Store
	events []db.Event
}

func (s *stubReplayStore) ListEventsRange(_ context.Context, arg db.ListEventsRangeParams) ([]db.Event, error) {
	var out []db.Event
	for _, ev := range s.events {
		if ev.Seq > arg.Seq && ev.Seq <= arg.Seq_2 {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *stubReplayStore) ListEventsAfterSeq(_ context.Context, afterSeq int64) ([]db.Event, error) {
	var out []db.Event
	for _, ev := range s.events {
		if ev.Seq > afterSeq {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *stubReplayStore) GetWallet(_ context.Context, id int64) (db.Wallet, error) {
	return db.Wallet{
		ID:       id,
		Owner:    "test_owner",
		Currency: "USD",
		Status:   string(core.WalletActive),
	}, nil
}

func TestReplayGoldenLogUntilSeqAndSnapshot(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "golden_events.json"))
	require.NoError(t, err)

	var evs []db.Event
	require.NoError(t, json.Unmarshal(raw, &evs))
	require.Len(t, evs, 5)

	st := &stubReplayStore{events: evs}
	snapDir := t.TempDir()
	snapStore, err := NewFileSnapshotStore(snapDir, nil)
	require.NoError(t, err)

	engine := NewEngine(st, snapStore)

	stateAt3, lastSeq3, err := engine.ReplayUntilSeq(context.Background(), 3)
	require.NoError(t, err)
	require.Equal(t, int64(3), lastSeq3)
	require.Equal(t, int64(6500), stateAt3.Wallets[1].Balance)
	require.Equal(t, int64(3500), stateAt3.Wallets[2].Balance)

	_, err = snapStore.WriteSnapshot(context.Background(), lastSeq3, time.Now().UTC(), stateAt3)
	require.NoError(t, err)

	stateAt5, lastSeq5, err := engine.ReplayUntilSeq(context.Background(), 5)
	require.NoError(t, err)
	require.Equal(t, int64(5), lastSeq5)
	require.Equal(t, int64(7500), stateAt5.Wallets[1].Balance)
	require.Equal(t, int64(2500), stateAt5.Wallets[2].Balance)

	var total int64
	for _, w := range stateAt5.Wallets {
		total += w.Balance
	}
	require.Equal(t, int64(10000), total)
	require.Equal(t, core.WalletActive, stateAt5.Wallets[1].Status)
}
