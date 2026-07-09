package redis

import (
	"context"
	"log/slog"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type Subscriber struct {
	client         *goredis.Client
	channel        string
	logger         *slog.Logger
	reconnectDelay time.Duration
}

func NewClient(addr, password string, db int) *goredis.Client {
	return goredis.NewClient(&goredis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
}

func NewSubscriber(client *goredis.Client, channel string, logger *slog.Logger) *Subscriber {
	if logger == nil {
		logger = slog.Default()
	}

	return &Subscriber{
		client:         client,
		channel:        channel,
		logger:         logger,
		reconnectDelay: 2 * time.Second,
	}
}

func (s *Subscriber) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

func (s *Subscriber) Listen(ctx context.Context, fn func(payload []byte)) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		pubsub := s.client.Subscribe(ctx, s.channel)
		if err := pubsub.Ping(ctx); err != nil {
			s.logger.Error("redis subscribe failed", "channel", s.channel, "error", err)
			_ = pubsub.Close()
			if !sleepOrDone(ctx, s.reconnectDelay) {
				return ctx.Err()
			}
			continue
		}

		s.logger.Info("subscribed to redis channel", "channel", s.channel)
		messages := pubsub.Channel()

		for {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return ctx.Err()
			case msg, ok := <-messages:
				if !ok {
					s.logger.Warn("redis subscription closed", "channel", s.channel)
					_ = pubsub.Close()
					if !sleepOrDone(ctx, s.reconnectDelay) {
						return ctx.Err()
					}
					goto reconnect
				}
				fn([]byte(msg.Payload))
			}
		}

	reconnect:
	}
}

func sleepOrDone(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
