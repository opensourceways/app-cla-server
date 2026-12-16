package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/emailservice"
)

const (
	testPDFContent = "%PDF-1.4 test content"

	msgSignWithPDFUnexpectedErr = "SignWithPDF: unexpected error %v"
)

type fakeCorpSigningRepoForPDF struct {
	fakeCorpSigningRepoForOverwrite

	addWithPDFFn       func(v *domain.CorpSigning, pdf []byte) error
	updateAppWithPDFFn func(cs *domain.CorpSigning, pdf []byte) error

	addWithPDFCalls       int
	updateAppWithPDFCalls int
	lastAddedWithPDF      *domain.CorpSigning
	lastAddedPDF          []byte
	lastUpdatedWithPDF    *domain.CorpSigning
	lastUpdatedPDF        []byte
}

func (f *fakeCorpSigningRepoForPDF) AddWithPDF(v *domain.CorpSigning, pdf []byte) error {
	f.addWithPDFCalls++
	f.lastAddedWithPDF = v
	f.lastAddedPDF = pdf
	if f.addWithPDFFn != nil {
		return f.addWithPDFFn(v, pdf)
	}
	return nil
}

func (f *fakeCorpSigningRepoForPDF) UpdateApplicationWithPDF(cs *domain.CorpSigning, pdf []byte) error {
	f.updateAppWithPDFCalls++
	f.lastUpdatedWithPDF = cs
	f.lastUpdatedPDF = pdf
	if f.updateAppWithPDFFn != nil {
		return f.updateAppWithPDFFn(cs, pdf)
	}
	return nil
}

func makeSignCmdWithPDF() *CmdToSignCorpCLA {
	return makeSignCmd()
}

func TestSignWithPDF_NewSigningCallsAddWithPDF(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return domain.CorpSigning{}, false, nil
			},
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	if err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent)); err != nil {
		t.Fatalf(msgSignWithPDFUnexpectedErr, err)
	}
	if repo.addWithPDFCalls != 1 {
		t.Errorf("AddWithPDF calls: got %d, want 1", repo.addWithPDFCalls)
	}
	if repo.addCalls != 0 {
		t.Errorf("Add should not be called, got %d", repo.addCalls)
	}
	if repo.updateAppWithPDFCalls != 0 {
		t.Errorf("UpdateApplicationWithPDF should not be called, got %d", repo.updateAppWithPDFCalls)
	}
	if string(repo.lastAddedPDF) != testPDFContent {
		t.Errorf("AddWithPDF pdf: got %q, want %q", string(repo.lastAddedPDF), testPDFContent)
	}
}

func TestSignWithPDF_OverwriteRejectedCallsUpdateApplicationWithPDF(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return rejectedCorpSigning(), true, nil
			},
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	if err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent)); err != nil {
		t.Fatalf(msgSignWithPDFUnexpectedErr, err)
	}
	if repo.updateAppWithPDFCalls != 1 {
		t.Errorf("UpdateApplicationWithPDF calls: got %d, want 1", repo.updateAppWithPDFCalls)
	}
	if repo.addWithPDFCalls != 0 {
		t.Errorf("AddWithPDF should not be called, got %d", repo.addWithPDFCalls)
	}
	if string(repo.lastUpdatedPDF) != testPDFContent {
		t.Errorf("UpdateApplicationWithPDF pdf: got %q, want %q", string(repo.lastUpdatedPDF), testPDFContent)
	}
	if repo.lastUpdatedWithPDF != nil {
		if repo.lastUpdatedWithPDF.ApprovalStatus != domain.ApprovalStatusPending {
			t.Errorf("resubmission should reset approval status to pending, got %q", repo.lastUpdatedWithPDF.ApprovalStatus)
		}
	}
}

func TestSignWithPDF_AlreadyApprovedReturnsAlreadyApproved(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return approvedCorpSigning(), true, nil
			},
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent))
	if err == nil {
		t.Fatal("SignWithPDF: expected error for already approved")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningAlreadyApproved)
	if repo.addWithPDFCalls != 0 {
		t.Errorf("AddWithPDF should not be called, got %d", repo.addWithPDFCalls)
	}
	if repo.updateAppWithPDFCalls != 0 {
		t.Errorf("UpdateApplicationWithPDF should not be called, got %d", repo.updateAppWithPDFCalls)
	}
}

func TestSignWithPDF_VerificationCodeInvalidDoesNotReachRepo(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{verifyErr: errors.New("bad code")})

	if err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent)); err == nil {
		t.Error("SignWithPDF should propagate verification code error")
	}
	if repo.addWithPDFCalls != 0 {
		t.Errorf("AddWithPDF should not be called on vc error, got %d", repo.addWithPDFCalls)
	}
	if repo.updateAppWithPDFCalls != 0 {
		t.Errorf("UpdateApplicationWithPDF should not be called on vc error, got %d", repo.updateAppWithPDFCalls)
	}
}

func TestSignWithPDF_AddDuplicateReturnsReSigning(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return domain.CorpSigning{}, false, nil
			},
		},
		addWithPDFFn: func(v *domain.CorpSigning, pdf []byte) error {
			return commonRepo.NewErrorDuplicateCreating(errors.New("duplicate"))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent))
	if err == nil {
		t.Fatal("SignWithPDF: expected error for duplicate AddWithPDF")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningReSigning)
}

func TestSignWithPDF_FindByEmailErrorPropagates(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return domain.CorpSigning{}, false, errors.New("db error")
			},
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	if err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent)); err == nil {
		t.Error("SignWithPDF should propagate FindByEmail error")
	}
}

func TestSignWithPDF_UpdateApplicationErrorPropagates(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return pendingCorpSigning(), true, nil
			},
		},
		updateAppWithPDFFn: func(cs *domain.CorpSigning, pdf []byte) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New(errVersionMismatch))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	if err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent)); err == nil {
		t.Error("SignWithPDF should propagate UpdateApplicationWithPDF error")
	}
}

func TestSignWithPDF_ConcurrentUpdateApprovedReturnsAlreadyApproved(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{
				findFn: func(index string) (domain.CorpSigning, error) {
					return approvedCorpSigning(), nil
				},
			},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return pendingCorpSigning(), true, nil
			},
		},
		updateAppWithPDFFn: func(cs *domain.CorpSigning, pdf []byte) error {
			return commonRepo.NewErrorConcurrentUpdating(errors.New(errVersionMismatch))
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent))
	if err == nil {
		t.Fatal("SignWithPDF: expected error for concurrent update with approved status")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningAlreadyApproved)
	if repo.updateAppWithPDFCalls != 1 {
		t.Errorf("UpdateApplicationWithPDF calls: got %d, want 1", repo.updateAppWithPDFCalls)
	}
}

func TestSignWithPDF_PendingWithCorpNameConflictReturnsReSigning(t *testing.T) {
	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return pendingCorpSigning(), true, nil
			},
			findByNameFn: func(linkId, corpName, corpDomain, excludeId string) (bool, error) {
				return true, nil
			},
		},
	}
	s := newCorpSigningServiceForSignTest(repo, &fakeVCService{})

	err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent))
	if err == nil {
		t.Fatal("SignWithPDF: expected error for corp name conflict")
	}
	assertErrorCode(t, err, domain.ErrorCodeCorpSigningReSigning)
	if repo.updateAppWithPDFCalls != 0 {
		t.Errorf("UpdateApplicationWithPDF should not be called on conflict, got %d", repo.updateAppWithPDFCalls)
	}
}

func TestSignWithPDF_NewSigningNotifiesCommunityAdmin(t *testing.T) {
	emailClient := &fakeEmailClient{msgs: make(chan *emailservice.EmailMessage, 1)}
	emailservice.Register("test-platform", emailClient)

	repo := &fakeCorpSigningRepoForPDF{
		fakeCorpSigningRepoForOverwrite: fakeCorpSigningRepoForOverwrite{
			fakeCorpSigningRepo: fakeCorpSigningRepo{},
			findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
				return domain.CorpSigning{}, false, nil
			},
		},
	}

	linkRepo := &fakeLinkRepo{
		findFn: func(linkId string) (domain.Link, error) {
			return domain.Link{
				Id:        linkId,
				Submitter: testCommunityManagerUserId,
				Org:       domain.OrgInfo{Alias: "TestOrg"},
				Email: domain.EmailInfo{
					Addr:     dp.CreateEmailAddr("admin@community.org"),
					Platform: "test-platform",
				},
			}, nil
		},
	}

	s := newCorpSigningServiceForSignTestWithLink(repo, &fakeVCService{}, linkRepo)

	if err := s.SignWithPDF(makeSignCmdWithPDF(), []byte(testPDFContent)); err != nil {
		t.Fatalf(msgSignWithPDFUnexpectedErr, err)
	}
	if repo.addWithPDFCalls != 1 {
		t.Errorf("AddWithPDF calls: got %d, want 1", repo.addWithPDFCalls)
	}

	select {
	case msg := <-emailClient.msgs:
		if len(msg.To) != 1 || msg.To[0] != "admin@community.org" {
			t.Errorf("submission email should go to the community admin, got %v", msg.To)
		}
		if !strings.Contains(msg.Content.String(), "has been submitted") {
			t.Errorf("submission email should announce the submission, got: %s", msg.Content.String())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for submission notification email")
	}
}
