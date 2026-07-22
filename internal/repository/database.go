package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"metrics-server/internal/models"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Save(ctx context.Context, event models.Event) error {
	receivedAt := event.ReceivedAt
	if receivedAt.IsZero() {
		receivedAt = time.Now().UTC()
	}

	_, err := s.pool.Exec(
		ctx,
		`INSERT INTO job_events (job_id, channel, payload, received_at)
		 VALUES ($1, $2, $3::jsonb, $4)`,
		event.JobID,
		event.Channel,
		string(event.Payload),
		receivedAt,
	)
	return err
}

func (s *Store) GetByJobID(ctx context.Context, jobID string, limit int) ([]models.Event, error) {
	rows, err := s.pool.Query(
		ctx,
		`SELECT id, job_id, channel, payload, received_at
		 FROM job_events
		 WHERE job_id = $1
		 ORDER BY received_at DESC, id DESC
		 LIMIT $2`,
		jobID,
		models.NormalizeLimit(limit),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanEvents(rows)
}

func (s *Store) GetAll(ctx context.Context, channel string, limit int) ([]models.Event, error) {
	if channel == "" {
		rows, err := s.pool.Query(
			ctx,
			`SELECT id, job_id, channel, payload, received_at
			 FROM job_events
			 ORDER BY received_at DESC, id DESC
			 LIMIT $1`,
			models.NormalizeLimit(limit),
		)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		return scanEvents(rows)
	}

	rows, err := s.pool.Query(
		ctx,
		`SELECT id, job_id, channel, payload, received_at
		 FROM job_events
		 WHERE channel = $1
		 ORDER BY received_at DESC, id DESC
		 LIMIT $2`,
		channel,
		models.NormalizeLimit(limit),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanEvents(rows)
}

func scanEvents(rows pgx.Rows) ([]models.Event, error) {
	events := make([]models.Event, 0)
	for rows.Next() {
		var event models.Event
		var payload []byte
		if err := rows.Scan(&event.ID, &event.JobID, &event.Channel, &payload, &event.ReceivedAt); err != nil {
			return nil, err
		}
		event.Payload = json.RawMessage(append([]byte(nil), payload...))
		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}
