package repositoryimpl

import (
	"testing"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

const testRejectionReason = "materials incomplete"

func newCorpSigningForDO(approvalStatus string, autoApproveEmployees bool) *domain.CorpSigning {
	return &domain.CorpSigning{
		Id:                   "abc",
		Link:                 domain.LinkInfo{Id: "link1", CLAInfo: domain.CLAInfo{CLAId: "cla1", Language: dp.CreateLanguage("en")}},
		Rep:                  domain.Representative{Name: dp.CreateName("Rep"), EmailAddr: dp.CreateEmailAddr("rep@test.com")},
		Corp:                 domain.Corporation{Name: dp.CreateCorpName("Corp"), PrimaryEmailDomain: "test.com", AllEmailDomains: []string{"test.com"}},
		ApprovalStatus:       approvalStatus,
		AutoApproveEmployees: autoApproveEmployees,
	}
}

func TestCorpSigningDOAutoApproveMapping(t *testing.T) {
	tests := []struct {
		name    string
		enabled bool
	}{
		{"enabled", true},
		{"disabled", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := newCorpSigningForDO("", tt.enabled)

			do := toCorpSigningDO(cs)
			if do.AutoApproveEmployees != tt.enabled {
				t.Errorf("toCorpSigningDO: AutoApproveEmployees got %v, want %v", do.AutoApproveEmployees, tt.enabled)
			}

			back := do.toCorpSigning()
			if back.AutoApproveEmployees != tt.enabled {
				t.Errorf("toCorpSigning: AutoApproveEmployees got %v, want %v", back.AutoApproveEmployees, tt.enabled)
			}
		})
	}
}

func TestCorpSigningDOAutoApproveDefaultFalse(t *testing.T) {
	do := corpSigningDO{}
	cs := do.toCorpSigning()
	if cs.AutoApproveEmployees {
		t.Error("missing auto_approve_employees field should read as false (zero value)")
	}
}

func TestCorpSigningDOForMigrateAutoApproveMapping(t *testing.T) {
	cs := newCorpSigningForDO("", true)
	do := toCorpSigningDOForMigrate(cs)
	if !do.AutoApproveEmployees {
		t.Error("toCorpSigningDOForMigrate: AutoApproveEmployees should be true")
	}
}

func TestCorpSigningDOApprovalStatusMapping(t *testing.T) {
	tests := []struct {
		name   string
		status string
	}{
		{"approved", domain.ApprovalStatusApproved},
		{"rejected", domain.ApprovalStatusRejected},
		{"pending", domain.ApprovalStatusPending},
		{"empty for old data", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := newCorpSigningForDO(tt.status, false)

			do := toCorpSigningDO(cs)
			if do.ApprovalStatus != tt.status {
				t.Errorf("toCorpSigningDO: ApprovalStatus got %q, want %q", do.ApprovalStatus, tt.status)
			}

			back := do.toCorpSigning()
			if back.ApprovalStatus != tt.status {
				t.Errorf("toCorpSigning: ApprovalStatus got %q, want %q", back.ApprovalStatus, tt.status)
			}
		})
	}
}

func TestCorpSigningDOForMigrateApprovalStatusMapping(t *testing.T) {
	cs := newCorpSigningForDO(domain.ApprovalStatusApproved, false)
	do := toCorpSigningDOForMigrate(cs)
	if do.ApprovalStatus != domain.ApprovalStatusApproved {
		t.Errorf("toCorpSigningDOForMigrate: ApprovalStatus got %q, want %q", do.ApprovalStatus, domain.ApprovalStatusApproved)
	}
}

func TestCorpSigningDOApprovalStatusDefaultEmpty(t *testing.T) {
	do := corpSigningDO{}
	cs := do.toCorpSigning()
	if cs.ApprovalStatus != "" {
		t.Errorf("missing approval_status field should read as empty string (zero value), got %q", cs.ApprovalStatus)
	}
}

func TestCorpSigningDORejectionReasonMapping(t *testing.T) {
	cs := newCorpSigningForDO(domain.ApprovalStatusRejected, false)
	cs.RejectionReason = testRejectionReason

	do := toCorpSigningDO(cs)
	if do.RejectionReason != testRejectionReason {
		t.Errorf("toCorpSigningDO: RejectionReason got %q", do.RejectionReason)
	}

	back := do.toCorpSigning()
	if back.RejectionReason != testRejectionReason {
		t.Errorf("toCorpSigning: RejectionReason got %q", back.RejectionReason)
	}

	summary := do.toCorpSigningSummary()
	if summary.RejectionReason != testRejectionReason {
		t.Errorf("toCorpSigningSummary: RejectionReason got %q", summary.RejectionReason)
	}
}
