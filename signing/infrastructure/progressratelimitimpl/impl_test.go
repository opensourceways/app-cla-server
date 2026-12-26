package progressratelimitimpl

import (
	"errors"
	"testing"
	"time"
)

const testProgressClientIP = "1.2.3.4"

type mockProgressDao struct {
	counts          map[string]int64
	incrErr         error
	expiry          time.Duration
	expireErr       error
	expired         bool
	expireCallCount int
}

func newMockProgressDao() *mockProgressDao {
	return &mockProgressDao{counts: make(map[string]int64)}
}

func (m *mockProgressDao) Incr(key string) (int64, error) {
	if m.incrErr != nil {
		return 0, m.incrErr
	}
	m.counts[key]++
	return m.counts[key], nil
}

func (m *mockProgressDao) Expire(key string, expire time.Duration) error {
	if m.expireErr != nil {
		return m.expireErr
	}
	m.expiry = expire
	m.expired = true
	m.expireCallCount++
	return nil
}

func TestProgressRateLimiterAllowsWithinThreshold(t *testing.T) {
	cfg := &Config{Threshold: 3, Window: 60}
	l := NewProgressRateLimiter(newMockProgressDao(), cfg)

	for i := 1; i <= 3; i++ {
		allowed, err := l.Allow(testProgressClientIP)
		if err != nil || !allowed {
			t.Fatalf("request %d should be allowed, got allowed=%v err=%v", i, allowed, err)
		}
	}
}

func TestProgressRateLimiterRejectsAboveThreshold(t *testing.T) {
	cfg := &Config{Threshold: 2, Window: 60}
	l := NewProgressRateLimiter(newMockProgressDao(), cfg)

	l.Allow(testProgressClientIP)
	l.Allow(testProgressClientIP)

	allowed, err := l.Allow(testProgressClientIP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Error("request above threshold should be rejected")
	}
}

func TestProgressRateLimiterCountsPerIP(t *testing.T) {
	cfg := &Config{Threshold: 1, Window: 60}
	l := NewProgressRateLimiter(newMockProgressDao(), cfg)

	if allowed, _ := l.Allow("1.1.1.1"); !allowed {
		t.Error("first request from 1.1.1.1 should be allowed")
	}
	if allowed, _ := l.Allow("2.2.2.2"); !allowed {
		t.Error("first request from 2.2.2.2 should be allowed")
	}
	if allowed, _ := l.Allow("1.1.1.1"); allowed {
		t.Error("second request from 1.1.1.1 should be rejected")
	}
}

func TestProgressRateLimiterSetsExpiryOnFirstRequestOnly(t *testing.T) {
	cfg := &Config{Threshold: 10, Window: 60}
	dao := newMockProgressDao()
	l := NewProgressRateLimiter(dao, cfg)

	l.Allow(testProgressClientIP)
	if dao.expireCallCount != 1 {
		t.Errorf("Expire should be called once on first request, got %d", dao.expireCallCount)
	}
	if dao.expiry != time.Minute {
		t.Errorf("expiry should be the configured window, got %v", dao.expiry)
	}

	l.Allow(testProgressClientIP)
	if dao.expireCallCount != 1 {
		t.Errorf("Expire should not be called again, got %d", dao.expireCallCount)
	}
}

func TestProgressRateLimiterPropagatesDaoError(t *testing.T) {
	cfg := &Config{Threshold: 10, Window: 60}
	dao := newMockProgressDao()
	dao.incrErr = errors.New("redis down")
	l := NewProgressRateLimiter(dao, cfg)

	if _, err := l.Allow(testProgressClientIP); err == nil {
		t.Error("dao error should propagate")
	}
}

func TestProgressRateLimiterKeyPrefix(t *testing.T) {
	cfg := &Config{Threshold: 10, Window: 60}
	dao := newMockProgressDao()
	l := NewProgressRateLimiter(dao, cfg)

	l.Allow(testProgressClientIP)

	expectedKey := progressRateLimitKeyPrefix + testProgressClientIP
	if dao.counts[expectedKey] != 1 {
		t.Errorf("key %q count = %d, want 1", expectedKey, dao.counts[expectedKey])
	}
}
