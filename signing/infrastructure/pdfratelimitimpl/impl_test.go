package pdfratelimitimpl

import (
	"errors"
	"testing"
	"time"
)

const testClientIP = "1.2.3.4"

type mockDao struct {
	counts          map[string]int64
	incrErr         error
	expiry          time.Duration
	expireErr       error
	expired         bool
	expireCallCount int
}

func newMockDao() *mockDao {
	return &mockDao{counts: make(map[string]int64)}
}

func (m *mockDao) Incr(key string) (int64, error) {
	if m.incrErr != nil {
		return 0, m.incrErr
	}
	m.counts[key]++
	return m.counts[key], nil
}

func (m *mockDao) Expire(key string, expire time.Duration) error {
	if m.expireErr != nil {
		return m.expireErr
	}
	m.expiry = expire
	m.expired = true
	m.expireCallCount++
	return nil
}

func TestPDFRateLimiterAllowsWithinThreshold(t *testing.T) {
	cfg := &Config{Threshold: 3, Window: 60}
	l := NewPDFRateLimiter(newMockDao(), cfg)

	for i := 1; i <= 3; i++ {
		allowed, err := l.Allow(testClientIP)
		if err != nil || !allowed {
			t.Fatalf("request %d should be allowed, got allowed=%v err=%v", i, allowed, err)
		}
	}
}

func TestPDFRateLimiterRejectsAboveThreshold(t *testing.T) {
	cfg := &Config{Threshold: 2, Window: 60}
	l := NewPDFRateLimiter(newMockDao(), cfg)

	l.Allow(testClientIP)
	l.Allow(testClientIP)

	allowed, err := l.Allow(testClientIP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Error("request above threshold should be rejected")
	}
}

func TestPDFRateLimiterCountsPerIP(t *testing.T) {
	cfg := &Config{Threshold: 1, Window: 60}
	l := NewPDFRateLimiter(newMockDao(), cfg)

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

func TestPDFRateLimiterSetsExpiryOnFirstRequestOnly(t *testing.T) {
	cfg := &Config{Threshold: 10, Window: 60}
	dao := newMockDao()
	l := NewPDFRateLimiter(dao, cfg)

	l.Allow(testClientIP)
	if dao.expireCallCount != 1 {
		t.Errorf("Expire should be called once on first request, got %d", dao.expireCallCount)
	}
	if dao.expiry != time.Minute {
		t.Errorf("expiry should be the configured window, got %v", dao.expiry)
	}

	l.Allow(testClientIP)
	if dao.expireCallCount != 1 {
		t.Errorf("Expire should not be called again, got %d", dao.expireCallCount)
	}
}

func TestPDFRateLimiterPropagatesDaoError(t *testing.T) {
	cfg := &Config{Threshold: 10, Window: 60}
	dao := newMockDao()
	dao.incrErr = errors.New("redis down")
	l := NewPDFRateLimiter(dao, cfg)

	if _, err := l.Allow(testClientIP); err == nil {
		t.Error("dao error should propagate")
	}
}
