package adapter

import (
	"errors"

	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/app"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
)

func NewIndividualSigningAdapter(s app.IndividualSigningService) *individualSigningAdatper {
	return &individualSigningAdatper{s}
}

type individualSigningAdatper struct {
	s app.IndividualSigningService
}

func (adapter *individualSigningAdatper) Verify(linkId, email string) (string, models.IModelError) {
	return createCodeForSigning(linkId, email, adapter.s.Verify)
}

// Sign
func (adapter *individualSigningAdatper) Sign(
	linkId string, opt *models.IndividualSigning, claFields []models.CLAField,
) models.IModelError {
	cmd, err := adapter.cmdToSignIndividualCLA(linkId, opt, claFields)
	if err != nil {
		return errBadRequestParameter(err)
	}

	if err = adapter.s.Sign(&cmd); err != nil {
		return toModelError(err)
	}

	return nil
}

func (adapter *individualSigningAdatper) cmdToSignIndividualCLA(
	linkId string, opt *models.IndividualSigning, claFields []models.CLAField,
) (
	cmd app.CmdToSignIndividualCLA, err error,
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

	// Name 仅在签署(Sign)时需要，同意新版本(Agree)时不需要
	if claFields != nil {
		if cmd.Rep.Name, err = dp.NewName(opt.Name); err != nil {
			return
		}
	}

	if cmd.Rep.EmailAddr, err = dp.NewEmailAddr(opt.Email); err != nil {
		return
	}

	cmd.AllSingingInfo, err = getAllSigningInfo(
		opt.Info, claFields, dp.CLATypeIndividual, cmd.Link.Language,
	)
	if err != nil {
		return
	}

	cmd.VerificationCode = opt.VerificationCode

	return
}

func (adapter *individualSigningAdatper) Agree(linkId string, opt *models.IndividualSigning) models.IModelError {
	cmd, err := adapter.cmdToSignIndividualCLA(linkId, opt, nil)
	if err != nil {
		return errBadRequestParameter(err)
	}

	if err = adapter.s.AgreeNewCLA(&cmd); err != nil {
		return toModelError(err)
	}

	return nil
}

// CheckConfirmToken reports whether a one-time confirm token is still
// usable without consuming it, letting the frontend pick between the
// one-click UI and the verification-code fallback.
func (adapter *individualSigningAdatper) CheckConfirmToken(token string) models.IModelError {
	if err := adapter.s.CheckCLAConfirmToken(token); err != nil {
		return toModelError(err)
	}

	return nil
}

// ConfirmByToken confirms the individual CLA change with a one-time token
// from the notification email, without any verification code.
func (adapter *individualSigningAdatper) ConfirmByToken(token string) (models.CLAConfirmResult, models.IModelError) {
	v, err := adapter.s.ConfirmByToken(&app.CmdToConfirmCLAByToken{Token: token})
	if err != nil {
		return models.CLAConfirmResult{}, toModelError(err)
	}

	return models.CLAConfirmResult{
		Result:      v.Result,
		OrgAlias:    v.OrgAlias,
		EmailMasked: v.EmailMasked,
		LinkId:      v.LinkId,
		ClaId:       v.ClaId,
	}, nil
}

func (adapter *individualSigningAdatper) FindDiffCLAFile(linkId, email string) (string, models.IModelError) {
	cmd := app.CmdToFindSignedCLAInfo{
		LinkId: linkId,
	}

	var err error
	if cmd.EmailAddr, err = dp.NewEmailAddr(email); err != nil {
		return "", errBadRequestParameter(err)
	}

	file, err := adapter.s.FindDiffCLAFile(&cmd)
	if err != nil {
		return "", toModelError(err)
	}

	return file, nil
}

// Check
func (adapter *individualSigningAdatper) Check(linkId string, email string,
) (models.IndividualSigned, models.IModelError) {
	cmd := app.CmdToCheckSinging{
		LinkId: linkId,
	}

	var err error
	if cmd.EmailAddr, err = dp.NewEmailAddr(email); err != nil {
		return models.IndividualSigned{}, errBadRequestParameter(err)
	}

	v, err := adapter.s.Check(&cmd)
	if err != nil {
		return models.IndividualSigned{}, toModelError(err)
	}

	return models.IndividualSigned{
		Type:           v.Type,
		Signed:         v.Signed,
		VersionMatched: v.VersionMatched,
		Status:         v.Status,
	}, nil
}

func createCodeForSigning(
	index string, email string,
	f func(*app.CmdToCreateVerificationCode) (string, error),
) (
	string, models.IModelError,
) {

	e, err := dp.NewEmailAddr(email)
	if err != nil {
		return "", errBadRequestParameter(err)
	}

	code, err := f(&app.CmdToCreateVerificationCode{
		Id:        index,
		EmailAddr: e,
	})
	if err != nil {
		return "", toModelError(err)
	}

	return code, nil
}
