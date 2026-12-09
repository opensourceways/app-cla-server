package app

import (
	"errors"
	"testing"
	"time"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/emailservice"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain/vcservice"
)

const (
	testRepEmail = "rep@test.com"

	testOverwriteCorpName = "TestCorp"
	testOldRepName        = "OldRep"
	errVersionMismatch    = "version mismatch"

	msgAddNotCalled       = "Add should not be called, got %d"
	msgUpdateAppNotCalled = "UpdateApplication should not be called, got %d"
)

func assertSignNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("Sign: unexpected error %v", err)
	}
}

func assertErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	if !domain.IsErrorOf(err, code) {
		t.Errorf("expected error code %q, got %v", code, err)
	}
}

type fakeCorpSigningRepoForOverwrite struct {
	fakeCorpSigningRepo

	findByEmailFn func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error)
	addFn         func(v *domain.CorpSigning) error
	updateAppFn   func(cs *domain.CorpSigning) error
	findByNameFn  func(linkId, corpName, corpDomain, excludeId string) (bool, error)

	addCalls        int
	updateAppCalls  int
	findByNameCalls int
	lastUpdated     *domain.CorpSigning
}

func (f *fakeCorpSigningRepoForOverwrite) FindByEmail(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
	if f.findByEmailFn != nil {
		return f.findByEmailFn(linkId, email)
	}
	return domain.CorpSigning{}, false, nil
}

func (f *fakeCorpSigningRepoForOverwrite) Add(v *domain.CorpSigning) error {
	f.addCalls++
	if f.addFn != nil {
		return f.addFn(v)
	}
	return nil
}

func (f *fakeCorpSigningRepoForOverwrite) UpdateApplication(cs *domain.CorpSigning) error {
	f.updateAppCalls++
	f.lastUpdated = cs
	if f.updateAppFn != nil {
		return f.updateAppFn(cs)
	}
	return nil
}

func (f *fakeCorpSigningRepoForOverwrite) FindByNameAndDomain(linkId, corpName, corpDomain, excludeId string) (bool, error) {
	f.findByNameCalls++
	if f.findByNameFn != nil {
		return f.findByNameFn(linkId, corpName, corpDomain, excludeId)
	}
	return false, nil
}

func newCorpSigningServiceForSignTest(
	repo repository.CorpSigning,
	vc vcservice.VCService,
) *corpSigningService {
	return &corpSigningService{
		repo: repo,
		vc:   verificationCodeService{vc: vc},
	}
}

func makeSignCmd() *CmdToSignCorpCLA {
	return &CmdToSignCorpCLA{
		Link: domain.LinkInfo{
			Id:      testLinkId,
			CLAInfo: domain.CLAInfo{CLAId: "cla1", Language: dp.CreateLanguage("en")},
		},
		CorpName:         dp.CreateCorpName(testOverwriteCorpName),
		Rep:              domain.Representative{Name: dp.CreateName("Rep"), EmailAddr: dp.CreateEmailAddr(testRepEmail)},
		AllSingingInfo:   domain.AllSingingInfo{"f1": "v1"},
		VerificationCode: "123456",
	}
}

func pendingCorpSigning() domain.CorpSigning {
	return domain.CorpSigning{
		Id:      "cs1",
		Date:    "2024-01-01",
		Version: 1,
		Link: domain.LinkInfo{
			Id:      testLinkId,
			CLAInfo: domain.CLAInfo{CLAId: "cla-old", Language: dp.CreateLanguage("zh")},
		},
		Rep: domain.Representative{
			Name:      dp.CreateName(testOldRepName),
			EmailAddr: dp.CreateEmailAddr(testRepEmail),
		},
		Corp:    domain.NewCorporation(dp.CreateCorpName("OldCorp"), dp.CreateEmailAddr(testRepEmail)),
		AllInfo: domain.AllSingingInfo{"f1": "old"},
	}
}

func approvedCorpSigning() domain.CorpSigning {
	cs := pendingCorpSigning()
	cs.ApprovalStatus = domain.ApprovalStatusApproved
	cs.Admin = domain.Manager{
		Id: "admin1",
		Representative: domain.Representative{
			Name:      dp.CreateName(testOldRepName),
			EmailAddr: dp.CreateEmailAddr(testRepEmail),
		},
	}
	return cs
}

func rejectedCorpSigning() domain.CorpSigning {
	cs := pendingCorpSigning()
	cs.ApprovalStatus = domain.ApprovalStatusRejected
	return cs
}

func legacyApprovedCorpSigning() domain.CorpSigning {
	cs := pendingCorpSigning()
	cs.Admin = domain.Manager{
		Id: "admin1",
		Representative: domain.Representative{
			Name:      dp.CreateName(testOldRepName),
			EmailAddr: dp.CreateEmailAddr(testRepEmail),
		},
	}
	return cs
}

func TestSignNoHistoryCreatesNew(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{}, false, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	assertSignNoError(t, s.Sign(makeSignCmd()))
	if repo.addCalls != 1 {
		t.Errorf("Add calls: got %d, want 1", repo.addCalls)
	}
	if repo.updateAppCalls != 0 {
		t.Errorf(msgUpdateAppNotCalled, repo.updateAppCalls)
	}
}

func TestSignPendingDirectlyUpdatesApplication(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	assertSignNoError(t, s.Sign(makeSignCmd()))
	if repo.updateAppCalls != 1 {
		t.Errorf("UpdateApplication calls: got %d, want 1", repo.updateAppCalls)
	}
	if repo.addCalls != 0 {
		t.Errorf(msgAddNotCalled, repo.addCalls)
	}
	if repo.lastUpdated != nil {
		if repo.lastUpdated.Corp.Name.CorpName() != testOverwriteCorpName {
			t.Errorf("updated corp name: got %s, want TestCorp", repo.lastUpdated.Corp.Name.CorpName())
		}
		if repo.lastUpdated.Rep.Name.Name() != "Rep" {
			t.Errorf("updated rep name: got %s, want Rep", repo.lastUpdated.Rep.Name.Name())
		}
		if repo.lastUpdated.Link.CLAId != "cla1" {
			t.Errorf("updated cla_id: got %s, want cla1", repo.lastUpdated.Link.CLAId)
		}
		if repo.lastUpdated.HasPDF {
			t.Error("HasPDF should be false after overwrite")
		}
		if repo.lastUpdated.ApprovalStatus != domain.ApprovalStatusPending {
			t.Error("ApprovalStatus should be pending after overwrite")
		}
	}
}

func TestSignAlreadyApprovedReturnsAlreadyApproved(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return approvedCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for already approved")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningAlreadyApproved)
	if repo.addCalls != 0 {
		t.Errorf(msgAddNotCalled, repo.addCalls)
	}
	if repo.updateAppCalls != 0 {
		t.Errorf(msgUpdateAppNotCalled, repo.updateAppCalls)
	}
}

func TestSignLegacyApprovedByAdminOnlyReturnsAlreadyApproved(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return legacyApprovedCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for legacy approved (Admin set, ApprovalStatus empty)")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningAlreadyApproved)
	if repo.addCalls != 0 {
		t.Errorf(msgAddNotCalled, repo.addCalls)
	}
	if repo.updateAppCalls != 0 {
		t.Errorf(msgUpdateAppNotCalled, repo.updateAppCalls)
	}
}

func TestSignRejectedCorpSigningCanBeResubmitted(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return rejectedCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	assertSignNoError(t, s.Sign(makeSignCmd()))
	if repo.addCalls != 0 {
		t.Errorf(msgAddNotCalled, repo.addCalls)
	}
	if repo.updateAppCalls != 1 {
		t.Errorf("UpdateApplication calls: got %d, want 1", repo.updateAppCalls)
	}
	if repo.lastUpdated.ApprovalStatus != domain.ApprovalStatusPending {
		t.Errorf("resubmission should reset approval status to pending, got %q", repo.lastUpdated.ApprovalStatus)
	}
}

func TestSignPendingWithCorpNameConflictReturnsReSigning(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
		findByNameFn: func(linkId, corpName, corpDomain, excludeId string) (bool, error) {
			return true, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for corp name conflict")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningReSigning)
	if repo.updateAppCalls != 0 {
		t.Errorf("UpdateApplication should not be called on conflict, got %d", repo.updateAppCalls)
	}
}

func TestSignFindByEmailErrorPropagates(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{}, false, errors.New("db error")
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	if err := s.Sign(makeSignCmd()); err == nil {
		t.Error("Sign should propagate FindByEmail error")
	}
}

func TestSignUpdateApplicationErrorPropagates(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
		updateAppFn: func(cs *domain.CorpSigning) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New(errVersionMismatch))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	if err := s.Sign(makeSignCmd()); err == nil {
		t.Error("Sign should propagate UpdateApplication error")
	}
}

func TestSignConcurrentUpdateApprovedReturnsAlreadyApproved(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return approvedCorpSigning(), nil
			},
		},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
		updateAppFn: func(cs *domain.CorpSigning) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New(errVersionMismatch))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for concurrent update with approved status")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningAlreadyApproved)
	if repo.updateAppCalls != 1 {
		t.Errorf("UpdateApplication calls: got %d, want 1", repo.updateAppCalls)
	}
}

func TestSignConcurrentUpdateRejectedPropagatesError(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return rejectedCorpSigning(), nil
			},
		},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
		updateAppFn: func(cs *domain.CorpSigning) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New(errVersionMismatch))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for concurrent update with rejected status")
	}
	if !commonRepo.IsErrorConcurrentUpdating(err) {
		t.Errorf("rejected latest should propagate concurrent updating error, got %v", err)
	}
}

func TestSignConcurrentUpdateStillPendingPropagatesError(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{
			findFn: func(index string) (domain.CorpSigning, error) {
				return pendingCorpSigning(), nil
			},
		},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
		updateAppFn: func(cs *domain.CorpSigning) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New(errVersionMismatch))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for concurrent update still pending")
	}
	if !commonRepo.IsErrorConcurrentUpdating(err) {
		t.Errorf("expected concurrent updating error, got %v", err)
	}
}

func TestSignNoHistoryAddDuplicateReturnsReSigning(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{}, false, nil
		},
		addFn: func(v *domain.CorpSigning) error {
			return commonRepo.NewErrorDuplicateCreating(errors.New("duplicate"))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.Sign(makeSignCmd())
	if err == nil {
		t.Fatal("Sign: expected error for duplicate Add")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningReSigning)
}

func TestSignVerificationCodeErrorPropagates(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{verifyErr: errors.New("bad code")})

	if err := s.Sign(makeSignCmd()); err == nil {
		t.Error("Sign should propagate verification code error")
	}
}

func TestSignPendingNoConflictChecksNameThenUpdates(t *testing.T) {
	var nameCheckArgs struct {
		linkId, corpName, corpDomain, excludeId string
	}
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
		findByNameFn: func(linkId, corpName, corpDomain, excludeId string) (bool, error) {
			nameCheckArgs.linkId = linkId
			nameCheckArgs.corpName = corpName
			nameCheckArgs.corpDomain = corpDomain
			nameCheckArgs.excludeId = excludeId
			return false, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	assertSignNoError(t, s.Sign(makeSignCmd()))
	if nameCheckArgs.linkId != testLinkId {
		t.Errorf("name check linkId: got %s, want link1", nameCheckArgs.linkId)
	}
	if nameCheckArgs.corpName != testOverwriteCorpName {
		t.Errorf("name check corpName: got %s, want TestCorp", nameCheckArgs.corpName)
	}
	if nameCheckArgs.corpDomain != "test.com" {
		t.Errorf("name check corpDomain: got %s, want test.com", nameCheckArgs.corpDomain)
	}
	if nameCheckArgs.excludeId != "cs1" {
		t.Errorf("name check excludeId: got %s, want cs1", nameCheckArgs.excludeId)
	}
}

func newCorpSigningServiceForSignTestWithLink(
	repo repository.CorpSigning,
	vc vcservice.VCService,
	linkRepo repository.Link,
) *corpSigningService {
	return &corpSigningService{
		repo:     repo,
		vc:       verificationCodeService{vc: vc},
		linkRepo: linkRepo,
	}
}

type fakeEmailClient struct {
	msgs chan *emailservice.EmailMessage
}

func (f *fakeEmailClient) SendEmail(msg *emailservice.EmailMessage) error {
	f.msgs <- msg
	return nil
}

func TestSignOverwriteNotifiesCommunityAdmin(t *testing.T) {
	linkFindCalled := false
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			linkFindCalled = true
			return domain.Link{
				Id:  linkId,
				Org: domain.OrgInfo{Alias: "TestOrg"},
				Email: domain.EmailInfo{
					Addr:     dp.CreateEmailAddr("admin@community.org"),
					Platform: "test-platform",
				},
			}, nil
		},
	}

	emailClient := &fakeEmailClient{msgs: make(chan *emailservice.EmailMessage, 1)}
	emailservice.Register("test-platform", emailClient)

	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTestWithLink(repo, &fakeVCService{}, linkRepo)

	assertSignNoError(t, s.Sign(makeSignCmd()))

	if !linkFindCalled {
		t.Error("linkRepo.Find should be called after successful overwrite")
	}

	select {
	case msg := <-emailClient.msgs:
		if msg.Subject == "" {
			t.Error("email subject should not be empty")
		}
		if len(msg.To) != 1 {
			t.Errorf("email To should have 1 recipient, got %d", len(msg.To))
		}
		if msg.To[0] != "admin@community.org" {
			t.Errorf("email To: got %s, want admin@community.org", msg.To[0])
		}
		if msg.Content.Len() == 0 {
			t.Error("email content should not be empty")
		}
	case <-time.After(2 * time.Second):
		t.Error("overwrite notification email was not received")
	}
}

func TestSignOverwriteWithNilLinkRepoDoesNotPanic(t *testing.T) {
	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	assertSignNoError(t, s.Sign(makeSignCmd()))
}

func TestSignOverwriteWithLinkFindErrorDoesNotFailSign(t *testing.T) {
	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{}, errors.New("link not found")
		},
	}

	repo := &fakeCorpSigningRepoForOverwrite{
		fakeCorpSigningRepo: fakeCorpSigningRepo{},
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return pendingCorpSigning(), true, nil
		},
	}
	s := newCorpSigningServiceForSignTestWithLink(repo, &fakeVCService{}, linkRepo)

	assertSignNoError(t, s.Sign(makeSignCmd()))
}
