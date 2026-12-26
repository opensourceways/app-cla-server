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

	findProgressByEmailFn func(email dp.EmailAddr) ([]repository.CorpSigningSummary, error)

	findProgressByEmailCalledWith struct {
		email dp.EmailAddr
	}
}

func (f *fakeCorpSigningRepoForProgress) FindProgressByEmail(email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
	f.findProgressByEmailCalledWith.email = email
	if f.findProgressByEmailFn != nil {
		return f.findProgressByEmailFn(email)
	}
	return nil, nil
}

// ---- FindProgressByEmail ----

func TestFindProgressByEmailInvalidEmail(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{}
	s := &corpSigningService{repo: repo}

	if _, err := s.FindProgressByEmail("not-an-email"); err == nil {
		t.Error("FindProgressByEmail should reject an invalid email")
	}

	if repo.findProgressByEmailCalledWith.email != nil {
		t.Error("repo should not be called for an invalid email")
	}
}

func TestFindProgressByEmailMapsDTOs(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return []repository.CorpSigningSummary{
				{
					Date:            "2026-01-15",
					ApprovalStatus:  domain.ApprovalStatusRejected,
					RejectionReason: "missing signature",
					Link:            domain.LinkInfo{Id: "link-a"},
					Corp:            domain.Corporation{Name: dp.CreateCorpName("ACME Corp")},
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

	s := &corpSigningService{repo: repo}

	r, err := s.FindProgressByEmail("applicant@example.com")
	if err != nil {
		t.Fatalf("FindProgressByEmail: unexpected error %v", err)
	}
	if len(r) != 2 {
		t.Fatalf("result count: got %d, want 2", len(r))
	}

	if r[0].CorpName != "ACME Corp" {
		t.Errorf("r[0].CorpName = %q, want ACME Corp", r[0].CorpName)
	}
	if r[0].Date != "2026-01-15" {
		t.Errorf("r[0].Date = %q, want 2026-01-15", r[0].Date)
	}
	if r[0].ApprovalStatus != domain.ApprovalStatusRejected {
		t.Errorf("r[0].ApprovalStatus = %q, want %q", r[0].ApprovalStatus, domain.ApprovalStatusRejected)
	}
	if r[0].RejectionReason != "missing signature" {
		t.Errorf("r[0].RejectionReason = %q, want missing signature", r[0].RejectionReason)
	}
	if r[0].LinkId != "link-a" {
		t.Errorf("r[0].LinkId = %q, want link-a", r[0].LinkId)
	}

	if r[1].CorpName != "Example Ltd" {
		t.Errorf("r[1].CorpName = %q, want Example Ltd", r[1].CorpName)
	}
	if r[1].ApprovalStatus != domain.ApprovalStatusPending {
		t.Errorf("r[1].ApprovalStatus = %q, want %q", r[1].ApprovalStatus, domain.ApprovalStatusPending)
	}
	if r[1].RejectionReason != "" {
		t.Errorf("r[1].RejectionReason = %q, want empty", r[1].RejectionReason)
	}
	if r[1].LinkId != "link-b" {
		t.Errorf("r[1].LinkId = %q, want link-b", r[1].LinkId)
	}
}

func TestFindProgressByEmailInfersApprovedForLegacyData(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return []repository.CorpSigningSummary{
				{
					Date:            "2025-12-01",
					ApprovalStatus:  "",
					RejectionReason: "",
					Link:            domain.LinkInfo{Id: "link-legacy"},
					Corp:            domain.Corporation{Name: dp.CreateCorpName("Legacy Corp")},
					Admin: domain.Manager{
						Id:             "admin1",
						Representative: domain.Representative{EmailAddr: dp.CreateEmailAddr("applicant@example.com")},
					},
				},
			}, nil
		},
	}

	s := &corpSigningService{repo: repo}

	r, err := s.FindProgressByEmail("applicant@example.com")
	if err != nil {
		t.Fatalf("FindProgressByEmail: unexpected error %v", err)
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
		findProgressByEmailFn: func(email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return nil, nil
		},
	}

	s := &corpSigningService{repo: repo}

	r, err := s.FindProgressByEmail("nobody@example.com")
	if err != nil {
		t.Fatalf("FindProgressByEmail: unexpected error %v", err)
	}
	if len(r) != 0 {
		t.Errorf("expected empty slice for no records, got %d items", len(r))
	}
}

func TestFindProgressByEmailRepoError(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			return nil, errors.New("db error")
		},
	}

	s := &corpSigningService{repo: repo}

	if _, err := s.FindProgressByEmail("applicant@example.com"); err == nil {
		t.Error("FindProgressByEmail should propagate repo error")
	}
}

func TestFindProgressByEmailPassesEmailToRepo(t *testing.T) {
	repo := &fakeCorpSigningRepoForProgress{
		findProgressByEmailFn: func(email dp.EmailAddr) ([]repository.CorpSigningSummary, error) {
			if email.EmailAddr() != "applicant@example.com" {
				t.Errorf("repo received email %q, want applicant@example.com", email.EmailAddr())
			}
			return nil, nil
		},
	}

	s := &corpSigningService{repo: repo}

	if _, err := s.FindProgressByEmail("applicant@example.com"); err != nil {
		t.Fatalf("FindProgressByEmail: unexpected error %v", err)
	}

	if repo.findProgressByEmailCalledWith.email == nil ||
		repo.findProgressByEmailCalledWith.email.EmailAddr() != "applicant@example.com" {
		t.Error("repo.FindProgressByEmail was not called with the validated email")
	}
}
