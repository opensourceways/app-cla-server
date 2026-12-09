package pdfratelimitimpl

import "time"

// Config holds configuration for the template PDF IP rate limiter.
// Defaults are intentionally looser than the verification-code limiter:
// template downloads are public, cheap enough per request, and legitimately
// repeated when distributing templates.
type Config struct {
	// Threshold is the maximum number of template PDF requests allowed
	// per client IP within the Window. Default 300.
	Threshold int64 `json:"threshold"`
	// Window is the rate-limiting time window in seconds. Default 60.
	Window int64 `json:"window"`
}

func (cfg *Config) SetDefault() {
	if cfg.Threshold <= 0 {
		cfg.Threshold = 300
	}

	if cfg.Window <= 0 {
		cfg.Window = 60
	}
}

func (cfg *Config) window() time.Duration {
	return time.Duration(cfg.Window) * time.Second
}
