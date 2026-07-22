package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"metrics-server/internal/models"
)

type mockRepo struct {
	saved     []models.Event
	getErr    error
	saveErr   error
	pingErr   error
	saveCalls int
}

func (m *mockRepo) Ping(ctx context.Context) error {
	return m.pingErr
}

func (m *mockRepo) Save(ctx context.Context, e models.Event) error {
	m.saveCalls++
	if m.saveErr != nil {
		return m.saveErr
	}
	m.saved = append(m.saved, e)
	return nil
}

func (m *mockRepo) GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}

	var out []models.Event
	for _, e := range m.saved {
		if e.JobID == jobID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *mockRepo) GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	return m.saved, nil
}

type mockSubscriber struct {
	pingErr error
}

func (m *mockSubscriber) Listen(ctx context.Context, fn func(payload []byte)) error {
	return nil
}

func (m *mockSubscriber) Ping(ctx context.Context) error {
	return m.pingErr
}

func TestGetByJobID_ReturnsEvents(t *testing.T) {
	repo := &mockRepo{}
	svc := NewEventService(repo, &mockSubscriber{})

	repo.saved = []models.Event{
		{JobID: "job-1", Channel: "events"},
		{JobID: "job-2", Channel: "events"},
	}

	events, err := svc.GetByJobID(context.Background(), "job-1", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
}

func TestGetByJobID_PropagatesRepoError(t *testing.T) {
	repo := &mockRepo{getErr: errors.New("db down")}
	svc := NewEventService(repo, &mockSubscriber{})

	_, err := svc.GetByJobID(context.Background(), "job-1", 10)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestIngestPayload_SavesValidJSON(t *testing.T) {
	repo := &mockRepo{}
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	svc := NewEventService(
		repo,
		&mockSubscriber{},
		WithChannel("metrics.events"),
		WithClock(func() time.Time { return now }),
	)

	err := svc.ingestPayload(context.Background(), []byte(`{"job_id":"job-1","status":"started"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.saved) != 1 {
		t.Fatalf("expected 1 saved event, got %d", len(repo.saved))
	}
	if repo.saved[0].JobID != "job-1" {
		t.Fatalf("expected job_id job-1, got %s", repo.saved[0].JobID)
	}
	if repo.saved[0].Channel != "metrics.events" {
		t.Fatalf("expected channel metrics.events, got %s", repo.saved[0].Channel)
	}
	if !repo.saved[0].ReceivedAt.Equal(now) {
		t.Fatalf("expected received_at %s, got %s", now, repo.saved[0].ReceivedAt)
	}
}

func TestIngestPayload_RejectsInvalidJSON(t *testing.T) {
	repo := &mockRepo{}
	svc := NewEventService(repo, &mockSubscriber{})

	err := svc.ingestPayload(context.Background(), []byte(`not-json`))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if len(repo.saved) != 0 {
		t.Fatalf("expected no saved events, got %d", len(repo.saved))
	}
}

func TestIngestPayload_RequiresJobID(t *testing.T) {
	repo := &mockRepo{}
	svc := NewEventService(repo, &mockSubscriber{})

	err := svc.ingestPayload(context.Background(), []byte(`{"status":"started"}`))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestHealthCheck_ReturnsRedisStatus(t *testing.T) {
	svc := NewEventService(&mockRepo{}, &mockSubscriber{})

	health := svc.HealthCheck(context.Background())
	if !health.Healthy {
		t.Fatal("expected healthy status")
	}
	if health.Status != "ok" {
		t.Fatalf("expected status ok, got %s", health.Status)
	}
	if health.Redis != "ok" {
		t.Fatalf("expected redis ok, got %s", health.Redis)
	}
	if health.Postgres != "ok" {
		t.Fatalf("expected postgres ok, got %s", health.Postgres)
	}
}

func TestHealthCheck_ReturnsUnhealthyOnPostgresError(t *testing.T) {
	svc := NewEventService(&mockRepo{pingErr: errors.New("db down")}, &mockSubscriber{})

	health := svc.HealthCheck(context.Background())
	if health.Healthy {
		t.Fatal("expected unhealthy status")
	}
	if health.Status != "unhealthy" {
		t.Fatalf("expected unhealthy status, got %s", health.Status)
	}
	if health.Postgres != "error" {
		t.Fatalf("expected postgres error, got %s", health.Postgres)
	}
}

func TestIngestPayload_RejectsOversizedPayload(t *testing.T) {
	repo := &mockRepo{}
	svc := NewEventService(repo, &mockSubscriber{}, WithMaxPayloadBytes(10))

	err := svc.ingestPayload(context.Background(), []byte(`{"job_id":"job-1"}`))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if repo.saveCalls != 0 {
		t.Fatalf("expected no save attempts, got %d", repo.saveCalls)
	}
}

func TestIngestPayload_RetriesSaveFailure(t *testing.T) {
	repo := &mockRepo{saveErr: errors.New("db write failed")}
	svc := NewEventService(repo, &mockSubscriber{}, WithSaveRetry(3, 0))

	err := svc.ingestPayload(context.Background(), []byte(`{"job_id":"job-1"}`))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if repo.saveCalls != 3 {
		t.Fatalf("expected 3 save attempts, got %d", repo.saveCalls)
	}
}
