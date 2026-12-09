package repositoryimpl

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

// fakeCacheDAO implements cacheDAO for testing the cache decorator.
type fakeCacheDAO struct {
	mu        sync.Mutex
	keysFn    func(pattern string) ([]string, error)
	delFn     func(keys ...string) error
	delCalled bool
	delWg     sync.WaitGroup
}

func (f *fakeCacheDAO) SetWithExpiry(key string, val interface{}, expiry time.Duration) error {
	return nil
}

func (f *fakeCacheDAO) Get(key string, data interface{}) error {
	return errors.New("not found")
}

func (f *fakeCacheDAO) Keys(pattern string) ([]string, error) {
	return f.keysFn(pattern)
}

func (f *fakeCacheDAO) Del(keys ...string) error {
	f.mu.Lock()
	f.delCalled = true
	f.mu.Unlock()
	f.delWg.Done()
	return f.delFn(keys...)
}

func (f *fakeCacheDAO) IsDocNotExists(err error) bool {
	return false
}

func newFakeCacheDAOWithKeys(keys []string) *fakeCacheDAO {
	f := &fakeCacheDAO{
		keysFn: func(pattern string) ([]string, error) {
			return keys, nil
		},
		delFn: func(keys ...string) error {
			return nil
		},
	}
	return f
}

const (
	testApprovalCacheKey    = "corp_signing:page:link1:1:10:false:"
	msgUpdateApprovalStatus = "UpdateApprovalStatus returned unexpected error: %v"
)

func newApprovalCacheTestCS(approvalStatus string, version int) *domain.CorpSigning {
	return &domain.CorpSigning{
		Id:             "abc123",
		Version:        version,
		Link:           domain.LinkInfo{Id: "link1", CLAInfo: domain.CLAInfo{CLAId: "cla1", Language: dp.CreateLanguage("en")}},
		ApprovalStatus: approvalStatus,
	}
}

func newApprovalCacheTestDAO(updateFn func(filter, doc bson.M, version int) error, docNotExists bool) *fakeDAO {
	return &fakeDAO{
		docIdFilterFn: func(s string) (bson.M, error) {
			return bson.M{"_id": s}, nil
		},
		updateDocFn: func(filter, doc bson.M, version int) error {
			if updateFn != nil {
				return updateFn(filter, doc, version)
			}
			return nil
		},
		docNotExists: docNotExists,
	}
}

// TestCachedCorpSigningUpdateApprovalStatusInvalidateOnSuccess verifies that
// a successful UpdateApprovalStatus triggers cache invalidation via
// invalidateLink, consistent with all other write-through methods.
func TestCachedCorpSigningUpdateApprovalStatusInvalidateOnSuccess(t *testing.T) {
	cache := newFakeCacheDAOWithKeys([]string{testApprovalCacheKey})
	cache.delWg.Add(1)

	c := NewCachedCorpSigning(newApprovalCacheTestDAO(nil, false), cache)

	cs := newApprovalCacheTestCS(domain.ApprovalStatusApproved, 0)

	if err := c.UpdateApprovalStatus(cs); err != nil {
		t.Fatalf(msgUpdateApprovalStatus, err)
	}

	done := make(chan struct{})
	go func() {
		cache.delWg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for cache invalidation: Del was not called")
	}

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if !cache.delCalled {
		t.Error("expected Del to be called after successful UpdateApprovalStatus, but it was not")
	}
}

// TestCachedCorpSigningUpdateApprovalStatusNoInvalidateOnFailure verifies that
// a failed UpdateApprovalStatus does NOT trigger cache invalidation.
func TestCachedCorpSigningUpdateApprovalStatusNoInvalidateOnFailure(t *testing.T) {
	cache := newFakeCacheDAOWithKeys([]string{testApprovalCacheKey})

	repoErr := errors.New("db connection lost")

	c := NewCachedCorpSigning(newApprovalCacheTestDAO(func(filter, doc bson.M, version int) error {
		return repoErr
	}, false), cache)

	cs := newApprovalCacheTestCS(domain.ApprovalStatusRejected, 0)

	if err := c.UpdateApprovalStatus(cs); err == nil {
		t.Fatal("expected UpdateApprovalStatus to return error, but got nil")
	}

	time.Sleep(100 * time.Millisecond)

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.delCalled {
		t.Error("Del should NOT be called when UpdateApprovalStatus fails")
	}
}

// TestCachedCorpSigningUpdateApprovalStatusInvalidateWithEmptyKeys verifies
// that invalidateLink handles the case where no cache keys exist (no-op).
func TestCachedCorpSigningUpdateApprovalStatusInvalidateWithEmptyKeys(t *testing.T) {
	cache := &fakeCacheDAO{
		keysFn: func(pattern string) ([]string, error) {
			return nil, nil
		},
		delFn: func(keys ...string) error {
			return nil
		},
	}

	c := NewCachedCorpSigning(newApprovalCacheTestDAO(nil, false), cache)

	cs := newApprovalCacheTestCS(domain.ApprovalStatusPending, 0)

	if err := c.UpdateApprovalStatus(cs); err != nil {
		t.Fatalf(msgUpdateApprovalStatus, err)
	}

	time.Sleep(100 * time.Millisecond)

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.delCalled {
		t.Error("Del should NOT be called when there are no cache keys to invalidate")
	}
}

// TestCachedCorpSigningUpdateApprovalStatusVersionMismatch verifies that a
// stale version makes UpdateDoc fail, the error is mapped to a concurrent
// updating error, and the cache is not invalidated.
func TestCachedCorpSigningUpdateApprovalStatusVersionMismatch(t *testing.T) {
	cache := newFakeCacheDAOWithKeys([]string{"corp_signing:page:link1:1:10:false:"})

	c := NewCachedCorpSigning(newApprovalCacheTestDAO(func(filter, doc bson.M, version int) error {
		return errors.New("doc not exists")
	}, true), cache)

	cs := newApprovalCacheTestCS(domain.ApprovalStatusApproved, 5)

	err := c.UpdateApprovalStatus(cs)
	if err == nil {
		t.Fatal("expected concurrent updating error, got nil")
	}
	if !commonRepo.IsErrorConcurrentUpdating(err) {
		t.Errorf("expected concurrent updating error, got %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.delCalled {
		t.Error("Del should NOT be called when UpdateApprovalStatus fails on version mismatch")
	}
}
