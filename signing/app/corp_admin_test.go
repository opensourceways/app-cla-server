package app

import (
	"errors"
	"testing"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain/userservice"
)

type fakeCorpAdminRepo struct {
	fakeCorpSigningRepo

	addAdminFn func(cs *domain.CorpSigning) error

	addAdminCalls int
	lastAdminCs   *domain.CorpSigning
}

func (f *fakeCorpAdminRepo) AddAdmin(cs *domain.CorpSigning) error {
	f.addAdminCalls++
	f.lastAdminCs = cs
	if f.addAdminFn != nil {
		return f.addAdminFn(cs)
	}
	return nil
}

func (f *fakeCorpAdminRepo) FindCorpManagers(linkId, domain string) ([]domain.Manager, error) {
	return nil, nil
}

type fakeCorpAdminUserService struct {
	userservice.UserService

	addFn    func(linkId, csId string, managers []domain.Manager) (map[string]dp.Password, []string, error)
	removeFn func(ids []string)

	addCalls    int
	removeCalls int
	removeIds   []string
}

func (f *fakeCorpAdminUserService) Add(linkId, csId string, managers []domain.Manager) (map[string]dp.Password, []string, error) {
	f.addCalls++
	if f.addFn != nil {
		return f.addFn(linkId, csId, managers)
	}
	pw, _ := dp.NewPassword([]byte("pw"))
	return map[string]dp.Password{"admin": pw}, []string{"admin"}, nil
}

func (f *fakeCorpAdminUserService) Remove(ids []string) {
	f.removeCalls++
	f.removeIds = ids
	if f.removeFn != nil {
		f.removeFn(ids)
	}
}

const (
	msgExpectedErrorCodeFmt = "expected error code %q, got %v"
	msgAddAdminCalls        = "AddAdmin calls: got %d, want 1"
)

func corpAdminPendingCS() domain.CorpSigning {
	return domain.CorpSigning{
		Id:             testSigningId,
		Version:        3,
		HasPDF:         true,
		ApprovalStatus: domain.ApprovalStatusPending,
		Link:           domain.LinkInfo{Id: testLinkId},
		Rep: domain.Representative{
			Name:      dp.CreateName("Rep"),
			EmailAddr: dp.CreateEmailAddr("rep@test.com"),
		},
		Corp: domain.NewCorporation(dp.CreateCorpName("Corp"), dp.CreateEmailAddr("rep@test.com")),
	}
}

func newCorpAdminService(repo repository.CorpSigning, linkRepo repository.Link, userSvc userservice.UserService) *corpAdminService {
	return &corpAdminService{
		repo:        repo,
		linkRepo:    linkRepo,
		userService: userSvc,
	}
}

func TestCorpAdminAddVersionMatchSucceeds(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 3)
	if err != nil {
		t.Fatalf("Add with matching version: unexpected error %v", err)
	}
	if repo.addAdminCalls != 1 {
		t.Errorf(msgAddAdminCalls, repo.addAdminCalls)
	}
}

func TestCorpAdminAddVersionMismatchReturnsError(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 2)
	if err == nil {
		t.Fatal("Add with mismatched version: expected error, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningVersionMismatch) {
		t.Errorf(msgExpectedErrorCodeFmt, domain.ErrorCodeCorpSigningVersionMismatch, err)
	}
	if repo.addAdminCalls != 0 {
		t.Errorf("AddAdmin should not be called on version mismatch, got %d calls", repo.addAdminCalls)
	}
}

func TestCorpAdminAddWrongUserWithStaleVersionReturnsPermissionError(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add("wrong-user", testSigningId, 2)
	if err == nil {
		t.Fatal("Add with wrong user and stale version: expected error, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeNoPermission) {
		t.Errorf("permission check must run before version check, expected %q, got %v",
			domain.ErrorCodeNoPermission, err)
	}
	if repo.addAdminCalls != 0 {
		t.Errorf("AddAdmin should not be called, got %d calls", repo.addAdminCalls)
	}
}

func TestCorpAdminAddVersionNegativeSkipsCheck(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, -1)
	if err != nil {
		t.Fatalf("Add with version=-1 (not provided): unexpected error %v", err)
	}
	if repo.addAdminCalls != 1 {
		t.Errorf(msgAddAdminCalls, repo.addAdminCalls)
	}
}

func TestCorpAdminAddFindErrorPropagates(t *testing.T) {
	findErr := errors.New("db error")
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return domain.CorpSigning{}, findErr
			},
		},
	}
	s := newCorpAdminService(repo, &fakeLinkRepo{}, &fakeCorpAdminUserService{})

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 3)
	if err == nil {
		t.Error("Add should propagate Find error")
	}
	if repo.addAdminCalls != 0 {
		t.Errorf("AddAdmin should not be called when Find fails, got %d calls", repo.addAdminCalls)
	}
}

func TestCorpAdminAddVersionZeroWithZeroDBVersionSucceeds(t *testing.T) {
	cs := corpAdminPendingCS()
	cs.Version = 0
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return cs, nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 0)
	if err != nil {
		t.Fatalf("Add with version=0 matching DB version=0: unexpected error %v", err)
	}
	if repo.addAdminCalls != 1 {
		t.Errorf(msgAddAdminCalls, repo.addAdminCalls)
	}
}

func TestCorpAdminAddVersionZeroWithNonZeroDBVersionReturnsError(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 0)
	if err == nil {
		t.Fatal("Add with version=0 but DB version=3: expected error, got nil")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeCorpSigningVersionMismatch) {
		t.Errorf(msgExpectedErrorCodeFmt, domain.ErrorCodeCorpSigningVersionMismatch, err)
	}
}

func TestCorpAdminAddNoPDFReturnsCanSetAdminError(t *testing.T) {
	cs := corpAdminPendingCS()
	cs.HasPDF = false
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return cs, nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 3)
	if err == nil {
		t.Fatal("Add without PDF: expected CanSetAdmin error")
	}
	if repo.addAdminCalls != 0 {
		t.Errorf("AddAdmin should not be called when CanSetAdmin fails, got %d", repo.addAdminCalls)
	}
}

func TestCorpAdminAddWrongUserReturnsNoPermission(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add("wrong-user", testSigningId, 3)
	if err == nil {
		t.Fatal("Add with wrong user: expected no permission error")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeNoPermission) {
		t.Errorf(msgExpectedErrorCodeFmt, domain.ErrorCodeNoPermission, err)
	}
	if repo.addAdminCalls != 0 {
		t.Errorf("AddAdmin should not be called on permission error, got %d", repo.addAdminCalls)
	}
}

func TestCorpAdminAddAdminErrorCallsUserRemove(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
		addAdminFn: func(cs *domain.CorpSigning) error {
			return errors.New("db error")
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 3)
	if err == nil {
		t.Fatal("Add with AddAdmin error: expected error")
	}
	if repo.addAdminCalls != 1 {
		t.Errorf(msgAddAdminCalls, repo.addAdminCalls)
	}
	if userSvc.removeCalls != 1 {
		t.Errorf("userService.Remove should be called on AddAdmin failure, got %d calls", userSvc.removeCalls)
	}
}

func TestCorpAdminAddUserServiceAddErrorPropagates(t *testing.T) {
	repo := &fakeCorpAdminRepo{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return corpAdminPendingCS(), nil
			},
		},
	}
	linkRepo := &fakeLinkRepo{}
	userSvc := &fakeCorpAdminUserService{
		addFn: func(linkId, csId string, managers []domain.Manager) (map[string]dp.Password, []string, error) {
			return nil, nil, errors.New("user service error")
		},
	}

	s := newCorpAdminService(repo, linkRepo, userSvc)

	_, _, err := s.Add(testCommunityManagerUserId, testSigningId, 3)
	if err == nil {
		t.Fatal("Add with userService.Add error: expected error")
	}
	if repo.addAdminCalls != 0 {
		t.Errorf("AddAdmin should not be called when userService.Add fails, got %d", repo.addAdminCalls)
	}
}
