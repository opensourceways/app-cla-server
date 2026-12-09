package pdfratelimitimpl

import "time"

const pdfRateLimitKeyPrefix = "pdf:rate:"

func NewPDFRateLimiter(d dao, cfg *Config) *pdfRateLimiterImpl {
	return &pdfRateLimiterImpl{
		dao:       d,
		threshold: cfg.Threshold,
		window:    cfg.window(),
	}
}

type pdfRateLimiterImpl struct {
	dao       dao
	threshold int64
	window    time.Duration
}

// Allow increments the request counter for the given IP and returns true
// when the request is within the allowed quota. The TTL is set only on the
// first request of each window (fixed window).
func (l *pdfRateLimiterImpl) Allow(ip string) (bool, error) {
	key := pdfRateLimitKeyPrefix + ip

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
