package ipratelimitimpl

import (
	"errors"
	"testing"
	"time"
)

const (
	testClientIP  = "1.2.3.4"
	testKeyPrefix = "test:rate:"
)

type mockDao struct {
	counts          map[string]int64
	incrErr         error
	expiry          map[string]time.Duration
	expireErr       error
	expireCallCount int
}

func newMockDao() *mockDao {
	return &mockDao{counts: make(map[string]int64), expiry: make(map[string]time.Duration)}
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
	m.expiry[key] = expire
	m.expireCallCount++
	return nil
}

func newTestLimiter(dao *mockDao, keyPrefix string, threshold int64) *ipRateLimiterImpl {
	return NewIPRateLimiter(dao, keyPrefix, &Config{Threshold: threshold, Window: 60}, 100, 60)
}

func TestAllowWithinThreshold(t *testing.T) {
	l := newTestLimiter(newMockDao(), testKeyPrefix, 3)

	for i := 1; i <= 3; i++ {
		allowed, err := l.Allow(testClientIP)
		if err != nil || !allowed {
			t.Fatalf("request %d should be allowed, got allowed=%v err=%v", i, allowed, err)
		}
	}
}

func TestAllowRejectsAboveThreshold(t *testing.T) {
	l := newTestLimiter(newMockDao(), testKeyPrefix, 2)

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

func TestAllowCountsPerIP(t *testing.T) {
	l := newTestLimiter(newMockDao(), testKeyPrefix, 1)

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

func TestAllowUsesKeyPrefix(t *testing.T) {
	dao := newMockDao()
	l := newTestLimiter(dao, "pdf:rate:", 10)

	l.Allow(testClientIP)

	if _, ok := dao.counts["pdf:rate:1.2.3.4"]; !ok {
		t.Errorf("counter should be stored under the key prefix, got keys %v", dao.counts)
	}
}

func TestExpireSetOnFirstRequestOnly(t *testing.T) {
	dao := newMockDao()
	l := newTestLimiter(dao, testKeyPrefix, 10)

	l.Allow(testClientIP)
	if dao.expireCallCount != 1 {
		t.Errorf("Expire should be called once on first request, got %d", dao.expireCallCount)
	}
	if got := dao.expiry["test:rate:1.2.3.4"]; got != time.Minute {
		t.Errorf("expiry should be the configured window, got %v", got)
	}

	l.Allow(testClientIP)
	if dao.expireCallCount != 1 {
		t.Errorf("Expire should not be called again, got %d", dao.expireCallCount)
	}
}

func TestDaoErrorPropagates(t *testing.T) {
	dao := newMockDao()
	dao.incrErr = errors.New("redis down")
	l := newTestLimiter(dao, testKeyPrefix, 10)

	if _, err := l.Allow(testClientIP); err == nil {
		t.Error("dao error should propagate")
	}
}

func TestZeroConfigFallsBackToDefaults(t *testing.T) {
	dao := newMockDao()
	l := NewIPRateLimiter(dao, testKeyPrefix, &Config{}, 5, 120)

	if l.threshold != 5 {
		t.Errorf("threshold fallback: got %d, want 5", l.threshold)
	}
	if l.window != 120*time.Second {
		t.Errorf("window fallback: got %v, want 120s", l.window)
	}
}
