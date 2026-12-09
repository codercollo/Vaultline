package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/rs/zerolog/log"
)

func (p *RedisTaskProcessor) ProcessTaskVerifyLedger(ctx context.Context, task *asynq.Task) error {
	var payload VerifyPayload
	if len(task.Payload()) > 0 {
		if err := json.Unmarshal(task.Payload(), &payload); err != nil {
			return fmt.Errorf("unmarshal verify payload: %w", asynq.SkipRetry)
		}
	}

	report, err := p.verifier.Verify(ctx)
	if err != nil {
		return fmt.Errorf("verify ledger: %w", err)
	}

	if !report.OK {
		log.Error().
			Int64("last_seq", report.LastSeq).
			Int("mismatches", len(report.Mismatches)).
			Msg("P1 ALERT: ledger verification mismatch detected")
	} else {
		log.Info().
			Int64("last_seq", report.LastSeq).
			Int("checked_wallets", report.CheckedWallets).
			Msg("ledger verification passed")
	}

	return nil
}

func (p *RedisTaskProcessor) ProcessTaskTakeSnapshot(ctx context.Context, task *asynq.Task) error {
	var payload SnapshotPayload
	if len(task.Payload()) > 0 {
		if err := json.Unmarshal(task.Payload(), &payload); err != nil {
			return fmt.Errorf("unmarshal snapshot payload: %w", asynq.SkipRetry)
		}
	}
	asOfTime := payload.AsOfTime
	if asOfTime.IsZero() {
		asOfTime = time.Now().UTC()
	}

	state, lastSeq, err := p.engine.ReplayAll(ctx)
	if err != nil {
		return fmt.Errorf("replay state for snapshot: %w", err)
	}

	if p.snapshots == nil {
		return fmt.Errorf("snapshot store is not configured: %w", asynq.SkipRetry)
	}

	rec, err := p.snapshots.WriteSnapshot(ctx, lastSeq, asOfTime, state)
	if err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}

	log.Info().
		Int64("snapshot_id", rec.ID).
		Int64("as_of_seq", rec.AsOfSeq).
		Str("location", rec.Location).
		Msg("snapshot persisted")
	return nil
}

func (p *RedisTaskProcessor) ProcessTaskBuildProjections(ctx context.Context, task *asynq.Task) error {
	var payload ProjectionPayload
	if len(task.Payload()) > 0 {
		if err := json.Unmarshal(task.Payload(), &payload); err != nil {
			return fmt.Errorf("unmarshal projection payload: %w", asynq.SkipRetry)
		}
	}

	_, lastSeq, err := p.engine.ReplayAll(ctx)
	if err != nil {
		return fmt.Errorf("build projections from event log: %w", err)
	}

	log.Info().
		Int64("replayed_through_seq", lastSeq).
		Str("transaction_id", payload.TransactionID.String()).
		Msg("CQRS projections refreshed")
	return nil
}
