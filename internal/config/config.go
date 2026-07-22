package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr            string
	DatabaseURL         string
	RedisAddr           string
	RedisPassword       string
	RedisDB             int
	RedisChannel        string
	RedisReconnectDelay time.Duration
	MigrationsDir       string
	DBMaxConns          int32
	DBMinConns          int32
	MaxPayloadBytes     int
	ReadTimeout         time.Duration
	WriteTimeout        time.Duration
	ShutdownTimeout     time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:      getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		RedisAddr:     getenv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),
		RedisChannel:  getenv("REDIS_CHANNEL", "metrics.events"),
		MigrationsDir: getenv("MIGRATIONS_DIR", "migrations"),
	}

	redisDB, err := getenvInt("REDIS_DB", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.RedisDB = redisDB

	redisReconnectDelay, err := getenvDurationMS("REDIS_RECONNECT_DELAY_MS", 2*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.RedisReconnectDelay = redisReconnectDelay

	dbMaxConns, err := getenvInt("DB_MAX_CONNS", 10)
	if err != nil {
		return Config{}, err
	}
	cfg.DBMaxConns = int32(dbMaxConns)

	dbMinConns, err := getenvInt("DB_MIN_CONNS", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.DBMinConns = int32(dbMinConns)

	maxPayloadBytes, err := getenvInt("MAX_PAYLOAD_BYTES", 1048576)
	if err != nil {
		return Config{}, err
	}
	cfg.MaxPayloadBytes = maxPayloadBytes

	readTimeout, err := getenvDurationSeconds("READ_TIMEOUT_SECONDS", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.ReadTimeout = readTimeout

	writeTimeout, err := getenvDurationSeconds("WRITE_TIMEOUT_SECONDS", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.WriteTimeout = writeTimeout

	shutdownTimeout, err := getenvDurationSeconds("SHUTDOWN_TIMEOUT_SECONDS", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.ShutdownTimeout = shutdownTimeout

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if c.RedisChannel == "" {
		return errors.New("REDIS_CHANNEL is required")
	}
	if c.MigrationsDir == "" {
		return errors.New("MIGRATIONS_DIR is required")
	}
	if c.RedisReconnectDelay <= 0 {
		return errors.New("REDIS_RECONNECT_DELAY_MS must be positive")
	}
	if c.DBMaxConns <= 0 {
		return errors.New("DB_MAX_CONNS must be positive")
	}
	if c.DBMinConns < 0 {
		return errors.New("DB_MIN_CONNS cannot be negative")
	}
	if c.DBMinConns > c.DBMaxConns {
		return errors.New("DB_MIN_CONNS cannot be greater than DB_MAX_CONNS")
	}
	if c.MaxPayloadBytes <= 0 {
		return errors.New("MAX_PAYLOAD_BYTES must be positive")
	}
	if c.ReadTimeout <= 0 {
		return errors.New("READ_TIMEOUT_SECONDS must be positive")
	}
	if c.WriteTimeout <= 0 {
		return errors.New("WRITE_TIMEOUT_SECONDS must be positive")
	}
	if c.ShutdownTimeout <= 0 {
		return errors.New("SHUTDOWN_TIMEOUT_SECONDS must be positive")
	}
	return nil
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func getenvInt(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func getenvDurationSeconds(key string, fallback time.Duration) (time.Duration, error) {
	value, err := getenvInt(key, int(fallback/time.Second))
	if err != nil {
		return 0, err
	}
	return time.Duration(value) * time.Second, nil
}

func getenvDurationMS(key string, fallback time.Duration) (time.Duration, error) {
	value, err := getenvInt(key, int(fallback/time.Millisecond))
	if err != nil {
		return 0, err
	}
	return time.Duration(value) * time.Millisecond, nil
}
