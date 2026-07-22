package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"

	"metrics-server/internal/config"
	"metrics-server/internal/handler"
	"metrics-server/internal/pkg/postgres"
	redisclient "metrics-server/internal/pkg/redis"
	"metrics-server/internal/repository"
	"metrics-server/internal/service"
)

func main() {
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()

	cfg, err := config.Load()
	if err != nil {
		logger.Error().Err(err).Msg("failed to load config")
		os.Exit(1)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(rootCtx, cfg.DatabaseURL, cfg.DBMaxConns, cfg.DBMinConns)
	if err != nil {
		logger.Error().Err(err).Msg("failed to connect to postgres")
		os.Exit(1)
	}
	defer pool.Close()

	if err := postgres.RunMigrations(rootCtx, pool, cfg.MigrationsDir); err != nil {
		logger.Error().Err(err).Msg("failed to run migrations")
		os.Exit(1)
	}

	store := repository.NewStore(pool)
	redisClient := redisclient.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer redisClient.Close()

	redisSub := redisclient.NewSubscriber(redisClient, cfg.RedisChannel, cfg.RedisReconnectDelay, logger)
	svc := service.NewEventService(
		store,
		redisSub,
		service.WithChannel(cfg.RedisChannel),
		service.WithLogger(logger),
		service.WithMaxPayloadBytes(cfg.MaxPayloadBytes),
	)
	h := handler.New(svc)

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	h.RegisterRoutes(router)

	var ingestionWG sync.WaitGroup
	ingestionWG.Add(1)
	go func() {
		defer ingestionWG.Done()
		if err := svc.StartIngestion(rootCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error().Err(err).Msg("event ingestion stopped")
		}
	}()

	server := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      router,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	go func() {
		logger.Info().Str("addr", cfg.HTTPAddr).Msg("metrics server listening")
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error().Err(err).Msg("http server failed")
			stop()
		}
	}()

	<-rootCtx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error().Err(err).Msg("http shutdown failed")
		os.Exit(1)
	}

	waitDone := make(chan struct{})
	go func() {
		ingestionWG.Wait()
		close(waitDone)
	}()

	select {
	case <-waitDone:
	case <-time.After(cfg.ShutdownTimeout):
		logger.Warn().Msg("timed out waiting for ingestion shutdown")
	}

	logger.Info().Msg("metrics server stopped")
}
