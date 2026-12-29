package app

import (
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/util"
)

type CmdToSignCorpCLA struct {
	Link             domain.LinkInfo
	CorpName         dp.CorpName
	Rep              domain.Representative
	AllSingingInfo   domain.AllSingingInfo
	VerificationCode string
}

func (cmd *CmdToSignCorpCLA) toCorpSigning() domain.CorpSigning {
	return domain.CorpSigning{
		Date:           util.Date(),
		Link:           cmd.Link,
		Rep:            cmd.Rep,
		Corp:           domain.NewCorporation(cmd.CorpName, cmd.Rep.EmailAddr),
		AllInfo:        cmd.AllSingingInfo,
		ApprovalStatus: domain.ApprovalStatusPending,
	}
}

func (cmd *CmdToSignCorpCLA) toCmd() cmdToCreateCodeForCorpSigning {
	return cmdToCreateCodeForCorpSigning{
		Id:        cmd.Link.Id,
		EmailAddr: cmd.Rep.EmailAddr,
	}
}

type CorpSigningPageDTO struct {
	Total int64
	Data  []CorpSigningDTO
}

type CorpSigningDTO struct {
	Id              string `json:"id"`
	Version         int    `json:"version"`
	Date            string `json:"date"`
	Language        string `json:"cla_language"`
	CorpName        string `json:"corporation_name"`
	RepName         string `json:"rep_name"`
	RepEmail        string `json:"rep_email"`
	HasAdminAdded   bool   `json:"has_admin_added"`
	HasPDFUploaded  bool   `json:"has_pdf_uploaded"`
	AdminAddedDate  string `json:"admin_added_date"`
	ApprovalStatus  string `json:"approval_status"`
	RejectionReason string `json:"rejection_reason"`
}

type CorpSigningInfoDTO struct {
	Date     string                `json:"date"`
	CLAId    string                `json:"cla_id"`
	Language string                `json:"cla_language"`
	CorpName string                `json:"corporation_name"`
	RepName  string                `json:"rep_name"`
	RepEmail string                `json:"rep_email"`
	AllInfo  domain.AllSingingInfo `json:"info"`
}

type CmdToFindCorpSummary = CmdToCheckSinging

type CorpSummaryDTO struct {
	CorpName      string `json:"corp_name"`
	CorpSigningId string `json:"corp_signing_id"`
}

type CorpSigningPendingDTO struct {
	Id             string
	CorpName       string
	AdminEmail     string
	SignedCLAId    string
	PendingCLAId   string
	NotifyCount    int
	LastNotifyTime int64
}

// CorpSigningProgressDTO is the public, minimal payload returned by the
// link-scoped, anonymous progress-by-email endpoint. It exposes only the
// fields a caller needs to follow the approval lifecycle of their own
// application.
type CorpSigningProgressDTO struct {
	CorpName        string `json:"corp_name"`
	Date            string `json:"date"`
	ApprovalStatus  string `json:"status"`
	RejectionReason string `json:"rejection_reason"`
}

// CorpSigningProgressResult is the payload of the progress query: the corp
// signing applications the email has submitted, plus the state of the
// email's employee signing in the community, if any.
type CorpSigningProgressResult struct {
	Applications    []CorpSigningProgressDTO `json:"applications"`
	EmployeeSigning *EmployeeSigningProgress `json:"employee_signing"`
}

// EmployeeSigningProgress reports the approval state of the employee
// signing bound to the queried email: pending means submitted and awaiting
// the corp admin's activation, enabled means active.
type EmployeeSigningProgress struct {
	Status string `json:"status"`
}

const (
	EmployeeSigningStatusPending = "pending"
	EmployeeSigningStatusEnabled = "enabled"
)
