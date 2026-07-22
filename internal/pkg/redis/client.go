package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
)

type Subscriber struct {
	client         *goredis.Client
	channel        string
	logger         zerolog.Logger
	reconnectDelay time.Duration
}

func NewClient(addr, password string, db int) *goredis.Client {
	return goredis.NewClient(&goredis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
}

func NewSubscriber(client *goredis.Client, channel string, reconnectDelay time.Duration, logger zerolog.Logger) *Subscriber {
	if reconnectDelay <= 0 {
		reconnectDelay = 2 * time.Second
	}
	return &Subscriber{
		client:         client,
		channel:        channel,
		logger:         logger,
		reconnectDelay: reconnectDelay,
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
			s.logger.Error().Err(err).Str("channel", s.channel).Msg("redis subscribe failed")
			_ = pubsub.Close()
			if !sleepOrDone(ctx, s.reconnectDelay) {
				return ctx.Err()
			}
			continue
		}

		s.logger.Info().Str("channel", s.channel).Msg("subscribed to redis channel")
		messages := pubsub.Channel()

		for {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return ctx.Err()
			case msg, ok := <-messages:
				if !ok {
					s.logger.Warn().Str("channel", s.channel).Msg("redis subscription closed")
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
