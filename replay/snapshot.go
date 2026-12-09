package replay

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/codercollo/vaultline/core"
	"github.com/codercollo/vaultline/db"
	sqlcdb "github.com/codercollo/vaultline/db/sqlc"
)

type SnapshotRecord struct {
	ID       int64
	AsOfSeq  int64
	AsOfTime time.Time
	Location string
	Checksum []byte
}

type SnapshotStore interface {
	WriteSnapshot(ctx context.Context, asOfSeq int64, asOfTime time.Time, state core.State) (SnapshotRecord, error)
	LoadLatestBeforeSeq(ctx context.Context, seq int64) (*SnapshotRecord, core.State, error)
	LoadLatestBeforeTime(ctx context.Context, t time.Time) (*SnapshotRecord, core.State, error)
}

type FileSnapshotStore struct {
	mu       sync.RWMutex
	dir      string
	store    db.Store
	memIndex []indexedSnapshot
}

type indexedSnapshot struct {
	record SnapshotRecord
	state  core.State
}

func NewFileSnapshotStore(dir string, store db.Store) (*FileSnapshotStore, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create snapshot dir %s: %w", dir, err)
	}
	return &FileSnapshotStore{
		dir:   dir,
		store: store,
	}, nil
}

func (s *FileSnapshotStore) WriteSnapshot(ctx context.Context, asOfSeq int64, asOfTime time.Time, state core.State) (SnapshotRecord, error) {
	raw, err := json.Marshal(state)
	if err != nil {
		return SnapshotRecord{}, fmt.Errorf("marshal snapshot state: %w", err)
	}

	sum := sha256.Sum256(raw)
	filename := fmt.Sprintf("snapshot_seq_%d_%d.json", asOfSeq, asOfTime.UTC().Unix())
	fullPath := filepath.Join(s.dir, filename)
	uri := "file://" + filepath.ToSlash(fullPath)

	if err := os.WriteFile(fullPath, raw, 0o600); err != nil {
		return SnapshotRecord{}, fmt.Errorf("write snapshot file: %w", err)
	}

	rec := SnapshotRecord{
		AsOfSeq:  asOfSeq,
		AsOfTime: asOfTime.UTC(),
		Location: uri,
		Checksum: sum[:],
	}

	if s.store != nil {
		row, dbErr := s.store.CreateSnapshot(ctx, sqlcdb.CreateSnapshotParams{
			AsOfSeq:  rec.AsOfSeq,
			AsOfTime: rec.AsOfTime,
			Location: rec.Location,
			Checksum: rec.Checksum,
		})
		if dbErr != nil {
			return SnapshotRecord{}, fmt.Errorf("persist snapshot row: %w", dbErr)
		}
		rec.ID = row.ID
	}

	s.mu.Lock()
	s.memIndex = append(s.memIndex, indexedSnapshot{
		record: rec,
		state:  state.Clone(),
	})
	s.mu.Unlock()

	return rec, nil
}

func (s *FileSnapshotStore) LoadLatestBeforeSeq(ctx context.Context, seq int64) (*SnapshotRecord, core.State, error) {
	s.mu.RLock()
	var best *indexedSnapshot
	for i := range s.memIndex {
		if s.memIndex[i].record.AsOfSeq <= seq {
			if best == nil || s.memIndex[i].record.AsOfSeq > best.record.AsOfSeq {
				best = &s.memIndex[i]
			}
		}
	}
	s.mu.RUnlock()

	if best != nil {
		return &best.record, best.state.Clone(), nil
	}

	if s.store == nil {
		return nil, core.State{}, os.ErrNotExist
	}

	row, err := s.store.GetLatestSnapshotBeforeSeq(ctx, seq)
	if err != nil {
		return nil, core.State{}, err
	}

	state, err := s.readAndVerifyLocation(row.Location, row.Checksum)
	if err != nil {
		return nil, core.State{}, err
	}

	rec := SnapshotRecord{
		ID:       row.ID,
		AsOfSeq:  row.AsOfSeq,
		AsOfTime: row.AsOfTime,
		Location: row.Location,
		Checksum: row.Checksum,
	}

	s.mu.Lock()
	s.memIndex = append(s.memIndex, indexedSnapshot{
		record: rec,
		state:  state.Clone(),
	})
	s.mu.Unlock()

	return &rec, state, nil
}

func (s *FileSnapshotStore) LoadLatestBeforeTime(ctx context.Context, t time.Time) (*SnapshotRecord, core.State, error) {
	target := t.UTC()

	s.mu.RLock()
	var best *indexedSnapshot
	for i := range s.memIndex {
		if !s.memIndex[i].record.AsOfTime.After(target) {
			if best == nil || s.memIndex[i].record.AsOfTime.After(best.record.AsOfTime) {
				best = &s.memIndex[i]
			}
		}
	}
	s.mu.RUnlock()

	if best != nil {
		return &best.record, best.state.Clone(), nil
	}

	if s.store == nil {
		return nil, core.State{}, os.ErrNotExist
	}

	row, err := s.store.GetLatestSnapshotBeforeTime(ctx, target)
	if err != nil {
		return nil, core.State{}, err
	}

	state, err := s.readAndVerifyLocation(row.Location, row.Checksum)
	if err != nil {
		return nil, core.State{}, err
	}

	rec := SnapshotRecord{
		ID:       row.ID,
		AsOfSeq:  row.AsOfSeq,
		AsOfTime: row.AsOfTime,
		Location: row.Location,
		Checksum: row.Checksum,
	}

	s.mu.Lock()
	s.memIndex = append(s.memIndex, indexedSnapshot{
		record: rec,
		state:  state.Clone(),
	})
	s.mu.Unlock()

	return &rec, state, nil
}

func (s *FileSnapshotStore) readAndVerifyLocation(location string, expectedChecksum []byte) (core.State, error) {
	const prefix = "file://"
	path := location
	if len(location) > len(prefix) && location[:len(prefix)] == prefix {
		path = filepath.FromSlash(location[len(prefix):])
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return core.State{}, fmt.Errorf("read snapshot file %s: %w", path, err)
	}

	sum := sha256.Sum256(raw)
	if string(sum[:]) != string(expectedChecksum) {
		return core.State{}, fmt.Errorf("snapshot checksum mismatch for %s", path)
	}

	var st core.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return core.State{}, fmt.Errorf("unmarshal snapshot state: %w", err)
	}
	if st.Wallets == nil {
		st.Wallets = make(map[int64]core.WalletView)
	}
	return st, nil
}
