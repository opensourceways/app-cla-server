package adapter

import (
	"errors"
	"strings"

	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/app"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

func NewCorpSigningAdapter(
	s app.CorpSigningService,
	invalidCorpEmailDomain []string,
) *corpSigningAdatper {
	v := make([]string, len(invalidCorpEmailDomain))
	for i, item := range invalidCorpEmailDomain {
		v[i] = strings.ToLower(item)
	}

	return &corpSigningAdatper{
		s:                      s,
		invalidCorpEmailDomain: v,
	}
}

type corpSigningAdatper struct {
	s                      app.CorpSigningService
	invalidCorpEmailDomain []string
}

func (adapter *corpSigningAdatper) isValidaCorpEmailDomain(v string) bool {
	v = strings.ToLower(v)

	for _, item := range adapter.invalidCorpEmailDomain {
		if item == v {
			return false
		}
	}

	return true
}

func (adapter *corpSigningAdatper) Verify(linkId, email string) (string, models.IModelError) {
	return createCodeForSigning(linkId, email, adapter.s.Verify)
}

func (adapter *corpSigningAdatper) Sign(
	linkId string, opt *models.CorporationSigningCreateOption, claFields []models.CLAField,
) models.IModelError {
	cmd, err := adapter.cmdToSignCorpCLA(linkId, opt, claFields)
	if err != nil {
		return errBadRequestParameter(err)
	}

	if err = adapter.s.Sign(&cmd); err != nil {
		return toModelError(err)
	}

	return nil
}

func (adapter *corpSigningAdatper) SignWithPDF(
	linkId string, opt *models.CorporationSigningCreateOption, claFields []models.CLAField, pdf []byte,
) models.IModelError {
	cmd, err := adapter.cmdToSignCorpCLA(linkId, opt, claFields)
	if err != nil {
		return errBadRequestParameter(err)
	}

	if err = adapter.s.SignWithPDF(&cmd, pdf); err != nil {
		return toModelError(err)
	}

	return nil
}

func (adapter *corpSigningAdatper) cmdToSignCorpCLA(
	linkId string, opt *models.CorporationSigningCreateOption, claFields []models.CLAField,
) (
	cmd app.CmdToSignCorpCLA, err error,
) {
	if !opt.PrivacyChecked {
		err = errors.New("must agree to the privacy statement")

		return
	}

	cmd.Link.Id = linkId
	cmd.Link.CLAId = opt.CLAId
	if cmd.Link.Language, err = dp.NewLanguage(opt.CLALanguage); err != nil {
		return
	}

	if cmd.CorpName, err = dp.NewCorpName(opt.CorporationName); err != nil {
		return
	}

	if cmd.Rep.Name, err = dp.NewName(opt.AdminName); err != nil {
		return
	}

	if cmd.Rep.EmailAddr, err = dp.NewEmailAddr(opt.AdminEmail); err != nil {
		return
	}

	if !adapter.isValidaCorpEmailDomain(cmd.Rep.EmailAddr.Domain()) {
		err = errors.New("invalid email domain")

		return
	}

	cmd.AllSingingInfo, err = getAllSigningInfo(
		opt.Info, claFields, dp.CLATypeCorp, cmd.Link.Language,
	)
	if err != nil {
		return
	}

	cmd.VerificationCode = opt.VerificationCode

	return
}

// Remove
func (adapter *corpSigningAdatper) Remove(userId, csId string) models.IModelError {
	if err := adapter.s.Remove(userId, csId); err != nil {
		return toModelError(err)
	}

	return nil
}

// Get
func (adapter *corpSigningAdatper) Get(userId, csId string, email dp.EmailAddr) (
	string, models.CorporationSigning, models.IModelError,
) {
	linkId, item, err := adapter.s.Get(userId, csId, email)
	if err != nil {
		return linkId, models.CorporationSigning{}, toModelError(err)
	}

	return linkId, models.CorporationSigning{
		CorporationSigningBasicInfo: models.CorporationSigningBasicInfo{
			Date:            item.Date,
			AdminName:       item.RepName,
			AdminEmail:      item.RepEmail,
			CLAId:           item.CLAId,
			CLALanguage:     item.Language,
			CorporationName: item.CorpName,
		},
		Info: item.AllInfo,
	}, nil
}

// List
func (adapter *corpSigningAdatper) List(userId, linkId string) (
	[]models.CorporationSigningSummary, models.IModelError,
) {
	v, err := adapter.s.List(userId, linkId)
	if err != nil {
		return nil, toModelError(err)
	}

	r := make([]models.CorporationSigningSummary, len(v))
	for i := range v {
		item := &v[i]

		r[i] = models.CorporationSigningSummary{
			CorporationSigningBasicInfo: models.CorporationSigningBasicInfo{
				Date:            item.Date,
				AdminName:       item.RepName,
				AdminEmail:      item.RepEmail,
				CLALanguage:     item.Language,
				CorporationName: item.CorpName,
			},
			Id:              item.Id,
			Version:         item.Version,
			AdminAdded:      item.HasAdminAdded,
			PDFUploaded:     item.HasPDFUploaded,
			AdminAddedDate:  item.AdminAddedDate,
			ApprovalStatus:  item.ApprovalStatus,
			RejectionReason: item.RejectionReason,
		}
	}

	return r, nil
}

func (adapter *corpSigningAdatper) ListPage(userId, linkId string, page, pageSize int, adminAdded bool, searchQuery string) (
	models.CorporationSigningPageSummary, models.IModelError,
) {
	var pageData models.CorporationSigningPageSummary
	pageData.Total = 0
	if page <= 0 || pageSize <= 0 {
		return pageData, toModelError(errors.New("invalid param"))
	}
	v, err := adapter.s.ListPage(userId, linkId, page, pageSize, adminAdded, searchQuery)
	if err != nil {
		return pageData, toModelError(err)
	}

	r := make([]models.CorporationSigningSummary, len(v.Data))
	for i := range v.Data {
		item := &v.Data[i]

		r[i] = models.CorporationSigningSummary{
			CorporationSigningBasicInfo: models.CorporationSigningBasicInfo{
				Date:            item.Date,
				AdminName:       item.RepName,
				AdminEmail:      item.RepEmail,
				CLALanguage:     item.Language,
				CorporationName: item.CorpName,
			},
			Id:              item.Id,
			Version:         item.Version,
			AdminAdded:      item.HasAdminAdded,
			PDFUploaded:     item.HasPDFUploaded,
			AdminAddedDate:  item.AdminAddedDate,
			ApprovalStatus:  item.ApprovalStatus,
			RejectionReason: item.RejectionReason,
		}
	}
	pageData.Total = v.Total
	pageData.Data = r
	return pageData, nil
}

// FindCorpSigningId
func (adapter *corpSigningAdatper) FindCorpSummary(linkId string, email string) (
	interface{}, models.IModelError,
) {
	cmd := app.CmdToFindCorpSummary{
		LinkId: linkId,
	}

	var err error
	if cmd.EmailAddr, err = dp.NewEmailAddr(email); err != nil {
		return false, errBadRequestParameter(err)
	}

	v, err := adapter.s.FindCorpSummary(&cmd)
	if err != nil {
		return nil, toModelError(err)
	}

	return v, nil
}

func (adapter *corpSigningAdatper) FindDiffCLAFile(signingId string) (string, models.IModelError) {
	file, err := adapter.s.FindDiffCLAFile(signingId)
	if err != nil {
		return "", toModelError(err)
	}

	return file, nil
}

func (adapter *corpSigningAdatper) Agree(signingId string) models.IModelError {
	if err := adapter.s.AgreeWithLatestCLA(signingId); err != nil {
		return toModelError(err)
	}

	return nil
}

func (adapter *corpSigningAdatper) GetAutoApproval(csId string) (bool, models.IModelError) {
	enabled, err := adapter.s.GetAutoApproval(csId)
	if err != nil {
		return false, toModelError(err)
	}

	return enabled, nil
}

func (adapter *corpSigningAdatper) UpdateAutoApproval(csId string, enabled bool) models.IModelError {
	if err := adapter.s.UpdateAutoApproval(csId, enabled); err != nil {
		return toModelError(err)
	}

	return nil
}

func (adapter *corpSigningAdatper) UpdateApprovalStatus(userId, csId string, version int, status, reason string) models.IModelError {
	if err := adapter.s.UpdateApprovalStatus(userId, csId, version, status, reason); err != nil {
		return toModelError(err)
	}

	return nil
}

// FindProgressByEmail validates the email at the adapter boundary and
// delegates to the app service. An invalid email yields
// errBadRequestParameter (HTTP 400), matching the convention used by other
// adapter methods that accept user-provided params. Any service error is
// surfaced via toModelError so that database/internal errors map to
// ErrSystemError (HTTP 500) and are masked by the response layer, avoiding
// leakage of internal details to the anonymous caller.
func (adapter *corpSigningAdatper) FindProgressByEmail(linkId, email, code string) (interface{}, models.IModelError) {
	if _, err := dp.NewEmailAddr(email); err != nil {
		return nil, errBadRequestParameter(err)
	}

	v, err := adapter.s.FindProgressByEmail(linkId, email, code)
	if err != nil {
		return nil, toModelError(err)
	}

	return v, nil
}

// SendProgressQueryCode generates a one-time verification code so the
// applicant can query their own progress; the caller emails the code.
func (adapter *corpSigningAdatper) SendProgressQueryCode(linkId, email string) (string, models.IModelError) {
	if _, err := dp.NewEmailAddr(email); err != nil {
		return "", errBadRequestParameter(err)
	}

	code, err := adapter.s.SendProgressQueryCode(linkId, email)
	if err != nil {
		return "", toModelError(err)
	}

	return code, nil
}

func getAllSigningInfo(
	input models.TypeSigningInfo, fields []models.CLAField, t dp.CLAType, l dp.Language,
) (domain.AllSingingInfo, error) {
	m := map[string]*dp.CLAField{}
	whitelist := dp.GetCLAFileds(t, l)
	for i := range whitelist {
		item := &whitelist[i]
		m[item.Type] = item
	}

	r := domain.AllSingingInfo{}
	for i := range fields {
		field := &fields[i]

		if v, ok := input[field.ID]; !ok {
			if field.Required {
				return nil, errors.New("missing field value")
			}
		} else {
			if !m[field.Type].IsValidValue(v) {
				return nil, errors.New("invalid field value")
			}

			r[field.ID] = v
		}
	}

	return r, nil
}

func (adapter *corpSigningAdatper) UpdateRepresentative(userId, linkID, signingID string, opt *models.RepresentativeUpdateOption) models.IModelError {
	if opt.RepName == "" || opt.RepEmail == "" {
		return toModelError(errors.New("representative name and email are required"))
	}

	if _, err := dp.NewEmailAddr(opt.RepEmail); err != nil {
		return toModelError(err)
	}

	err := adapter.s.UpdateRepresentative(userId, linkID, signingID, opt.RepName, opt.RepEmail)
	if err != nil {
		return toModelError(err)
	}
	return nil
}

func (adapter *corpSigningAdatper) FindPendingAgreements(userId, linkId string) ([]models.CorporationSigningPendingItem, models.IModelError) {
	v, err := adapter.s.FindPendingAgreements(userId, linkId)
	if err != nil {
		return nil, toModelError(err)
	}

	r := make([]models.CorporationSigningPendingItem, len(v))
	for i := range v {
		item := &v[i]
		r[i] = models.CorporationSigningPendingItem{
			SigningId:         item.Id,
			CorpName:          item.CorpName,
			AdminEmail:        item.AdminEmail,
			SignedCLAVersion:  item.SignedCLAId,
			PendingCLAVersion: item.PendingCLAId,
			NotifyCount:       item.NotifyCount,
			LastNotifyTime:    item.LastNotifyTime,
		}
	}

	return r, nil
}
