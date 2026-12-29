package adapter

import (
	"testing"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/app"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

const (
	testApprovalCsId        = "cs1"
	msgApprovalExpectedErr  = "UpdateApprovalStatus: expected error, got nil"
	msgExpectedErrorCodeFmt = "expected error code %q, got %q"
)

type mockCorpSigningService struct {
	findByIdx              string
	findCs                 domain.CorpSigning
	findErr                error
	updateApprovalErr      error
	updateApprovalCalled   bool
	lastStatus             string
	lastUserId             string
	lastCsId               string
	lastVersion            int
	findProgressByEmailFn  func(linkId, email, code string) (*app.CorpSigningProgressResult, error)
	sendProgressCodeFn     func(email string) (string, error)
	findProgressByEmailArg string
	findProgressByEmailErr error
}

func (m *mockCorpSigningService) Verify(cmd *app.CmdToCreateVerificationCode) (string, error) {
	return "", nil
}

func (m *mockCorpSigningService) Sign(cmd *app.CmdToSignCorpCLA) error { return nil }

func (m *mockCorpSigningService) SignWithPDF(cmd *app.CmdToSignCorpCLA, pdf []byte) error {
	return nil
}

func (m *mockCorpSigningService) Remove(userId, csId string) error { return nil }

func (m *mockCorpSigningService) Get(userId, csId string, email dp.EmailAddr) (string, app.CorpSigningInfoDTO, error) {
	return "", app.CorpSigningInfoDTO{}, nil
}

func (m *mockCorpSigningService) List(userId, linkId string) ([]app.CorpSigningDTO, error) {
	return nil, nil
}

func (m *mockCorpSigningService) ListPage(userId, linkId string, page, pageSize int, adminAdded bool, searchQuery string) (app.CorpSigningPageDTO, error) {
	return app.CorpSigningPageDTO{}, nil
}

func (m *mockCorpSigningService) FindCorpSummary(cmd *app.CmdToFindCorpSummary) ([]app.CorpSummaryDTO, error) {
	return nil, nil
}

func (m *mockCorpSigningService) FindDiffCLAFile(signingId string) (string, error) {
	return "", nil
}

func (m *mockCorpSigningService) AgreeWithLatestCLA(signingId string) error { return nil }

func (m *mockCorpSigningService) UpdateRepresentative(userId, linkID, signingID, repName, repEmail string) error {
	return nil
}

func (m *mockCorpSigningService) FindPendingAgreements(userId, linkId string) ([]app.CorpSigningPendingDTO, error) {
	return nil, nil
}

func (m *mockCorpSigningService) GetAutoApproval(signingId string) (bool, error) {
	return false, nil
}

func (m *mockCorpSigningService) UpdateAutoApproval(signingId string, enabled bool) error {
	return nil
}

func (m *mockCorpSigningService) UpdateApprovalStatus(userId, csId string, version int, status, reason string) error {
	m.updateApprovalCalled = true
	m.lastUserId = userId
	m.lastCsId = csId
	m.lastVersion = version
	m.lastStatus = status
	return m.updateApprovalErr
}

func (m *mockCorpSigningService) SendProgressQueryCode(linkId, email string) (string, error) {
	if m.sendProgressCodeFn != nil {
		return m.sendProgressCodeFn(email)
	}

	return "code", nil
}

func (m *mockCorpSigningService) FindProgressByEmail(linkId, email, code string) (*app.CorpSigningProgressResult, error) {
	m.findProgressByEmailArg = email
	if m.findProgressByEmailFn != nil {
		return m.findProgressByEmailFn(linkId, email, code)
	}
	if m.findProgressByEmailErr != nil {
		return nil, m.findProgressByEmailErr
	}
	return &app.CorpSigningProgressResult{}, nil
}

func TestAdapterUpdateApprovalStatusSuccess(t *testing.T) {
	svc := &mockCorpSigningService{}
	adapter := NewCorpSigningAdapter(svc, nil)

	err := adapter.UpdateApprovalStatus(testUserId, testApprovalCsId, 3, domain.ApprovalStatusApproved, "")
	if err != nil {
		t.Fatalf("UpdateApprovalStatus: unexpected error %v", err)
	}
	if !svc.updateApprovalCalled {
		t.Error("service UpdateApprovalStatus should be called")
	}
	if svc.lastStatus != domain.ApprovalStatusApproved {
		t.Errorf("status: got %q, want %q", svc.lastStatus, domain.ApprovalStatusApproved)
	}
	if svc.lastVersion != 3 {
		t.Errorf("version: got %d, want 3", svc.lastVersion)
	}
}

func TestAdapterUpdateApprovalStatusDomainError(t *testing.T) {
	svc := &mockCorpSigningService{
		updateApprovalErr: domain.NewDomainError(domain.ErrorCodeCorpSigningApprovalUnchanged),
	}
	adapter := NewCorpSigningAdapter(svc, nil)

	err := adapter.UpdateApprovalStatus(testUserId, testApprovalCsId, -1, domain.ApprovalStatusApproved, "")
	if err == nil {
		t.Fatal(msgApprovalExpectedErr)
	}
	if !err.IsErrorOf(models.ErrCorpSigningApprovalUnchanged) {
		t.Errorf(msgExpectedErrorCodeFmt, models.ErrCorpSigningApprovalUnchanged, err.ErrCode())
	}
}

func TestAdapterUpdateApprovalStatusVersionMismatch(t *testing.T) {
	svc := &mockCorpSigningService{
		updateApprovalErr: domain.NewDomainError(domain.ErrorCodeCorpSigningVersionMismatch),
	}
	adapter := NewCorpSigningAdapter(svc, nil)

	err := adapter.UpdateApprovalStatus(testUserId, testApprovalCsId, 2, domain.ApprovalStatusApproved, "")
	if err == nil {
		t.Fatal(msgApprovalExpectedErr)
	}
	if !err.IsErrorOf(models.ErrCorpSigningVersionMismatch) {
		t.Errorf(msgExpectedErrorCodeFmt, models.ErrCorpSigningVersionMismatch, err.ErrCode())
	}
}

func TestAdapterUpdateApprovalStatusNotFound(t *testing.T) {
	svc := &mockCorpSigningService{
		updateApprovalErr: commonRepo.NewErrorResourceNotFound(nil),
	}
	adapter := NewCorpSigningAdapter(svc, nil)

	err := adapter.UpdateApprovalStatus(testUserId, testApprovalCsId, -1, domain.ApprovalStatusApproved, "")
	if err == nil {
		t.Fatal(msgApprovalExpectedErr)
	}
}
