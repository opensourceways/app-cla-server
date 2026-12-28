package ipratelimitimpl

import "time"

// NewIPRateLimiter creates a fixed-window per-IP rate limiter that counts
// requests in redis under "<keyPrefix><ip>". Zero values in cfg fall back
// to the given defaults.
func NewIPRateLimiter(d dao, keyPrefix string, cfg *Config, defaultThreshold, defaultWindow int64) *ipRateLimiterImpl {
	l := &ipRateLimiterImpl{
		dao:       d,
		keyPrefix: keyPrefix,
		threshold: cfg.Threshold,
		window:    cfg.window(),
	}

	if l.threshold <= 0 {
		l.threshold = defaultThreshold
	}

	if l.window <= 0 {
		l.window = time.Duration(defaultWindow) * time.Second
	}

	return l
}

type ipRateLimiterImpl struct {
	dao       dao
	keyPrefix string
	threshold int64
	window    time.Duration
}

// Allow increments the request counter for the given IP and returns true
// when the request is within the allowed quota. The TTL is set only on the
// first request of each window (fixed window).
func (l *ipRateLimiterImpl) Allow(ip string) (bool, error) {
	key := l.keyPrefix + ip

	count, err := l.dao.Incr(key)
	if err != nil {
		return false, err
	}

	if count == 1 {
		if err := l.dao.Expire(key, l.window); err != nil {
			return false, err
		}
	}

	return count <= l.threshold, nil
}
