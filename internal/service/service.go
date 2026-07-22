package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"metrics-server/internal/models"
)

type EventRepository interface {
	Ping(ctx context.Context) error
	Save(ctx context.Context, event models.Event) error
	GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error)
	GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error)
}

type RedisSubscriber interface {
	Listen(ctx context.Context, fn func(payload []byte)) error
	Ping(ctx context.Context) error
}

type EventService struct {
	repo             EventRepository
	sub              RedisSubscriber
	channel          string
	logger           zerolog.Logger
	now              func() time.Time
	maxPayloadBytes  int
	saveAttempts     int
	saveRetryBackoff time.Duration
}

type Option func(*EventService)

func NewEventService(repo EventRepository, sub RedisSubscriber, opts ...Option) *EventService {
	svc := &EventService{
		repo:             repo,
		sub:              sub,
		logger:           zerolog.Nop(),
		now:              func() time.Time { return time.Now().UTC() },
		maxPayloadBytes:  1048576,
		saveAttempts:     3,
		saveRetryBackoff: 100 * time.Millisecond,
	}

	for _, opt := range opts {
		opt(svc)
	}

	return svc
}

func WithChannel(channel string) Option {
	return func(s *EventService) {
		s.channel = channel
	}
}

func WithLogger(logger zerolog.Logger) Option {
	return func(s *EventService) {
		s.logger = logger
	}
}

func WithClock(now func() time.Time) Option {
	return func(s *EventService) {
		if now != nil {
			s.now = now
		}
	}
}

func WithMaxPayloadBytes(maxPayloadBytes int) Option {
	return func(s *EventService) {
		if maxPayloadBytes > 0 {
			s.maxPayloadBytes = maxPayloadBytes
		}
	}
}

func WithSaveRetry(attempts int, backoff time.Duration) Option {
	return func(s *EventService) {
		if attempts > 0 {
			s.saveAttempts = attempts
		}
		if backoff >= 0 {
			s.saveRetryBackoff = backoff
		}
	}
}

func (s *EventService) StartIngestion(ctx context.Context) error {
	if s.sub == nil {
		return errors.New("redis subscriber is not configured")
	}

	return s.sub.Listen(ctx, func(payload []byte) {
		if err := s.ingestPayload(ctx, payload); err != nil {
			s.logger.Error().Err(err).Msg("failed to ingest event")
		}
	})
}

func (s *EventService) GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error) {
	return s.repo.GetByJobID(ctx, jobID, models.NormalizeLimit(limit))
}

func (s *EventService) GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error) {
	return s.repo.GetAll(ctx, channel, models.NormalizeLimit(limit))
}

func (s *EventService) HealthCheck(ctx context.Context) models.HealthStatus {
	health := models.HealthStatus{
		Healthy:  true,
		Status:   "ok",
		Redis:    "ok",
		Postgres: "ok",
	}

	if s.repo == nil {
		health.Healthy = false
		health.Status = "unhealthy"
		health.Postgres = "not_configured"
	} else if err := s.repo.Ping(ctx); err != nil {
		health.Healthy = false
		health.Status = "unhealthy"
		health.Postgres = "error"
	}

	if s.sub == nil {
		health.Healthy = false
		health.Status = "unhealthy"
		health.Redis = "not_configured"
		return health
	}

	if err := s.sub.Ping(ctx); err != nil {
		health.Healthy = false
		health.Status = "unhealthy"
		health.Redis = "error"
		return health
	}

	return health
}

func (s *EventService) ingestPayload(ctx context.Context, payload []byte) error {
	if s.maxPayloadBytes > 0 && len(payload) > s.maxPayloadBytes {
		return fmt.Errorf("payload exceeds max size: %d > %d bytes", len(payload), s.maxPayloadBytes)
	}

	if !json.Valid(payload) {
		return errors.New("payload is not valid JSON")
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return err
	}

	var jobID string
	if rawJobID, ok := envelope["job_id"]; ok {
		if err := json.Unmarshal(rawJobID, &jobID); err != nil {
			return errors.New("job_id must be a string")
		}
	}
	if jobID == "" {
		return errors.New("job_id is required")
	}

	event := models.Event{
		JobID:      jobID,
		Channel:    s.channel,
		Payload:    append([]byte(nil), payload...),
		ReceivedAt: s.now(),
	}

	if err := s.saveWithRetry(ctx, event); err != nil {
		return err
	}

	return nil
}

func (s *EventService) saveWithRetry(ctx context.Context, event models.Event) error {
	attempts := s.saveAttempts
	if attempts <= 0 {
		attempts = 1
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := s.repo.Save(ctx, event); err == nil {
			return nil
		} else {
			lastErr = err
			s.logger.Error().Err(err).Int("attempt", attempt).Int("max_attempts", attempts).Msg("failed DB write attempt")
		}

		if attempt == attempts {
			break
		}
		if !sleepOrDone(ctx, s.saveRetryBackoff*time.Duration(attempt)) {
			return ctx.Err()
		}
	}

	return fmt.Errorf("save event after %d attempts: %w", attempts, lastErr)
}

func sleepOrDone(ctx context.Context, duration time.Duration) bool {
	if duration <= 0 {
		return true
	}

	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
