FROM golang:1.25-alpine AS build

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /metrics-server ./cmd/server

FROM gcr.io/distroless/static-debian12

WORKDIR /app

COPY --from=build /metrics-server /metrics-server
COPY migrations ./migrations

EXPOSE 8080

ENTRYPOINT ["/metrics-server"]
