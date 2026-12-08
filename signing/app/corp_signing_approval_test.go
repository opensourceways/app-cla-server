package app

import (
	"errors"
	"testing"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
)

type fakeCorpSigningRepoForApproval struct {
	repository.CorpSigning

	findFn                 func(index string) (domain.CorpSigning, error)
	updateApprovalStatusFn func(cs *domain.CorpSigning) error

	updateApprovalStatusCalls int
	lastApprovalStatus        string
}

func (f *fakeCorpSigningRepoForApproval) Find(index string) (domain.CorpSigning, error) {
	if f.findFn != nil {
		return f.findFn(index)
	}
	return domain.CorpSigning{}, nil
}

func (f *fakeCorpSigningRepoForApproval) UpdateApprovalStatus(cs *domain.CorpSigning) error {
	f.updateApprovalStatusCalls++
	f.lastApprovalStatus = cs.ApprovalStatus
	if f.updateApprovalStatusFn != nil {
		return f.updateApprovalStatusFn(cs)
	}
	return nil
}

func newCorpSigningServiceForApprovalTest(
	repo *fakeCorpSigningRepoForApproval,
	linkRepo repository.Link,
) *corpSigningService {
	return &corpSigningService{
		repo:     repo,
		linkRepo: linkRepo,
	}
}

const msgUpdateApprovalStatusErrCode = "UpdateApprovalStatus: expected error code %q, got %v"

// ---- UpdateApprovalStatus ----

func TestUpdateApprovalStatusApprove(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
			}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	if err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusApproved); err != nil {
		t.Fatalf("UpdateApprovalStatus: unexpected error %v", err)
	}
	if repo.updateApprovalStatusCalls != 1 {
		t.Errorf("UpdateApprovalStatus calls: got %d, want 1", repo.updateApprovalStatusCalls)
	}
	if repo.lastApprovalStatus != domain.ApprovalStatusApproved {
		t.Errorf("last approval status: got %q, want %q", repo.lastApprovalStatus, domain.ApprovalStatusApproved)
	}
}

func TestUpdateApprovalStatusReject(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
			}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	if err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusRejected); err != nil {
		t.Fatalf("UpdateApprovalStatus: unexpected error %v", err)
	}
	if repo.lastApprovalStatus != domain.ApprovalStatusRejected {
		t.Errorf("last approval status: got %q, want %q", repo.lastApprovalStatus, domain.ApprovalStatusRejected)
	}
}

func TestUpdateApprovalStatusNotFound(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{}, commonRepo.NewErrorResourceNotFound(errors.New("not found"))
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusApproved)
	if err == nil {
		t.Fatal("UpdateApprovalStatus: expected error for missing corp signing, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningNotFound) {
		t.Errorf(msgUpdateApprovalStatusErrCode, domain.ErrorCodeCorpSigningNotFound, err)
	}
	if repo.updateApprovalStatusCalls != 0 {
		t.Errorf("UpdateApprovalStatus should not be called when Find fails, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusNoPermission(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
			}, nil
		},
	}

	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{Id: linkId, Submitter: "other-user"}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, linkRepo)

	err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusApproved)
	if err == nil {
		t.Fatal("UpdateApprovalStatus: expected permission error, got nil")
	}
	if repo.updateApprovalStatusCalls != 0 {
		t.Errorf("UpdateApprovalStatus should not be called when permission check fails, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusInvalidStatus(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
			}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, "unknown")
	if err == nil {
		t.Fatal("UpdateApprovalStatus: expected error for invalid status, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningInvalidApprovalStatus) {
		t.Errorf(msgUpdateApprovalStatusErrCode, domain.ErrorCodeCorpSigningInvalidApprovalStatus, err)
	}
	if repo.updateApprovalStatusCalls != 0 {
		t.Errorf("UpdateApprovalStatus should not be called for invalid status, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusUnchanged(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusApproved,
			}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusApproved)
	if err == nil {
		t.Fatal("UpdateApprovalStatus: expected unchanged error, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningApprovalUnchanged) {
		t.Errorf(msgUpdateApprovalStatusErrCode, domain.ErrorCodeCorpSigningApprovalUnchanged, err)
	}
	if repo.updateApprovalStatusCalls != 0 {
		t.Errorf("UpdateApprovalStatus should not be called when unchanged, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusFindError(t *testing.T) {
	findErr := errors.New("db error")
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{}, findErr
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	if err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusApproved); err == nil {
		t.Error("UpdateApprovalStatus should propagate Find error")
	}
	if repo.updateApprovalStatusCalls != 0 {
		t.Errorf("UpdateApprovalStatus should not be called when Find fails, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusRepoUpdateError(t *testing.T) {
	updateErr := errors.New("update failed")
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
			}, nil
		},
		updateApprovalStatusFn: func(cs *domain.CorpSigning) error {
			return updateErr
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	if err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, -1, domain.ApprovalStatusApproved); err == nil {
		t.Error("UpdateApprovalStatus should propagate UpdateApprovalStatus repo error")
	}
	if repo.updateApprovalStatusCalls != 1 {
		t.Errorf("UpdateApprovalStatus should be called once, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusVersionMismatch(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
				Version:        5,
			}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, 4, domain.ApprovalStatusApproved)
	if err == nil {
		t.Fatal("UpdateApprovalStatus: expected version mismatch error, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningVersionMismatch) {
		t.Errorf(msgUpdateApprovalStatusErrCode, domain.ErrorCodeCorpSigningVersionMismatch, err)
	}
	if repo.updateApprovalStatusCalls != 0 {
		t.Errorf("UpdateApprovalStatus should not be called on version mismatch, got %d calls", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusVersionMatchSucceeds(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
				Version:        5,
			}, nil
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	if err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, 5, domain.ApprovalStatusApproved); err != nil {
		t.Fatalf("UpdateApprovalStatus with matching version: unexpected error %v", err)
	}
	if repo.updateApprovalStatusCalls != 1 {
		t.Errorf("UpdateApprovalStatus calls: got %d, want 1", repo.updateApprovalStatusCalls)
	}
}

func TestUpdateApprovalStatusConcurrentUpdateMapsToVersionMismatch(t *testing.T) {
	repo := &fakeCorpSigningRepoForApproval{
		findFn: func(index string) (domain.CorpSigning, error) {
			return domain.CorpSigning{
				Id:             index,
				Link:           domain.LinkInfo{Id: testLinkId},
				ApprovalStatus: domain.ApprovalStatusPending,
				Version:        5,
			}, nil
		},
		updateApprovalStatusFn: func(cs *domain.CorpSigning) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New("concurrent update"))
		},
	}

	s := newCorpSigningServiceForApprovalTest(repo, &fakeLinkRepo{})

	err := s.UpdateApprovalStatus(testCommunityManagerUserId, testSigningId, 5, domain.ApprovalStatusApproved)
	if err == nil {
		t.Fatal("UpdateApprovalStatus: expected concurrent update error, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningVersionMismatch) {
		t.Errorf("concurrent update should map to %q, got %v", domain.ErrorCodeCorpSigningVersionMismatch, err)
	}
	if repo.updateApprovalStatusCalls != 1 {
		t.Errorf("UpdateApprovalStatus should be called once, got %d calls", repo.updateApprovalStatusCalls)
	}
}

// ---- resolveApprovalStatus helper ----

func TestResolveApprovalStatusHelper(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		adminEmpty bool
		wantStatus string
	}{
		{"explicit approved", domain.ApprovalStatusApproved, true, domain.ApprovalStatusApproved},
		{"explicit rejected", domain.ApprovalStatusRejected, true, domain.ApprovalStatusRejected},
		{"explicit pending", domain.ApprovalStatusPending, true, domain.ApprovalStatusPending},
		{"empty with admin → approved", "", false, domain.ApprovalStatusApproved},
		{"empty without admin → pending", "", true, domain.ApprovalStatusPending},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveApprovalStatus(tt.status, tt.adminEmpty)
			if got != tt.wantStatus {
				t.Errorf("resolveApprovalStatus: got %q, want %q", got, tt.wantStatus)
			}
		})
	}
}
