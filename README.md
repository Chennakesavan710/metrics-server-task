# Metrics Event Ingestion Server

This project implements the PRD for a lightweight Go service that consumes JSON events from Redis Pub/Sub, stores them in PostgreSQL JSONB, and exposes a small Gin HTTP API for health and event queries.

## What We Are Building

- Redis subscriber starts on server boot and listens to a configurable channel.
- Incoming Pub/Sub messages are validated as JSON and must contain a string `job_id`.
- Events are persisted to PostgreSQL with `job_id`, `channel`, raw JSONB payload, and `received_at`.
- Gin exposes `GET /health`, `GET /events/:job_id`, and `GET /events?channel=&limit=`.
- Startup runs SQL migrations automatically.
- Redis subscription reconnects after connection loss.
- Failed database writes are retried with bounded backoff and logged.
- Health checks verify both Redis and PostgreSQL.

## Initial Setup

Install these tools:

- Go 1.25 or newer
- Docker Desktop, optional but recommended for local PostgreSQL and Redis

Create local environment config for reference:

```powershell
Copy-Item .env.example .env
```

Start dependencies:

```powershell
docker compose up -d postgres redis
```

Install Go dependencies:

```powershell
go mod tidy
```

Set local environment variables in PowerShell:

```powershell
$env:DATABASE_URL="postgres://metrics:metrics@localhost:5432/metrics?sslmode=disable"
$env:REDIS_ADDR="localhost:6379"
$env:REDIS_CHANNEL="metrics.events"
```

Run the server:

```powershell
go run ./cmd/server
```

## Environment Variables

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `HTTP_ADDR` | No | `:8080` | Gin HTTP listen address |
| `DATABASE_URL` | Yes | none | PostgreSQL connection string |
| `REDIS_ADDR` | No | `localhost:6379` | Redis host and port |
| `REDIS_PASSWORD` | No | empty | Redis password |
| `REDIS_DB` | No | `0` | Redis database number |
| `REDIS_CHANNEL` | No | `metrics.events` | Pub/Sub channel to subscribe to |
| `REDIS_RECONNECT_DELAY_MS` | No | `2000` | Delay between Redis reconnect attempts |
| `MIGRATIONS_DIR` | No | `migrations` | Directory containing `.up.sql` migrations |
| `DB_MAX_CONNS` | No | `10` | Maximum PostgreSQL pool connections |
| `DB_MIN_CONNS` | No | `0` | Minimum PostgreSQL pool connections |
| `MAX_PAYLOAD_BYTES` | No | `1048576` | Maximum accepted Redis event payload size |
| `READ_TIMEOUT_SECONDS` | No | `10` | HTTP read timeout |
| `WRITE_TIMEOUT_SECONDS` | No | `10` | HTTP write timeout |
| `SHUTDOWN_TIMEOUT_SECONDS` | No | `10` | Graceful shutdown timeout |

## API

Health check:

```powershell
curl.exe http://localhost:8080/health
```

Expected healthy response:

```json
{"status":"ok","redis":"ok","postgres":"ok"}
```

Get all events:

```powershell
curl.exe "http://localhost:8080/events?limit=50"
```

Get events for one job:

```powershell
curl.exe http://localhost:8080/events/job-123
```

Filter events by channel:

```powershell
curl.exe "http://localhost:8080/events?channel=metrics.events&limit=50"
```

## Manual Test

Publish a sample Redis event:

```powershell
docker compose exec redis redis-cli PUBLISH metrics.events '{"job_id":"job-123","status":"started","duration_ms":42}'
```

Confirm it was stored:

```powershell
curl.exe http://localhost:8080/events/job-123
```

## Verification

Run unit tests:

```powershell
go test ./...
```

Build the container:

```powershell
docker build -t metrics-server .
```

Run the full local stack:

```powershell
docker compose up --build
```

## Architecture Notes

- `internal/service` defines the repository and Redis interfaces it consumes.
- `internal/handler` defines the service interface it consumes.
- `internal/repository` implements PostgreSQL event persistence and queries.
- `internal/pkg/postgres` owns PostgreSQL connection bootstrapping.
- Concrete repository and Redis implementations are only wired in `cmd/server/main.go`.
- This keeps the code aligned with the PRD's clean architecture requirement and makes unit tests use mocks instead of real infrastructure.
