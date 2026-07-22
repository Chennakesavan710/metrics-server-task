package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"metrics-server/internal/models"
)

type mockService struct {
	events []models.Event
	err    error
	health models.HealthStatus
}

func (m *mockService) GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error) {
	return m.events, m.err
}

func (m *mockService) GetAll(ctx context.Context, ch string, limit int) ([]models.Event, error) {
	return m.events, m.err
}

func (m *mockService) HealthCheck(ctx context.Context) models.HealthStatus {
	if m.health.Status == "" {
		return models.HealthStatus{Healthy: true, Status: "ok", Redis: "ok", Postgres: "ok"}
	}
	return m.health
}

func TestGetByJobID_Returns200(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := &mockService{
		events: []models.Event{{JobID: "job-1", Channel: "events"}},
	}
	h := New(svc)
	r := gin.New()
	r.GET("/events/:job_id", h.GetByJobID)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/events/job-1", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestGetByJobID_Returns500OnServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := &mockService{err: errors.New("service failed")}
	h := New(svc)
	r := gin.New()
	r.GET("/events/:job_id", h.GetByJobID)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/events/job-1", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestGetAll_Returns400ForInvalidLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := New(&mockService{})
	r := gin.New()
	r.GET("/events", h.GetAll)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/events?limit=bad", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestHealth_Returns200(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := New(&mockService{})
	r := gin.New()
	r.GET("/health", h.Health)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestHealth_Returns503WhenUnhealthy(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := New(&mockService{
		health: models.HealthStatus{
			Healthy:  false,
			Status:   "unhealthy",
			Redis:    "ok",
			Postgres: "error",
		},
	})
	r := gin.New()
	r.GET("/health", h.Health)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}
