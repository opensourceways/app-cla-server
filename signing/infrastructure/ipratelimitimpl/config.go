package ipratelimitimpl

import "time"

// Config holds the per-IP rate limit settings loaded from the application
// config; unset values fall back to the defaults passed to NewIPRateLimiter.
type Config struct {
	// Threshold is the maximum number of requests allowed per client IP
	// within the Window.
	Threshold int64 `json:"threshold"`
	// Window is the rate-limiting time window in seconds.
	Window int64 `json:"window"`
}

func (cfg *Config) window() time.Duration {
	return time.Duration(cfg.Window) * time.Second
}
