package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"metrics-server/internal/models"
)

type EventRepository interface {
	Save(ctx context.Context, event models.Event) error
	GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error)
	GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error)
}

type RedisSubscriber interface {
	Listen(ctx context.Context, fn func(payload []byte)) error
	Ping(ctx context.Context) error
}

type EventService struct {
	repo    EventRepository
	sub     RedisSubscriber
	channel string
	logger  *slog.Logger
	now     func() time.Time
}

type Option func(*EventService)

func NewEventService(repo EventRepository, sub RedisSubscriber, opts ...Option) *EventService {
	svc := &EventService{
		repo:   repo,
		sub:    sub,
		logger: slog.Default(),
		now:    func() time.Time { return time.Now().UTC() },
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

func WithLogger(logger *slog.Logger) Option {
	return func(s *EventService) {
		if logger != nil {
			s.logger = logger
		}
	}
}

func WithClock(now func() time.Time) Option {
	return func(s *EventService) {
		if now != nil {
			s.now = now
		}
	}
}

func (s *EventService) StartIngestion(ctx context.Context) error {
	if s.sub == nil {
		return errors.New("redis subscriber is not configured")
	}

	return s.sub.Listen(ctx, func(payload []byte) {
		if err := s.ingestPayload(ctx, payload); err != nil {
			s.logger.Error("failed to ingest event", "error", err)
		}
	})
}

func (s *EventService) GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error) {
	return s.repo.GetByJobID(ctx, jobID, models.NormalizeLimit(limit))
}

func (s *EventService) GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error) {
	return s.repo.GetAll(ctx, channel, models.NormalizeLimit(limit))
}

func (s *EventService) HealthCheck(ctx context.Context) map[string]string {
	health := map[string]string{"status": "ok"}
	if s.sub == nil {
		health["redis"] = "not_configured"
		return health
	}

	if err := s.sub.Ping(ctx); err != nil {
		health["redis"] = "error"
		return health
	}

	health["redis"] = "ok"
	return health
}

func (s *EventService) ingestPayload(ctx context.Context, payload []byte) error {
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

	if err := s.repo.Save(ctx, event); err != nil {
		return err
	}

	return nil
}
