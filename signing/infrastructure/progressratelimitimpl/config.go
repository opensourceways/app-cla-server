package progressratelimitimpl

import "time"

// Config holds configuration for the corp signing progress IP rate limiter.
// Defaults are tighter than the verification-code limiter because the
// progress endpoint is unauthenticated and exposes applicant data, so it
// must resist email-enumeration attempts more aggressively.
type Config struct {
	// Threshold is the maximum number of progress queries allowed per client
	// IP within the Window. Default 30.
	Threshold int64 `json:"threshold"`
	// Window is the rate-limiting time window in seconds. Default 60.
	Window int64 `json:"window"`
}

func (cfg *Config) SetDefault() {
	if cfg.Threshold <= 0 {
		cfg.Threshold = 30
	}

	if cfg.Window <= 0 {
		cfg.Window = 60
	}
}

func (cfg *Config) window() time.Duration {
	return time.Duration(cfg.Window) * time.Second
}
