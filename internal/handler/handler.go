package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"metrics-server/internal/models"
)

type Service interface {
	GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error)
	GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error)
	HealthCheck(ctx context.Context) models.HealthStatus
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(r gin.IRouter) {
	r.GET("/health", h.Health)
	r.GET("/events", h.GetAll)
	r.GET("/events/:job_id", h.GetByJobID)
}

func (h *Handler) Health(c *gin.Context) {
	health := h.svc.HealthCheck(c.Request.Context())
	statusCode := http.StatusOK
	if !health.Healthy {
		statusCode = http.StatusServiceUnavailable
	}

	c.JSON(statusCode, health)
}

func (h *Handler) GetByJobID(c *gin.Context) {
	limit, ok := parseLimit(c)
	if !ok {
		return
	}

	events, err := h.svc.GetByJobID(c.Request.Context(), c.Param("job_id"), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch events"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"events": events})
}

func (h *Handler) GetAll(c *gin.Context) {
	limit, ok := parseLimit(c)
	if !ok {
		return
	}

	events, err := h.svc.GetAll(c.Request.Context(), c.Query("channel"), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch events"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"events": events})
}

func parseLimit(c *gin.Context) (int, bool) {
	rawLimit := c.Query("limit")
	if rawLimit == "" {
		return models.DefaultLimit, true
	}

	limit, err := strconv.Atoi(rawLimit)
	if err != nil || limit <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a positive integer"})
		return 0, false
	}

	return models.NormalizeLimit(limit), true
}
