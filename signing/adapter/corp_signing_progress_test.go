package adapter

import (
	"errors"
	"testing"

	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/app"
	"github.com/opensourceways/app-cla-server/signing/domain"
)

const testProgressApplicantEmail = "applicant@example.com"

func TestAdapterFindProgressByEmailInvalidEmail(t *testing.T) {
	svc := &mockCorpSigningService{}
	adapter := NewCorpSigningAdapter(svc, nil)

	_, merr := adapter.FindProgressByEmail(testLinkId, "not-an-email", "code")
	if merr == nil {
		t.Fatal("expected error for invalid email, got nil")
	}
	if !merr.IsErrorOf(models.ErrBadRequestParameter) {
		t.Errorf("error code: got %q, want %q", merr.ErrCode(), models.ErrBadRequestParameter)
	}

	if svc.findProgressByEmailArg != "" {
		t.Error("service should not be called for an invalid email")
	}
}

func TestAdapterFindProgressByEmailServiceError(t *testing.T) {
	svc := &mockCorpSigningService{
		findProgressByEmailErr: errors.New("db error"),
	}
	adapter := NewCorpSigningAdapter(svc, nil)

	_, merr := adapter.FindProgressByEmail(testLinkId, testProgressApplicantEmail, "code")
	if merr == nil {
		t.Fatal("expected error when service fails, got nil")
	}
	if !merr.IsErrorOf(models.ErrSystemError) {
		t.Errorf("error code: got %q, want %q (service errors map to system_error)", merr.ErrCode(), models.ErrSystemError)
	}
	if svc.findProgressByEmailArg != testProgressApplicantEmail {
		t.Errorf("service called with %q, want applicant@example.com", svc.findProgressByEmailArg)
	}
}

func TestAdapterFindProgressByEmailSuccess(t *testing.T) {
	svc := &mockCorpSigningService{
		findProgressByEmailFn: func(linkId, email, code string) ([]app.CorpSigningProgressDTO, error) {
			return []app.CorpSigningProgressDTO{
				{
					CorpName:        "ACME Corp",
					Date:            "2026-01-15",
					ApprovalStatus:  domain.ApprovalStatusRejected,
					RejectionReason: "missing signature",
				},
			}, nil
		},
	}
	adapter := NewCorpSigningAdapter(svc, nil)

	r, merr := adapter.FindProgressByEmail(testLinkId, testProgressApplicantEmail, "code")
	if merr != nil {
		t.Fatalf("unexpected error: %v", merr)
	}

	v, ok := r.([]app.CorpSigningProgressDTO)
	if !ok {
		t.Fatalf("result type = %T, want []app.CorpSigningProgressDTO", r)
	}
	if len(v) != 1 {
		t.Fatalf("result count: got %d, want 1", len(v))
	}
	if v[0].CorpName != "ACME Corp" {
		t.Errorf("CorpName: got %q, want ACME Corp", v[0].CorpName)
	}
	if v[0].ApprovalStatus != domain.ApprovalStatusRejected {
		t.Errorf("ApprovalStatus: got %q, want %q", v[0].ApprovalStatus, domain.ApprovalStatusRejected)
	}
	if v[0].RejectionReason != "missing signature" {
		t.Errorf("RejectionReason: got %q, want missing signature", v[0].RejectionReason)
	}
}

func TestAdapterFindProgressByEmailEmptyResult(t *testing.T) {
	svc := &mockCorpSigningService{
		findProgressByEmailFn: func(linkId, email, code string) ([]app.CorpSigningProgressDTO, error) {
			return []app.CorpSigningProgressDTO{}, nil
		},
	}
	adapter := NewCorpSigningAdapter(svc, nil)

	r, merr := adapter.FindProgressByEmail(testLinkId, "nobody@example.com", "code")
	if merr != nil {
		t.Fatalf("unexpected error: %v", merr)
	}

	v, ok := r.([]app.CorpSigningProgressDTO)
	if !ok {
		t.Fatalf("result type = %T, want []app.CorpSigningProgressDTO", r)
	}
	if len(v) != 0 {
		t.Errorf("result count: got %d, want 0", len(v))
	}
}
