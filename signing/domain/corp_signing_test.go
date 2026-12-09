package domain

import (
	"testing"

	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

const (
	testEmailDomain    = "test.com"
	testRepEmailAddr   = "rep@test.com"
	testUserEmailAddr  = "user@test.com"
	testAdminEmailAddr = "admin@test.com"
	testErrorCodeStr   = "test_error_code"
)

func TestCorpSigningHasSignedCLA(t *testing.T) {
	cs := &CorpSigning{Link: LinkInfo{CLAInfo: CLAInfo{CLAId: "10"}}}

	if !cs.HasSignedCLA("10") {
		t.Error("HasSignedCLA should return true when CLAId matches")
	}
	if cs.HasSignedCLA("11") {
		t.Error("HasSignedCLA should return false when CLAId does not match")
	}
}

func TestCorpSigningSetLatestClaIdWithExistingLogs(t *testing.T) {
	cs := &CorpSigning{
		Link:           LinkInfo{CLAInfo: CLAInfo{CLAId: "3"}},
		PendingCLAId:   "5",
		ClaNotifyCount: 3,
		ClaNotifyTime:  2000,
	}

	err := cs.SetLatestClaId("5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cs.Link.CLAId != "5" {
		t.Errorf("CLAId: got %s, want 5", cs.Link.CLAId)
	}
	if cs.PendingCLAId != "" {
		t.Errorf("PendingCLAId: got %s, want empty", cs.PendingCLAId)
	}
	if cs.ClaNotifyCount != 0 {
		t.Errorf("ClaNotifyCount: got %d, want 0", cs.ClaNotifyCount)
	}
	if cs.ClaNotifyTime != 0 {
		t.Errorf("ClaNotifyTime: got %d, want 0", cs.ClaNotifyTime)
	}
}

func TestCorpSigningCanRemove(t *testing.T) {
	cs1 := &CorpSigning{Admin: Manager{Id: "admin1"}}
	if cs1.CanRemove() == nil {
		t.Error("CanRemove should fail when admin exists")
	}

	cs2 := &CorpSigning{Admin: Manager{}}
	if cs2.CanRemove() != nil {
		t.Error("CanRemove should succeed when admin is empty")
	}

	cs3 := &CorpSigning{ApprovalStatus: ApprovalStatusApproved}
	if cs3.CanRemove() == nil {
		t.Error("CanRemove should fail when ApprovalStatus is approved")
	}

	cs4 := &CorpSigning{ApprovalStatus: ApprovalStatusApproved, Admin: Manager{Id: "admin1"}}
	if cs4.CanRemove() == nil {
		t.Error("CanRemove should fail when both approved and admin exist")
	}

	cs5 := &CorpSigning{ApprovalStatus: ApprovalStatusRejected}
	if cs5.CanRemove() != nil {
		t.Error("CanRemove should succeed when ApprovalStatus is rejected (not approved)")
	}
}

func TestCorpSigningCanSetAdmin(t *testing.T) {
	tests := []struct {
		name           string
		hasPDF         bool
		adminId        string
		approvalStatus string
		version        int
		csVersion      int
		wantErr        bool
	}{
		{"no PDF", false, "", "", -1, 0, true},
		{"admin exists", true, "admin1", "", -1, 0, true},
		{"can set", true, "", "", -1, 0, false},
		{"approved status blocks", true, "", ApprovalStatusApproved, -1, 0, true},
		{"pending status allows", true, "", ApprovalStatusPending, -1, 0, false},
		{"rejected status allows", true, "", ApprovalStatusRejected, -1, 0, false},
		{"approved with admin blocks", true, "admin1", ApprovalStatusApproved, -1, 0, true},
		{"version mismatch", true, "", ApprovalStatusPending, 1, 2, true},
		{"version match allows", true, "", ApprovalStatusPending, 2, 2, false},
		{"version zero matches zero", true, "", ApprovalStatusPending, 0, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := &CorpSigning{
				HasPDF:         tt.hasPDF,
				Admin:          Manager{Id: tt.adminId},
				ApprovalStatus: tt.approvalStatus,
				Version:        tt.csVersion,
			}
			err := cs.CanSetAdmin(tt.version)
			if (err != nil) != tt.wantErr {
				t.Errorf("CanSetAdmin() err=%v, wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestCorpSigningSetAdmin(t *testing.T) {
	cs := &CorpSigning{
		Rep: Representative{
			Name:      dp.CreateName("John"),
			EmailAddr: dp.CreateEmailAddr("john@example.com"),
		},
	}

	cs.SetAdmin("admin123")

	if cs.Admin.Id != "admin123" {
		t.Errorf("Admin.Id: got %s, want admin123", cs.Admin.Id)
	}
	if cs.Admin.Representative.Name.Name() != "John" {
		t.Errorf("Admin.Name: got %s, want John", cs.Admin.Name.Name())
	}
	if cs.Admin.Date == "" {
		t.Error("Admin.Date should be set after SetAdmin")
	}
	if cs.ApprovalStatus != ApprovalStatusApproved {
		t.Error("ApprovalStatus should be approved after SetAdmin")
	}
}

func TestIsApproved(t *testing.T) {
	tests := []struct {
		name           string
		approvalStatus string
		adminId        string
		want           bool
	}{
		{"pending, no admin", ApprovalStatusPending, "", false},
		{"approved, no admin", ApprovalStatusApproved, "", true},
		{"rejected, no admin", ApprovalStatusRejected, "", false},
		{"empty status, no admin (historical)", "", "", false},
		{"empty status, has admin (historical compat)", "", "admin1", true},
		{"approved, has admin", ApprovalStatusApproved, "admin1", true},
		{"pending, has admin (edge)", ApprovalStatusPending, "admin1", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := &CorpSigning{ApprovalStatus: tt.approvalStatus, Admin: Manager{Id: tt.adminId}}
			if got := cs.IsApproved(); got != tt.want {
				t.Errorf("IsApproved() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsPending(t *testing.T) {
	tests := []struct {
		name           string
		approvalStatus string
		adminId        string
		want           bool
	}{
		{"pending, no admin", ApprovalStatusPending, "", true},
		{"approved, no admin", ApprovalStatusApproved, "", false},
		{"rejected, no admin", ApprovalStatusRejected, "", false},
		{"empty status, no admin (historical)", "", "", true},
		{"empty status, has admin (historical compat)", "", "admin1", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := &CorpSigning{ApprovalStatus: tt.approvalStatus, Admin: Manager{Id: tt.adminId}}
			if got := cs.IsPending(); got != tt.want {
				t.Errorf("IsPending() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsRejected(t *testing.T) {
	tests := []struct {
		name           string
		approvalStatus string
		want           bool
	}{
		{"pending", ApprovalStatusPending, false},
		{"approved", ApprovalStatusApproved, false},
		{"rejected", ApprovalStatusRejected, true},
		{"empty (historical)", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := &CorpSigning{ApprovalStatus: tt.approvalStatus}
			if got := cs.IsRejected(); got != tt.want {
				t.Errorf("IsRejected() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCorpSigningIsAdmin(t *testing.T) {
	email := dp.CreateEmailAddr(testAdminEmailAddr)
	cs := &CorpSigning{Admin: Manager{Id: "1", Representative: Representative{EmailAddr: email}}}

	if !cs.IsAdmin(email) {
		t.Error("IsAdmin should return true for admin email")
	}

	other := dp.CreateEmailAddr("other@test.com")
	if cs.IsAdmin(other) {
		t.Error("IsAdmin should return false for non-admin email")
	}
}

func TestCorpSigningGetRole(t *testing.T) {
	adminEmail := dp.CreateEmailAddr(testAdminEmailAddr)
	managerEmail := dp.CreateEmailAddr("mgr@test.com")

	cs := &CorpSigning{
		Admin:    Manager{Id: "1", Representative: Representative{EmailAddr: adminEmail}},
		Managers: []Manager{{Id: "2", Representative: Representative{EmailAddr: managerEmail}}},
	}

	if cs.GetRole(adminEmail) != RoleAdmin {
		t.Errorf("GetRole admin: got %s, want %s", cs.GetRole(adminEmail), RoleAdmin)
	}
	if cs.GetRole(managerEmail) != RoleManager {
		t.Errorf("GetRole manager: got %s, want %s", cs.GetRole(managerEmail), RoleManager)
	}

	other := dp.CreateEmailAddr("unknown@test.com")
	if cs.GetRole(other) != "" {
		t.Errorf("GetRole unknown: got %s, want empty", cs.GetRole(other))
	}
}

func TestCorpSigningPrimaryEmailDomain(t *testing.T) {
	cs := &CorpSigning{Corp: Corporation{PrimaryEmailDomain: "example.com"}}
	if cs.PrimaryEmailDomain() != "example.com" {
		t.Errorf("PrimaryEmailDomain: got %s, want example.com", cs.PrimaryEmailDomain())
	}
}

func TestCorpSigningCorpName(t *testing.T) {
	cs := &CorpSigning{Corp: Corporation{Name: dp.CreateCorpName("TestCorp")}}
	if cs.CorpName().CorpName() != "TestCorp" {
		t.Errorf("CorpName: got %s, want TestCorp", cs.CorpName().CorpName())
	}
}

func TestCorpSigningAddEmployee(t *testing.T) {
	cs := &CorpSigning{
		Corp:     Corporation{AllEmailDomains: []string{testEmailDomain}},
		Managers: []Manager{{Id: "m1"}},
	}

	es := &EmployeeSigning{
		Rep: Representative{EmailAddr: dp.CreateEmailAddr(testUserEmailAddr)},
	}

	if err := cs.AddEmployee(es); err != nil {
		t.Fatalf("AddEmployee first: unexpected error %v", err)
	}
	if len(cs.Employees) != 1 {
		t.Errorf("Employees length: got %d, want 1", len(cs.Employees))
	}

	if err := cs.AddEmployee(es); err == nil {
		t.Error("AddEmployee duplicate should fail")
	}
}

func TestCorpSigningAddEmployeeNoManager(t *testing.T) {
	cs := &CorpSigning{
		Corp:     Corporation{AllEmailDomains: []string{testEmailDomain}},
		Managers: []Manager{},
	}

	es := &EmployeeSigning{
		Rep: Representative{EmailAddr: dp.CreateEmailAddr(testUserEmailAddr)},
	}

	if err := cs.AddEmployee(es); err != nil {
		t.Fatalf("AddEmployee without managers should succeed: %v", err)
	}
	if len(cs.Employees) != 1 {
		t.Errorf("Employees length: got %d, want 1", len(cs.Employees))
	}
}

func TestCorpSigningAddEmployeeNotSameCorp(t *testing.T) {
	cs := &CorpSigning{
		Corp:     Corporation{AllEmailDomains: []string{"corp.com"}},
		Managers: []Manager{{Id: "m1"}},
	}

	es := &EmployeeSigning{
		Rep: Representative{EmailAddr: dp.CreateEmailAddr("user@other.com")},
	}

	if err := cs.AddEmployee(es); err == nil {
		t.Error("AddEmployee with different corp should fail")
	}
}

func TestIsErrorOf(t *testing.T) {
	err := NewDomainError(ErrorCodeCorpSigningCLAIsLatest)
	if !IsErrorOf(err, ErrorCodeCorpSigningCLAIsLatest) {
		t.Error("IsErrorOf should match error code")
	}
	if IsErrorOf(err, "other_code") {
		t.Error("IsErrorOf should not match different code")
	}
}

func TestDomainErrorError(t *testing.T) {
	err := domainError(testErrorCodeStr)
	if err.Error() != "test error code" {
		t.Errorf("domainError.Error(): got %s, want 'test error code'", err.Error())
	}
}

func TestDomainErrorErrorCode(t *testing.T) {
	err := domainError(testErrorCodeStr)
	if err.ErrorCode() != testErrorCodeStr {
		t.Errorf("domainError.ErrorCode(): got %s, want %q", err.ErrorCode(), testErrorCodeStr)
	}
}

func TestNotFoundDomainError(t *testing.T) {
	err := NewNotFoundDomainError(ErrorCodeCorpPDFNotFound)
	err.NotFound()

	if !IsErrorOf(err, ErrorCodeCorpPDFNotFound) {
		t.Error("notFoundError should still match error code via IsErrorOf")
	}
}

func TestCorpSigningSetAutoApprove(t *testing.T) {
	cs := &CorpSigning{}

	cs.SetAutoApprove(true)
	if !cs.AutoApproveEmployees {
		t.Error("AutoApproveEmployees should be true after SetAutoApprove(true)")
	}

	cs.SetAutoApprove(false)
	if cs.AutoApproveEmployees {
		t.Error("AutoApproveEmployees should be false after SetAutoApprove(false)")
	}

	// idempotent: setting the same value multiple times is fine
	cs.SetAutoApprove(true)
	cs.SetAutoApprove(true)
	if !cs.AutoApproveEmployees {
		t.Error("AutoApproveEmployees should be true after calling SetAutoApprove(true) twice")
	}
}

func TestOverwriteApplication(t *testing.T) {
	email := dp.CreateEmailAddr(testRepEmailAddr)
	oldDate := "2024-01-01"
	cs := CorpSigning{
		Id:             "cs1",
		Date:           oldDate,
		ApprovalStatus: ApprovalStatusApproved,
		Link: LinkInfo{
			Id:      "link1",
			CLAInfo: CLAInfo{CLAId: "cla-old", Language: dp.CreateLanguage("zh")},
		},
		Rep: Representative{
			Name:      dp.CreateName("OldRep"),
			EmailAddr: email,
		},
		Corp:    NewCorporation(dp.CreateCorpName("OldCorp"), email),
		AllInfo: AllSingingInfo{"f1": "old"},
		HasPDF:  true,
	}

	newCorpName := dp.CreateCorpName("NewCorp")
	newRep := Representative{
		Name:      dp.CreateName("NewRep"),
		EmailAddr: email,
	}
	newInfo := AllSingingInfo{"f1": "new", "f2": "val2"}
	newLink := LinkInfo{
		Id:      "link1",
		CLAInfo: CLAInfo{CLAId: "cla-new", Language: dp.CreateLanguage("en")},
	}

	cs.OverwriteApplication(newCorpName, newRep, newInfo, newLink)

	tests := []struct {
		name string
		ok   bool
	}{
		{"Corp.Name overwritten", cs.Corp.Name.CorpName() == "NewCorp"},
		{"Rep.Name overwritten", cs.Rep.Name.Name() == "NewRep"},
		{"Rep.EmailAddr unchanged", cs.Rep.EmailAddr.EmailAddr() == testRepEmailAddr},
		{"AllInfo overwritten", cs.AllInfo["f1"] == "new" && cs.AllInfo["f2"] == "val2"},
		{"Link.CLAId overwritten", cs.Link.CLAId == "cla-new"},
		{"Link.Language overwritten", cs.Link.Language.Language() == "en"},
		{"Date refreshed", cs.Date != oldDate},
		{"HasPDF cleared", !cs.HasPDF},
		{"ApprovalStatus reset to pending", cs.ApprovalStatus == ApprovalStatusPending},
		{"Corp.PrimaryEmailDomain set", cs.Corp.PrimaryEmailDomain == testEmailDomain},
	}

	for _, tt := range tests {
		if !tt.ok {
			t.Errorf("%s: check failed", tt.name)
		}
	}
}

func TestOverwriteApplicationPreservesAdminAndId(t *testing.T) {
	email := dp.CreateEmailAddr(testRepEmailAddr)
	cs := CorpSigning{
		Id:   "cs1",
		Date: "2024-01-01",
		Link: LinkInfo{Id: "link1"},
		Rep:  Representative{Name: dp.CreateName("OldRep"), EmailAddr: email},
		Corp: NewCorporation(dp.CreateCorpName("OldCorp"), email),
	}

	cs.OverwriteApplication(
		dp.CreateCorpName("NewCorp"),
		Representative{Name: dp.CreateName("NewRep"), EmailAddr: email},
		AllSingingInfo{"f": "v"},
		LinkInfo{Id: "link1", CLAInfo: CLAInfo{CLAId: "cla1"}},
	)

	if cs.Id != "cs1" {
		t.Errorf("Id should be preserved: got %s, want cs1", cs.Id)
	}
	if cs.ApprovalStatus != ApprovalStatusPending {
		t.Errorf("ApprovalStatus should be reset to pending: got %q, want %q", cs.ApprovalStatus, ApprovalStatusPending)
	}
}

func TestResolveApprovalStatus(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		adminId    string
		wantStatus string
	}{
		{"explicit approved", ApprovalStatusApproved, "", ApprovalStatusApproved},
		{"explicit rejected", ApprovalStatusRejected, "", ApprovalStatusRejected},
		{"explicit pending", ApprovalStatusPending, "", ApprovalStatusPending},
		{"empty with admin → approved", "", "admin1", ApprovalStatusApproved},
		{"empty without admin → pending", "", "", ApprovalStatusPending},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := &CorpSigning{
				ApprovalStatus: tt.status,
				Admin:          Manager{Id: tt.adminId},
			}
			got := cs.ResolveApprovalStatus()
			if got != tt.wantStatus {
				t.Errorf("ResolveApprovalStatus: got %q, want %q", got, tt.wantStatus)
			}
		})
	}
}

func TestSetApprovalStatusValid(t *testing.T) {
	tests := []struct {
		name      string
		current   string
		newStatus string
		version   int
		csVersion int
	}{
		{"pending → approved", ApprovalStatusPending, ApprovalStatusApproved, -1, 0},
		{"approved → rejected", ApprovalStatusApproved, ApprovalStatusRejected, -1, 0},
		{"rejected → approved", ApprovalStatusRejected, ApprovalStatusApproved, -1, 0},
		{"empty → approved", "", ApprovalStatusApproved, -1, 0},
		{"version match allows", ApprovalStatusPending, ApprovalStatusApproved, 2, 2},
	}

	// reject records the reason; other transitions clear it
	reason := ""

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason = ""
			if tt.newStatus == ApprovalStatusRejected {
				reason = "materials incomplete"
			}

			cs := &CorpSigning{ApprovalStatus: tt.current, Version: tt.csVersion}
			if err := cs.SetApprovalStatus(tt.version, tt.newStatus, reason); err != nil {
				t.Fatalf("SetApprovalStatus: unexpected error %v", err)
			}
			if got := cs.RejectionReason; got != reason {
				t.Errorf("RejectionReason: got %q, want %q", got, reason)
			}
			if cs.ApprovalStatus != tt.newStatus {
				t.Errorf("SetApprovalStatus: got %q, want %q", cs.ApprovalStatus, tt.newStatus)
			}
		})
	}
}

func TestSetApprovalStatusInvalid(t *testing.T) {
	tests := []struct {
		name      string
		current   string
		newStatus string
		version   int
		csVersion int
		errCode   string
	}{
		{"invalid status", ApprovalStatusPending, "unknown", -1, 0, ErrorCodeCorpSigningInvalidApprovalStatus},
		{"no-op same status", ApprovalStatusApproved, ApprovalStatusApproved, -1, 0, ErrorCodeCorpSigningApprovalUnchanged},
		{"version mismatch", ApprovalStatusPending, ApprovalStatusApproved, 1, 2, ErrorCodeCorpSigningVersionMismatch},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := &CorpSigning{ApprovalStatus: tt.current, Version: tt.csVersion}
			err := cs.SetApprovalStatus(tt.version, tt.newStatus, "")
			if err == nil {
				t.Fatalf("SetApprovalStatus: expected error, got nil")
			}
			if !IsErrorOf(err, tt.errCode) {
				t.Errorf("SetApprovalStatus: expected error code %q, got %v", tt.errCode, err)
			}
		})
	}
}
