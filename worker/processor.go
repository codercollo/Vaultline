package worker

import (
	"context"

	"github.com/codercollo/vaultline/db"
	"github.com/codercollo/vaultline/replay"
	"github.com/hibiken/asynq"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type TaskProcessor interface {
	Start() error
	Shutdown()
}

type RedisTaskProcessor struct {
	server    *asynq.Server
	store     db.Store
	verifier  *replay.Verifier
	snapshots replay.SnapshotStore
	engine    *replay.Engine
}

type zerologAsynqAdapter struct {
	logger zerolog.Logger
}

func (a zerologAsynqAdapter) Debug(args ...any) { a.logger.Debug().Msgf("%v", args) }
func (a zerologAsynqAdapter) Info(args ...any)  { a.logger.Info().Msgf("%v", args) }
func (a zerologAsynqAdapter) Warn(args ...any)  { a.logger.Warn().Msgf("%v", args) }
func (a zerologAsynqAdapter) Error(args ...any) { a.logger.Error().Msgf("%v", args) }
func (a zerologAsynqAdapter) Fatal(args ...any) { a.logger.Fatal().Msgf("%v", args) }

func NewRedisTaskProcessor(
	redisOpt asynq.RedisClientOpt,
	store db.Store,
	snapshots replay.SnapshotStore,
) TaskProcessor {
	engine := replay.NewEngine(store, snapshots)
	verifier := replay.NewVerifier(store, engine)

	srv := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
			RetryDelayFunc: asynq.DefaultRetryDelayFunc,
			Logger:         zerologAsynqAdapter{logger: log.Logger.With().Str("component", "asynq").Logger()},
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				log.Error().
					Err(err).
					Str("task_type", task.Type()).
					Msg("asynq task failed")
			}),
		},
	)

	return &RedisTaskProcessor{
		server:    srv,
		store:     store,
		verifier:  verifier,
		snapshots: snapshots,
		engine:    engine,
	}
}

func (p *RedisTaskProcessor) Start() error {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskTypeVerifyLedger, p.ProcessTaskVerifyLedger)
	mux.HandleFunc(TaskTypeTakeSnapshot, p.ProcessTaskTakeSnapshot)
	mux.HandleFunc(TaskTypeBuildProjections, p.ProcessTaskBuildProjections)
	return p.server.Start(mux)
}

func (p *RedisTaskProcessor) Shutdown() {
	p.server.Shutdown()
}
