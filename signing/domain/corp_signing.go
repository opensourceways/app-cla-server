package domain

import (
	"time"

	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

const (
	RoleAdmin   = "admin"
	RoleManager = "manager"
)

const (
	ApprovalStatusPending  = "pending"
	ApprovalStatusApproved = "approved"
	ApprovalStatusRejected = "rejected"
)

type AllSingingInfo = map[string]string

type Representative struct {
	Name      dp.Name
	EmailAddr dp.EmailAddr
}

type CLAInfo struct {
	CLAId    string
	Language dp.Language
}

type LinkInfo struct {
	Id string

	CLAInfo
}

type CorpSigning struct {
	Id      string
	Date    string
	Link    LinkInfo
	Rep     Representative
	Corp    Corporation
	AllInfo AllSingingInfo

	HasPDF    bool // true if pdf has uploaded
	Admin     Manager
	Managers  []Manager
	Employees []EmployeeSigning
	Version   int

	PendingCLAId   string // 待同意的 CLA 版本
	ClaNotifyCount int    // 已发送通知次数
	ClaNotifyTime  int64  // 上次通知时间(unix timestamp)

	AutoApproveEmployees bool // 企业超管开启后，员工签署自动通过，无需管理员审批

	ApprovalStatus string // 企业法人申请审批状态: pending/approved/rejected。
	// 历史记录无此字段时为空，通过 Admin 非空兼容判断为 approved。

	// RejectionReason 是最近一次审批拒绝的原因；仅 rejected 状态非空。
	RejectionReason string
}

func (cs *CorpSigning) CorpName() dp.CorpName {
	return cs.Corp.Name
}

func (cs *CorpSigning) IsAdmin(userEmail dp.EmailAddr) bool {
	return cs.Admin.isMe(userEmail)
}

func (cs *CorpSigning) GetRole(e dp.EmailAddr) string {
	if cs.Admin.hasEmail(e) {
		return RoleAdmin
	}

	for i := range cs.Managers {
		if cs.Managers[i].hasEmail(e) {
			return RoleManager
		}
	}

	return ""
}

func (cs *CorpSigning) PrimaryEmailDomain() string {
	return cs.Corp.PrimaryEmailDomain
}

// InferApprovalStatus returns the effective approval status, inferring
// approved/pending from the admin field for legacy records that predate
// the approval_status field. It is the single source of this rule.
func InferApprovalStatus(status string, adminIsEmpty bool) string {
	if status != "" {
		return status
	}
	if !adminIsEmpty {
		return ApprovalStatusApproved
	}
	return ApprovalStatusPending
}

func (cs *CorpSigning) IsApproved() bool {
	return cs.ResolveApprovalStatus() == ApprovalStatusApproved
}

func (cs *CorpSigning) IsPending() bool {
	return cs.ResolveApprovalStatus() == ApprovalStatusPending
}

func (cs *CorpSigning) IsRejected() bool {
	return cs.ApprovalStatus == ApprovalStatusRejected
}

func (cs *CorpSigning) CanRemove() error {
	if cs.IsApproved() {
		return NewDomainError(ErrorCodeCorpSigningCanNotDelete)
	}

	return nil
}

// CanSetAdmin reports whether the corp admin can be set now.
// A negative version skips the version-consistency check.
func (cs *CorpSigning) CanSetAdmin(version int) error {
	if !cs.HasPDF {
		return NewNotFoundDomainError(ErrorCodeCorpPDFNotFound)
	}

	if version >= 0 && version != cs.Version {
		return NewDomainError(ErrorCodeCorpSigningVersionMismatch)
	}

	if cs.IsApproved() {
		return NewDomainError(ErrorCodeCorpAdminExists)
	}

	return nil
}

func (cs *CorpSigning) SetAdmin(adminId string) {
	cs.Admin.Id = adminId
	cs.Admin.Representative = cs.Rep
	cs.Admin.Date = time.Now().Format("2006-01-02")
	cs.ApprovalStatus = ApprovalStatusApproved
}

func (cs *CorpSigning) AddEmailDomain(email dp.EmailAddr) error {
	return cs.Corp.addEmailDomain(email.Domain())
}

func (cs *CorpSigning) AddManagers(managers []Manager) error {
	if len(cs.Managers)+len(managers) > config.MaxNumOfEmployeeManager {
		return NewDomainError(ErrorCodeEmployeeManagerTooMany)
	}

	for i := range managers {
		item := &managers[i]

		if !cs.isSameCorp(item.EmailAddr) {
			return NewDomainError(ErrorCodeEmployeeManagerNotSameCorp)
		}

		if cs.hasManager(item) {
			return NewDomainError(ErrorCodeEmployeeManagerExists)
		}

		if cs.Admin.IsSame(item) {
			return NewDomainError(ErrorCodeEmployeeManagerAdminAsManager)
		}
	}

	return nil
}

func (cs *CorpSigning) RemoveManagers(managers []string) ([]Manager, error) {
	if len(managers) > config.MaxNumOfEmployeeManager {
		return nil, NewDomainError(ErrorCodeEmployeeManagerTooMany)
	}

	toRemove := make(map[int]bool)

	for i := range managers {
		j, exists := cs.posOfManager(managers[i])
		if !exists {
			return nil, NewDomainError(ErrorCodeEmployeeManagerNotExists)
		}
		toRemove[j] = true
	}

	var r = []Manager{}

	if n := len(cs.Managers) - len(toRemove); n <= 0 {
		r = cs.Managers
		cs.Managers = nil
	} else {
		m := make([]Manager, 0, n)
		r = make([]Manager, 0, len(toRemove))

		for i := range cs.Managers {
			if toRemove[i] {
				r = append(r, cs.Managers[i])
			} else {
				m = append(m, cs.Managers[i])
			}
		}

		cs.Managers = m
	}

	return r, nil
}

func (cs *CorpSigning) AddEmployee(es *EmployeeSigning) error {
	if !cs.isSameCorp(es.Rep.EmailAddr) {
		return NewDomainError(ErrorCodeEmployeeNotSameCorp)
	}

	for i := range cs.Employees {
		if cs.Employees[i].isMe(es) {
			return NewDomainError(ErrorCodeEmployeeSigningReSigning)
		}
	}

	cs.Employees = append(cs.Employees, *es)

	return nil
}

// CollectEmployee appends an employee signing collected from a historical
// individual signing. Unlike AddEmployee, it allows a different email domain
// case-insensitively: the corp pdf can be uploaded before any manager exists,
// and the collected record stays disabled until a manager activates it.
func (cs *CorpSigning) CollectEmployee(es *EmployeeSigning) error {
	if !cs.isSameCorpIgnoreCase(es.Rep.EmailAddr) {
		return NewDomainError(ErrorCodeEmployeeNotSameCorp)
	}

	for i := range cs.Employees {
		if cs.Employees[i].isMe(es) {
			return NewDomainError(ErrorCodeEmployeeSigningReSigning)
		}
	}

	cs.Employees = append(cs.Employees, *es)

	return nil
}

func (cs *CorpSigning) UpdateEmployee(index string, enabled bool) (es *EmployeeSigning, err error) {
	i, ok := cs.posOfEmployee(index)
	if !ok {
		err = NewDomainError(ErrorCodeEmployeeSigningNotFound)

		return
	}

	es = &cs.Employees[i]

	if enabled {
		err = es.enable()
	} else {
		err = es.disable()
	}

	return
}

func (cs *CorpSigning) RemoveEmployee(index string) (es *EmployeeSigning, err error) {
	i, ok := cs.posOfEmployee(index)
	if !ok {
		err = NewDomainError(ErrorCodeEmployeeSigningNotFound)

		return
	}

	es = &cs.Employees[i]

	err = es.remove()

	return
}

func (cs *CorpSigning) isSameCorp(email dp.EmailAddr) bool {
	return cs.Corp.isMyEmail(email)
}

func (cs *CorpSigning) isSameCorpIgnoreCase(email dp.EmailAddr) bool {
	return cs.Corp.isMyEmailIgnoreCase(email)
}

func (cs *CorpSigning) hasManager(m *Manager) bool {
	for j := range cs.Managers {
		if cs.Managers[j].IsSame(m) {
			return true
		}
	}

	return false
}

func (cs *CorpSigning) posOfManager(index string) (int, bool) {
	for j := range cs.Managers {
		if cs.Managers[j].Id == index {
			return j, true
		}
	}

	return 0, false
}

func (cs *CorpSigning) posOfEmployee(index string) (int, bool) {
	for j := range cs.Employees {
		if cs.Employees[j].Id == index {
			return j, true
		}
	}

	return 0, false
}

func (cs *CorpSigning) HasSignedCLA(latestClaId string) bool {
	return cs.Link.CLAId == latestClaId
}

// SetAutoApprove sets the auto-approval preference for employee signings.
// It is idempotent and can be called regardless of the current value.
func (cs *CorpSigning) SetAutoApprove(enabled bool) {
	cs.AutoApproveEmployees = enabled
}

// ResolveApprovalStatus returns the effective approval status. For old data
// where ApprovalStatus is empty, it is inferred from the Admin field:
// admin present  → approved; admin absent → pending.
func (cs *CorpSigning) ResolveApprovalStatus() string {
	return InferApprovalStatus(cs.ApprovalStatus, cs.Admin.IsEmpty())
}

// SetApprovalStatus validates and sets the approval status. It rejects
// unknown values and no-op transitions. The reason is recorded only for
// rejected and cleared otherwise. A negative version skips the
// version-consistency check.
func (cs *CorpSigning) SetApprovalStatus(version int, status, reason string) error {
	switch status {
	case ApprovalStatusApproved, ApprovalStatusRejected, ApprovalStatusPending:
	default:
		return NewDomainError(ErrorCodeCorpSigningInvalidApprovalStatus)
	}

	if version >= 0 && version != cs.Version {
		return NewDomainError(ErrorCodeCorpSigningVersionMismatch)
	}

	if cs.ApprovalStatus == status {
		return NewDomainError(ErrorCodeCorpSigningApprovalUnchanged)
	}

	cs.ApprovalStatus = status
	cs.RejectionReason = ""
	if status == ApprovalStatusRejected {
		cs.RejectionReason = reason
	}

	return nil
}

func (cs *CorpSigning) SetLatestClaId(latestClaId string) error {
	if cs.HasSignedCLA(latestClaId) {
		return NewDomainError(ErrorCodeCorpSigningCLAIsLatest)
	}

	cs.Link.CLAId = latestClaId
	cs.PendingCLAId = ""
	cs.ClaNotifyCount = 0
	cs.ClaNotifyTime = 0

	return nil
}

// UpdateRepresentative replaces the representative of the corp signing and
// synchronizes the admin's representative when an admin exists.
func (cs *CorpSigning) UpdateRepresentative(repName, repEmail string) error {
	newRep, err := NewRepresentative(repName, repEmail)
	if err != nil {
		return err
	}

	if !cs.isSameCorpIgnoreCase(newRep.EmailAddr) {
		return NewDomainError(ErrorCodeEmployeeManagerNotSameCorp)
	}

	cs.Rep = newRep

	if cs.Admin.Id != "" {
		cs.Admin.Representative = newRep
	}

	return nil
}

func NewRepresentative(name, email string) (Representative, error) {
	nameObj, err := dp.NewName(name)
	if err != nil {
		return Representative{}, err
	}

	emailObj, err := dp.NewEmailAddr(email)
	if err != nil {
		return Representative{}, err
	}

	return Representative{
		Name:      nameObj,
		EmailAddr: emailObj,
	}, nil
}

func (cs *CorpSigning) OverwriteApplication(
	newCorpName dp.CorpName, newRep Representative, newInfo AllSingingInfo, newLink LinkInfo,
) {
	cs.Corp = NewCorporation(newCorpName, newRep.EmailAddr)
	cs.Rep = newRep
	cs.AllInfo = newInfo
	cs.Link = newLink
	cs.Date = time.Now().Format(time.DateOnly)
	cs.HasPDF = false
	cs.ApprovalStatus = ApprovalStatusPending
	cs.RejectionReason = ""
}
