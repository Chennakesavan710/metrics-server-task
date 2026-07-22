# Metrics Server Submission Report

## Project Summary

This project implements the Metrics Event Ingestion Server from the PRD. It is a lightweight Go service that listens to a configurable Redis Pub/Sub channel, validates incoming JSON events, stores them in PostgreSQL using JSONB, and exposes minimal Gin HTTP APIs for health checks and event queries.

## Requirements Coverage

| ID | PRD Requirement | Implementation |
| --- | --- | --- |
| FR-01 | Subscribe to configurable Redis Pub/Sub channel on startup | `cmd/server/main.go` starts ingestion with `REDIS_CHANNEL`; `internal/pkg/redis/client.go` subscribes to the channel. |
| FR-02 | Parse incoming messages as JSON and store in PostgreSQL | `internal/service/service.go` validates JSON and calls repository `Save`. |
| FR-03 | Store `job_id`, channel, raw JSONB payload, and received timestamp | `migrations/000001_create_job_events.up.sql` defines the required columns; `internal/repository/database.go` inserts them. |
| FR-04 | Expose `GET /health` returning 200 OK | `internal/handler/handler.go` registers `/health`; it returns 200 only when Redis and Postgres are healthy. |
| FR-05 | Expose `GET /events/:job_id` | `internal/handler/handler.go` and `internal/repository/database.go` implement job-specific event retrieval. |
| FR-06 | Expose `GET /events` with optional `channel` and `limit` | Handler parses query parameters and repository filters by channel when supplied. |
| FR-07 | Reconnect to Redis automatically on connection loss | Redis subscriber loop reconnects after subscription failure/closure. |
| FR-08 | Log failed DB writes without dropping silently | Service retries failed saves with bounded backoff and logs each failure using `zerolog`. |
| FR-09 | Run database migrations on startup | `cmd/server/main.go` calls `postgres.RunMigrations` before starting HTTP service. |

## Architecture

The project follows the clean architecture guidance in the PRD:

- `internal/handler` owns the HTTP layer and defines the service interface it consumes.
- `internal/service` owns business logic and defines repository/subscriber interfaces it consumes.
- `internal/repository` implements PostgreSQL data access.
- `internal/pkg/postgres` owns PostgreSQL connection bootstrapping only.
- `internal/pkg/redis` implements Redis Pub/Sub subscription.
- `cmd/server/main.go` wires all concrete dependencies together.

## Mentor Feedback Updates

- Replaced `slog` with `github.com/rs/zerolog`.
- Moved the concrete repository implementation from `internal/pkg/postgres` to `internal/repository`.
- Updated `/health` to check both Redis and Postgres and return `503 Service Unavailable` when unhealthy.
- Added bounded retry with backoff around failed database writes.
- Added graceful shutdown waiting for the ingestion goroutine.
- Added env-driven HTTP timeout settings.
- Added env-driven Redis reconnect delay and Postgres pool sizing.
- Added a maximum payload size guard before JSON validation.

## Validation Performed

Commands used:

```powershell
go test ./...
go build ./cmd/server
docker compose up --build
curl.exe http://localhost:8080/health
```

Expected health output:

```json
{"status":"ok","redis":"ok","postgres":"ok"}
```

Manual ingestion test:

```powershell
docker compose exec redis redis-cli PUBLISH metrics.events '{"job_id":"job-123","status":"started","duration_ms":42}'
curl.exe http://localhost:8080/events/job-123
```

Expected event response contains:

- `job_id`: `job-123`
- `channel`: `metrics.events`
- `payload`: original JSON event
- `received_at`: timestamp generated when event was received

## Notes

- Docker Compose starts PostgreSQL, Redis, and the metrics server for local verification.
- The service stores the complete raw event payload in a JSONB column to support schema flexibility.
- Unit tests use mocks instead of real Redis/Postgres, as required by the PRD testing approach.
