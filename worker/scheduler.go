package worker

import (
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/rs/zerolog/log"
)

type Scheduler struct {
	scheduler *asynq.Scheduler
}

func NewScheduler(redisOpt asynq.RedisClientOpt) (*Scheduler, error) {
	loc, err := time.LoadLocation("UTC")
	if err != nil {
		loc = time.UTC
	}

	sched := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{
		Location: loc,
		Logger:   zerologAsynqAdapter{logger: log.Logger.With().Str("component", "asynq_scheduler").Logger()},
	})

	// Daily snapshot at 00:00 UTC
	if _, err := sched.Register("0 0 * * *", asynq.NewTask(TaskTypeTakeSnapshot, nil), asynq.Queue("default")); err != nil {
		return nil, fmt.Errorf("register daily snapshot task: %w", err)
	}

	// Nightly full replay vs live state verification at 02:00 UTC
	if _, err := sched.Register("0 2 * * *", asynq.NewTask(TaskTypeVerifyLedger, nil), asynq.Queue("critical")); err != nil {
		return nil, fmt.Errorf("register nightly verifier task: %w", err)
	}

	// Hourly CQRS read-model projection rebuilds
	if _, err := sched.Register("0 * * * *", asynq.NewTask(TaskTypeBuildProjections, nil), asynq.Queue("low")); err != nil {
		return nil, fmt.Errorf("register hourly projection task: %w", err)
	}

	return &Scheduler{scheduler: sched}, nil
}

func (s *Scheduler) Start() error {
	return s.scheduler.Start()
}

func (s *Scheduler) Shutdown() {
	s.scheduler.Shutdown()
}
