package app

import (
	"errors"
	"testing"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
)

type fakeCorpSigningRepoForProgress struct {
	fakeCorpSigningRepo

	findProgressByEmailFn func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error)

	findProgressByEmailCalledWith struct {
		linkId string
		email  dp.EmailAddr
	}
}

func (f *fakeCorpSigningRepoForProgress) FindProgressByEmail(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
	f.findProgressByEmailCalledWith.linkId = linkId
	f.findProgressByEmailCalledWith.email = email
	f.findProgressByEmailCalledWith.email = email
	if f.findProgressByEmailFn != nil {
		return f.findProgressByEmailFn(linkId, email)
	}
	return nil, nil
}

// ---- FindProgressByEmail ----

const (
	testProgressLinkA          = "link-a"
	testProgressApplicantEmail = "applicant@example.com"
	testProgressCorpName       = "ACME Corp"
	msgFindProgressErr         = "FindProgressByEmail: unexpected error %v"
)

func TestFindProgressByEmailInvalidEmail(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{}
	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.FindProgressByEmail(testProgressLinkA, "not-an-email", "code"); err == nil {
		t.Error("FindProgressByEmail should reject an invalid email")
	}

	if repo.findProgressByEmailCalledWith.email != nil {
		t.Error("repo should not be called for an invalid email")
	}
}

func TestFindProgressByEmailMapsDTOs(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return []repository.CorpSigningSummary{
				{
					Date:            "2026-01-15",
					ApprovalStatus:  domain.ApprovalStatusRejected,
					RejectionReason: "missing signature",
					Link:            domain.LinkInfo{Id: "link-a"},
					Corp:            domain.Corporation{Name: dp.CreateCorpName(testProgressCorpName)},
				},
				{
					Date:            "2026-02-01",
					ApprovalStatus:  domain.ApprovalStatusPending,
					RejectionReason: "",
					Link:            domain.LinkInfo{Id: "link-b"},
					Corp:            domain.Corporation{Name: dp.CreateCorpName("Example Ltd")},
				},
			}, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(r) != 2 {
		t.Fatalf("result count: got %d, want 2", len(r))
	}

	assertProgressDTO(t, &r[0], testProgressCorpName, "2026-01-15", domain.ApprovalStatusRejected, "missing signature")
	assertProgressDTO(t, &r[1], "Example Ltd", "2026-02-01", domain.ApprovalStatusPending, "")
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

func TestFindProgressByEmailInfersApprovedForLegacyData(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return []repository.CorpSigningSummary{
				{
					Date:            "2025-12-01",
					ApprovalStatus:  "",
					RejectionReason: "",
					Link:            domain.LinkInfo{Id: "link-legacy"},
					Corp:            domain.Corporation{Name: dp.CreateCorpName("Legacy Corp")},
					Admin: domain.Manager{
						Id:             "admin1",
						Representative: domain.Representative{EmailAddr: dp.CreateEmailAddr(testProgressApplicantEmail)},
					},
				},
			}, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(r) != 1 {
		t.Fatalf("result count: got %d, want 1", len(r))
	}

	if r[0].ApprovalStatus != domain.ApprovalStatusApproved {
		t.Errorf("r[0].ApprovalStatus = %q, want %q (inferred from admin)", r[0].ApprovalStatus, domain.ApprovalStatusApproved)
	}
}

func TestFindProgressByEmailEmptyResult(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return nil, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	r, err := s.FindProgressByEmail(testProgressLinkA, "nobody@example.com", "code")
	if err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}
	if len(r) != 0 {
		t.Errorf("expected empty slice for no records, got %d items", len(r))
	}
}

func TestFindProgressByEmailRepoError(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return nil, errors.New("db error")
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code"); err == nil {
		t.Error("FindProgressByEmail should propagate repo error")
	}
}

func TestFindProgressByEmailPassesEmailToRepo(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			if email.EmailAddr() != testProgressApplicantEmail {
				t.Errorf("repo received email %q, want applicant@example.com", email.EmailAddr())
			}
			return nil, nil
		},
	}

	s := &corpSigningService{repo: repo, vc: verificationCodeService{&fakeVCService{}}}

	if _, err := s.FindProgressByEmail(testProgressLinkA, testProgressApplicantEmail, "code"); err != nil {
		t.Fatalf(msgFindProgressErr, err)
	}

	if repo.findProgressByEmailCalledWith.email == nil ||
		repo.findProgressByEmailCalledWith.email.EmailAddr() != testProgressApplicantEmail {
		t.Error("repo.FindProgressByEmail was not called with the validated email")
	}
}

func TestFindProgressByEmailWrongCodeRejected(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(linkId string, email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return nil, nil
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
	if repo.findProgressByEmailCalledWith.email != nil {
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
