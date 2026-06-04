// Package config loads server settings from the environment, with defaults and
// startup validation (fail fast on a bad value).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
	MaxBodyBytes      int64
	AgreementBaseURL  string
}

// Load reads config from the environment, collecting all errors so they surface
// together. A bad value yields an error and no Config: config errors should fail
// startup, not be papered over.
func Load() (Config, error) {
	var l loader
	cfg := Config{
		Addr:              getString("ADDR", ":8080"),
		AgreementBaseURL:  getString("AGREEMENT_BASE_URL", ""),
		ReadHeaderTimeout: l.duration("READ_HEADER_TIMEOUT", 5*time.Second),
		ReadTimeout:       l.duration("READ_TIMEOUT", 15*time.Second),
		WriteTimeout:      l.duration("WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:       l.duration("IDLE_TIMEOUT", 60*time.Second),
		ShutdownTimeout:   l.duration("SHUTDOWN_TIMEOUT", 30*time.Second),
		MaxBodyBytes:      l.int64("MAX_BODY_BYTES", 1<<20),
	}
	if err := l.err(); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// loader parses environment values and accumulates any errors on itself, so the
// parse helpers return a clean value (not an extra *[]error out-parameter). Load
// checks loader.err() once at the end.
type loader struct {
	errs []error
}

func (l *loader) err() error { return errors.Join(l.errs...) }

// duration reads a positive time.Duration, falling back to def when unset. A
// malformed or non-positive value is recorded and def is returned.
func (l *loader) duration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: %w", key, err))
		return def
	}
	if d <= 0 {
		l.errs = append(l.errs, fmt.Errorf("%s: must be positive", key))
		return def
	}
	return d
}

// int64 reads a positive int64, falling back to def when unset. A malformed or
// non-positive value is recorded and def is returned.
func (l *loader) int64(key string, def int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: %w", key, err))
		return def
	}
	if n <= 0 {
		l.errs = append(l.errs, fmt.Errorf("%s: must be positive", key))
		return def
	}
	return n
}

func getString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
