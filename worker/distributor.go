package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const (
	TaskTypeVerifyLedger     = "task:verify_ledger"
	TaskTypeTakeSnapshot     = "task:take_snapshot"
	TaskTypeBuildProjections = "task:build_projections"
)

type VerifyPayload struct {
	TriggeredAt time.Time `json:"triggered_at"`
}

type SnapshotPayload struct {
	AsOfTime time.Time `json:"as_of_time"`
}

type ProjectionPayload struct {
	TransactionID uuid.UUID `json:"transaction_id,omitempty"`
	AsOfTime      time.Time `json:"as_of_time"`
}

type TaskDistributor interface {
	DistributeTaskVerifyLedger(ctx context.Context, payload VerifyPayload, opts ...asynq.Option) error
	DistributeTaskTakeSnapshot(ctx context.Context, payload SnapshotPayload, opts ...asynq.Option) error
	DistributeTaskBuildProjections(ctx context.Context, payload ProjectionPayload, opts ...asynq.Option) error
}

type RedisTaskDistributor struct {
	client *asynq.Client
}

func NewRedisTaskDistributor(redisOpt asynq.RedisClientOpt) TaskDistributor {
	client := asynq.NewClient(redisOpt)
	return &RedisTaskDistributor{client: client}
}

func (d *RedisTaskDistributor) DistributeTaskVerifyLedger(ctx context.Context, payload VerifyPayload, opts ...asynq.Option) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal verify payload: %w", err)
	}
	task := asynq.NewTask(TaskTypeVerifyLedger, raw, opts...)
	info, err := d.client.EnqueueContext(ctx, task)
	if err != nil {
		return fmt.Errorf("enqueue task %s: %w", TaskTypeVerifyLedger, err)
	}
	_ = info
	return nil
}

func (d *RedisTaskDistributor) DistributeTaskTakeSnapshot(ctx context.Context, payload SnapshotPayload, opts ...asynq.Option) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal snapshot payload: %w", err)
	}
	task := asynq.NewTask(TaskTypeTakeSnapshot, raw, opts...)
	if _, err := d.client.EnqueueContext(ctx, task); err != nil {
		return fmt.Errorf("enqueue task %s: %w", TaskTypeTakeSnapshot, err)
	}
	return nil
}

func (d *RedisTaskDistributor) DistributeTaskBuildProjections(ctx context.Context, payload ProjectionPayload, opts ...asynq.Option) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal projection payload: %w", err)
	}
	task := asynq.NewTask(TaskTypeBuildProjections, raw, opts...)
	if _, err := d.client.EnqueueContext(ctx, task); err != nil {
		return fmt.Errorf("enqueue task %s: %w", TaskTypeBuildProjections, err)
	}
	return nil
}
