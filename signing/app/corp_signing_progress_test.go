package app

import (
	"errors"
	"testing"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
)

type fakeCorpSigningRepoForProgress struct {
	fakeCorpSigningRepo

	findByEmailFn func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error)

	findEmployeesByEmailFn func(linkId string, email dp.EmailAddr) (repository.EmployeeSigningSummary, error)

	findByEmailCalledWith struct {
		linkId string
		email  dp.EmailAddr
	}
}

func (f *fakeCorpSigningRepoForProgress) FindEmployeesByEmail(linkId string, email dp.EmailAddr) (repository.EmployeeSigningSummary, error) {
	if f.findEmployeesByEmailFn != nil {
		return f.findEmployeesByEmailFn(linkId, email)
	}

	return repository.EmployeeSigningSummary{}, commonRepo.NewErrorResourceNotFound(errors.New("not found"))
}

func (f *fakeCorpSigningRepoForProgress) FindByEmail(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
	f.findByEmailCalledWith.linkId = linkId
	f.findByEmailCalledWith.email = email
	if f.findByEmailFn != nil {
		return f.findByEmailFn(linkId, email)
	}

	return domain.CorpSigning{}, false, nil
}

// ---- FindProgressByEmail ----

const (
	testProgressLinkA          = "link-a"
	testProgressApplicantEmail = "applicant@example.com"
	testProgressCorpName       = "ACME Corp"

	testProgressDateNew = "2026-02-01"
	testProgressDateOld = "2026-01-15"
	msgFindProgressErr  = "FindProgressByEmail: unexpected error %v"
)

func TestFindProgressByEmailInvalidEmail(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{}
	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.FindProgressByEmail(testProgressLinkA, "not-an-email", "code"); err == nil {
		t.Error("FindProgressByEmail should reject an invalid email")
	}

	if repo.findByEmailCalledWith.email != nil {
		t.Error("repo should not be called for an invalid email")
	}
}

func TestFindProgressByEmailMapsDTOs(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{
				Date:            testProgressDateOld,
				ApprovalStatus:  domain.ApprovalStatusRejected,
				RejectionReason: "missing signature",
				Corp:            domain.Corporation{Name: dp.CreateCorpName(testProgressCorpName)},
			}, true, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(r.Applications) != 1 {
		t.Fatalf("application count: got %d, want 1", len(r.Applications))
	}

	assertProgressDTO(t, &r.Applications[0], testProgressCorpName, testProgressDateOld, domain.ApprovalStatusRejected, "missing signature")

	if r.EmployeeSigning != nil {
		t.Errorf("employee signing should be nil when the email is not an employee, got %v", r.EmployeeSigning)
	}
}

func TestFindProgressByEmailInfersApprovedForLegacyData(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{
				Date:  testProgressDateNew,
				Corp:  domain.Corporation{Name: dp.CreateCorpName("Example Ltd")},
				Admin: domain.Manager{Id: "admin1"},
			}, true, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(r.Applications) != 1 {
		t.Fatalf("application count: got %d, want 1", len(r.Applications))
	}

	// legacy record without approval_status is inferred as approved
	assertProgressDTO(t, &r.Applications[0], "Example Ltd", testProgressDateNew, domain.ApprovalStatusApproved, "")
}

func TestFindProgressByEmailEmptyResult(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, "nobody@example.com", "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(r.Applications) != 0 {
		t.Errorf("expected empty result for no application, got %d items", len(r.Applications))
	}
	if r.EmployeeSigning != nil {
		t.Errorf("employee signing should be nil for a non-employee, got %v", r.EmployeeSigning)
	}
}

func TestFindProgressByEmailRepoError(t *testing.T) {
	repoErr := errors.New("db error")
	repo := &fakeCorpSigningRepoForProgress{
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{}, false, repoErr
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code"); err != repoErr {
		t.Errorf("FindProgressByEmail should propagate the repo error, got %v", err)
	}
}

func TestFindProgressByEmailPassesEmailToRepo(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{}, false, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code"); err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}

	if repo.findByEmailCalledWith.linkId != testProgressLinkA {
		t.Errorf("repo link id: got %q, want %q", repo.findByEmailCalledWith.linkId, testProgressLinkA)
	}
	if repo.findByEmailCalledWith.email.EmailAddr() != testProgressApplicantEmail {
		t.Errorf("repo email: got %q, want %q", repo.findByEmailCalledWith.email.EmailAddr(), testProgressApplicantEmail)
	}
}

func TestFindProgressByEmailWrongCodeRejected(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findByEmailFn: func(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error) {
			return domain.CorpSigning{}, false, nil
		},
	}

	s := &corpSigningService{
		repo: repo,
		vc:   verificationCodeService{&fakeVCService{verifyErr: domain.NewDomainError(domain.ErrorCodeVerificationCodeWrong)}},
	}

	_, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "bad-code")
	if err == nil {
		t.Fatal("FindProgressByEmail should reject a wrong verification code")
	}
	if !domain.IsErrorOf(err, domain.ErrorCodeVerificationCodeWrong) {
		t.Errorf("expected error code %q, got %v", domain.ErrorCodeVerificationCodeWrong, err)
	}
	if repo.findByEmailCalledWith.email != nil {
		t.Error("repo should not be queried when the code is wrong")
	}
}

func TestSendProgressQueryCode(t *testing.T) {
	svc := &fakeVCService{}
	s := &corpSigningService{vc: verificationCodeService{svc}}

	code, err := s.SendProgressQueryCode(testProgressLinkA, testProgressApplicantEmail)
	if err != nil {
		t.Fatalf("SendProgressQueryCode: unexpected error %v", err)
	}
	if code == "" {
		t.Error("SendProgressQueryCode should return a code")
	}
}

func TestSendProgressQueryCodeInvalidEmail(t *testing.T) {
	s := &corpSigningService{vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.SendProgressQueryCode(testProgressLinkA, "not-an-email"); err == nil {
		t.Error("SendProgressQueryCode should reject an invalid email")
	}
}

func assertProgressDTO(t *testing.T, got *CorpSigningProgressDTO, corpName, date, status, reason string) {
	t.Helper()

	if got.CorpName != corpName {
		t.Errorf("CorpName = %q, want %q", got.CorpName, corpName)
	}
	if got.Date != date {
		t.Errorf("Date = %q, want %q", got.Date, date)
	}
	if got.ApprovalStatus != status {
		t.Errorf("ApprovalStatus = %q, want %q", got.ApprovalStatus, status)
	}
	if got.RejectionReason != reason {
		t.Errorf("RejectionReason = %q, want %q", got.RejectionReason, reason)
	}
}

func TestFindProgressByEmailEmployeePending(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findEmployeesByEmailFn: func(linkId string, email dp.EmailAddr) (repository.EmployeeSigningSummary, error) {
			return repository.EmployeeSigningSummary{Enabled: false}, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}

	if r.EmployeeSigning == nil {
		t.Fatal("employee signing should be reported")
	}
	if r.EmployeeSigning.Status != EmployeeSigningStatusPending {
		t.Errorf("employee status = %q, want %q", r.EmployeeSigning.Status, EmployeeSigningStatusPending)
	}
	if len(r.Applications) != 0 {
		t.Errorf("no corp applications expected, got %d", len(r.Applications))
	}
}

func TestFindProgressByEmailEmployeeEnabled(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findEmployeesByEmailFn: func(linkId string, email dp.EmailAddr) (repository.EmployeeSigningSummary, error) {
			return repository.EmployeeSigningSummary{Enabled: true}, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}

	if r.EmployeeSigning == nil {
		t.Fatal("employee signing should be reported")
	}
	if r.EmployeeSigning.Status != EmployeeSigningStatusEnabled {
		t.Errorf("employee status = %q, want %q", r.EmployeeSigning.Status, EmployeeSigningStatusEnabled)
	}
}
