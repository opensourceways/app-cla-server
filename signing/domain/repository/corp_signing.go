package repository

import (
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

type CorpSigningSummary struct {
	Id              string
	Version         int
	Date            string
	HasPDF          bool
	CLANotify       string
	ClaNotifyCount  int
	ClaNotifyTime   int64
	ApprovalStatus  string
	RejectionReason string
	Link            domain.LinkInfo
	Rep             domain.Representative
	Corp            domain.Corporation
	Admin           domain.Manager
}

type EmployeeSigningSummary struct {
	Enabled  bool
	ClaId    string
	Language dp.Language
}

type CorpSigningSummaryPage struct {
	Total int64
	Data  []CorpSigningSummary
}

type CorpSummary struct {
	CorpName      dp.CorpName
	CorpSigningId string
}

type CorpSigning interface {
	Update(cs *domain.CorpSigning) error
	Add(*domain.CorpSigning) error
	AddWithPDF(*domain.CorpSigning, []byte) error
	AddForMigrate(*domain.CorpSigning) error
	FindCorpSummary(linkId, domain string) ([]CorpSummary, error)
	FindCorpManagers(linkId, domain string) ([]domain.Manager, error)
	Find(string) (domain.CorpSigning, error)
	Remove(*domain.CorpSigning) error
	FindAll(linkId string) ([]CorpSigningSummary, error)
	FindPage(linkId string, intPage, intPageSize int, adminAdded bool, searchQuery string) (CorpSigningSummaryPage, error)
	FindAllWithPagination(linkId string, offset, limit int) ([]CorpSigningSummary, error)
	CountByLinkId(linkId string) (int64, error)

	FindByEmail(linkId string, email dp.EmailAddr) (domain.CorpSigning, bool, error)
	UpdateApplication(cs *domain.CorpSigning) error
	UpdateApplicationWithPDF(cs *domain.CorpSigning, pdf []byte) error
	FindByNameAndDomain(linkId, corpName, corpDomain string, excludeId string) (bool, error)

	AddEmployee(*domain.CorpSigning, *domain.EmployeeSigning) error
	SaveEmployee(*domain.CorpSigning, *domain.EmployeeSigning) error
	FindEmployees(string) ([]domain.EmployeeSigning, error)
	RemoveEmployee(*domain.CorpSigning, *domain.EmployeeSigning) error
	FindEmployeesByEmail(linkId string, email dp.EmailAddr) (EmployeeSigningSummary, error)

	AddAdmin(*domain.CorpSigning) error

	AddEmployeeManagers(*domain.CorpSigning, []domain.Manager) error
	RemoveEmployeeManagers(*domain.CorpSigning, []string) error
	FindEmployeeManagers(string) ([]domain.Manager, error)

	AddEmailDomain(*domain.CorpSigning, string) error
	FindEmailDomains(string) ([]string, error)

	SaveCorpPDF(*domain.CorpSigning, []byte) error
	FindCorpPDF(string) ([]byte, error)

	HasSignedLink(linkId string) (bool, error)
	HasSignedCLA(*domain.CLAIndex, dp.CLAType) (bool, error)
	UpdateClaId(cs *domain.CorpSigning) error
	UpdateAutoApprove(cs *domain.CorpSigning) error
	UpdateApprovalStatus(cs *domain.CorpSigning) error
	FindPendingAgreements(linkId string) ([]CorpSigningSummary, error)
	SetPendingCLAForLink(linkId, newClaId string) error

	FindProgressByEmail(linkId string, email dp.EmailAddr) ([]CorpSigningSummary, error)
}
