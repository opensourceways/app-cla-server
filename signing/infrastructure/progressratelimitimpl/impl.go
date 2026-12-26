package progressratelimitimpl

import "time"

const progressRateLimitKeyPrefix = "progress:rate:"

func NewProgressRateLimiter(d dao, cfg *Config) *progressRateLimiterImpl {
	return &progressRateLimiterImpl{
		dao:       d,
		threshold: cfg.Threshold,
		window:    cfg.window(),
	}
}

type progressRateLimiterImpl struct {
	dao       dao
	threshold int64
	window    time.Duration
}

// Allow increments the request counter for the given IP and returns true
// when the request is within the allowed quota. The TTL is set only on the
// first request of each window (fixed window).
func (l *progressRateLimiterImpl) Allow(ip string) (bool, error) {
	key := progressRateLimitKeyPrefix + ip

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
