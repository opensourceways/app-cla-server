package controllers

import (
	"fmt"
	"strings"

	"github.com/opensourceways/obs-sdk/go/log"

	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/emailtmpl"
	"github.com/opensourceways/app-cla-server/util"
	"github.com/opensourceways/app-cla-server/worker"
)

type CorporationSigningController struct {
	baseController
}

func (ctl *CorporationSigningController) Prepare() {
	if ctl.shouldSkipPermission() {
		ctl.apiPrepare("")
		return
	}

	ctl.prepareWithPermission()
}

func (ctl *CorporationSigningController) shouldSkipPermission() bool {
	v := ctl.routerPattern()
	return ctl.isPostRequest() ||
		strings.HasSuffix(v, ":link_id/corps/:email") ||
		strings.HasSuffix(v, "progress/:link_id/:email")
}

func (ctl *CorporationSigningController) prepareWithPermission() {
	v := ctl.routerPattern()

	if strings.HasSuffix(v, "/cla/diff") || strings.HasSuffix(v, "/cla/agree") {
		ctl.apiPrepare(PermissionCorpAdmin)
		return
	}

	if strings.HasSuffix(v, "/auto-approval") {
		ctl.prepareAutoApproval()
		return
	}

	ctl.apiPrepare(PermissionOwnerOfOrg)
}

func (ctl *CorporationSigningController) prepareAutoApproval() {
	if ctl.isGetRequest() {
		ctl.apiPrepareWithAC(
			&accessController{Payload: &acForCorpManagerPayload{}},
			[]string{PermissionCorpAdmin, PermissionEmployeeManager},
		)
		return
	}

	ctl.apiPrepare(PermissionCorpAdmin)
}

// @Title SendVerificationCode
// @Description send verification code when signing
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string                               true  "link id"
// @Param  body     body  controllers.verificationCodeRequest  true  "body for verification code"
// @Success 201 {object} controllers.respData
// @router /:link_id/code [post]
func (ctl *CorporationSigningController) SendVerificationCode() {
	linkId := ctl.GetString(routerParamLinkID)

	ctl.sendVerificationCodeWhenSigning(
		linkId,
		func(email string) (string, models.IModelError) {
			return models.VCOfCorpSigning(linkId, email)
		},
	)
}

// @Title Sign
// @Description sign corporation cla
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string                                 true  "link id"
// @Param  body     body  models.CorporationSigningCreateOption  true  "body for signing corporation cla"
// @Success 201 {object} controllers.respData
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 error_parsing_api_body:     parse input paraemter failed
// @Failure 402 expired_verification_code:  the verification code is expired
// @Failure 403 wrong_verification_code:    the verification code is wrong
// @Failure 404 not_an_email:               the email inputed is wrong
// @Failure 405 no_link:                    the link id is not exists
// @Failure 406 unmatched_cla:              the cla hash is not equal to the one of backend server
// @Failure 407 resigned:                   the signer has signed the cla
// @Failure 500 system_error:               system error
// @router /:link_id/ [post]
func (ctl *CorporationSigningController) Sign() {
	action := "sign corp CLA"
	linkID := ctl.GetString(routerParamLinkID)

	var info models.CorporationSigningCreateOption
	if fr := ctl.fetchInputPayload(&info); fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	orgInfo, claInfo, merr := models.GetLinkCLA(linkID, info.CLAId)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	if err := models.SignCropCLA(linkID, &info, claInfo.Fields); err != nil {
		if err.IsErrorOf(models.ErrNoLinkOrResigned) {
			ctl.sendFailedResponse(400, errResigned, err, action)
		} else if err.IsErrorOf(models.ErrCorpSigningAlreadyApproved) {
			ctl.sendFailedResponse(409, errCorpSigningAlreadyApproved, err, action)
		} else {
			ctl.sendModelErrorAsResp(err, action)
		}

		return
	}

	v := info.ToCorporationSigning()

	worker.GetEmailWorker().GenCLAPDFForCorporationAndSendIt(
		linkID, &orgInfo, &claInfo, &v,
	)

	ctl.sendSuccessResp(action, "successfully")
}

// @Title SignWithPDF
// @Description sign corporation cla with an uploaded PDF file, skipping the email round-trip
// @Tags CorpSigning
// @Accept multipart/form-data
// @Param  link_id  path  string                                 true  "link id"
// @Param  data     formData  string                              true  "JSON string of CorporationSigningCreateOption"
// @Param  pdf      formData  file                                true  "CLA agreement PDF file"
// @Success 201 {object} controllers.respData
// @Failure 400 error_parsing_api_body:     parse input paraemter failed
// @Failure 400 error_reading_file:         pdf file is missing or read failed
// @Failure 400 wrong_file_type:            uploaded file is not a pdf
// @Failure 400 too_big_pdf:                pdf file exceeds size limit
// @Failure 402 expired_verification_code:  the verification code is expired
// @Failure 403 wrong_verification_code:    the verification code is wrong
// @Failure 404 not_an_email:               the email inputed is wrong
// @Failure 405 no_link:                    the link id is not exists
// @Failure 406 unmatched_cla:              the cla hash is not equal to the one of backend server
// @Failure 407 resigned:                   the signer has signed the cla
// @Failure 409 corp_signing_already_approved: the corp signing has been approved
// @Failure 500 system_error:               system error
// @router /pdf/:link_id [post]
func (ctl *CorporationSigningController) SignWithPDF() {
	action := "sign corp CLA with pdf"
	linkID := ctl.GetString(routerParamLinkID)

	var info models.CorporationSigningCreateOption
	if fr := ctl.fetchInputPayloadFromFormData(&info); fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	pdf, fr := ctl.readInputFile(
		fileNameOfUploading, config.MaxSizeOfCorpCLAPDF, corpCLAFileType,
	)
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	_, claInfo, merr := models.GetLinkCLA(linkID, info.CLAId)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	if err := models.SignCropCLAWithPDF(linkID, &info, claInfo.Fields, pdf); err != nil {
		if err.IsErrorOf(models.ErrNoLinkOrResigned) {
			ctl.sendFailedResponse(400, errResigned, err, action)
		} else if err.IsErrorOf(models.ErrCorpSigningAlreadyApproved) {
			ctl.sendFailedResponse(409, errCorpSigningAlreadyApproved, err, action)
		} else {
			ctl.sendModelErrorAsResp(err, action)
		}

		return
	}

	ctl.addOperationLog("", "corp signing submitted with pdf", 201)

	ctl.sendSuccessResp(action, "successfully")
}

// @Title Delete
// @Description delete corp signing
// @Tags CorpSigning
// @Accept json
// @Param  link_id     path  string  true  "link id"
// @Param  signing_id  path  string  true  "corp signing id"
// @Success 204 {object} controllers.respData
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 405 not_yours_org:              the link doesn't belong to your community
// @Failure 406 unknown_link:               unkown link id
// @Failure 407 no_link:                    the link id is not exists
// @Failure 500 system_error:               system error
// @router /:link_id/:signing_id [delete]
func (ctl *CorporationSigningController) Delete() {
	csId := ctl.GetString(":signing_id")
	action := "community manager deletes corp signing: " + csId

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	if err := models.RemoveCorpSigning(pl.UserId, csId); err != nil {
		ctl.sendModelErrorAsResp(err, action)
	} else {
		ctl.sendSuccessResp(action, "successfully")
	}
}

// @Title ResendCorpSigningEmail
// @Description resend corp signing email
// @Tags CorpSigning
// @Accept json
// @Param  link_id     path  string  true  "link id"
// @Param  signing_id  path  string  true  "corp email"
// @Success 202 {object} controllers.respData
// @router /:link_id/:signing_id [put]
func (ctl *CorporationSigningController) ResendCorpSigningEmail() {
	csId := ctl.GetString(":signing_id")
	action := "community manager resends corp signing email, signing id: " + csId

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	linkId, signingInfo, merr := models.GetCorpSigning(pl.UserId, csId, dp.CreateEmailAddr(pl.Email))
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	orgInfo, claInfo, merr := models.GetLinkCLA(linkId, signingInfo.CLAId)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	worker.GetEmailWorker().GenCLAPDFForCorporationAndSendIt(
		linkId, &orgInfo, &claInfo, &signingInfo,
	)

	ctl.sendSuccessResp(action, "successfully")
}

// @Title GetAll
// @Description get all the corporations
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string  true  "link id"
// @Success 200 {object} models.CorporationSigningSummary
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 405 unknown_link:               unkown link id
// @Failure 406 not_yours_org:              the link doesn't belong to your community
// @Failure 500 system_error:               system error
// @router /:link_id [get]
func (ctl *CorporationSigningController) GetAll() {
	action := "community manager lists corp signings"
	linkID := ctl.GetString(routerParamLinkID)

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	if r, merr := models.ListCorpSigning(pl.UserId, linkID); merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
	} else {
		ctl.sendSuccessResp(action, r)
	}
}

// @Title GetPage
// @Description get all the corporations by page with search support
// @Tags CorpSigning
// @Accept json
// @Param  link_id    path  string  true  "link id"
// @Param  page       query  int     false  "page number" default(1)
// @Param  page_size  query  int     false  "page size" default(10)
// @Param  admin_added query  bool    false  "filter by admin added" default(false)
// @Param  search     query  string  false  "search query (email or corp name)"
// @Success 200 {object} models.CorporationSigningPageSummary
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 405 unknown_link:               unkown link id
// @Failure 406 not_yours_org:              the link doesn't belong to your community
// @Failure 500 system_error:               system error
// @router /page/:link_id [get]
func (ctl *CorporationSigningController) GetPage() {
	action := "community manager lists page corp signings"
	linkID := ctl.GetString(routerParamLinkID)
	page, pageErr := ctl.GetInt("page", 1)
	if pageErr != nil {
		ctl.sendModelErrorAsResp(models.NewModelError(models.ErrSystemError, pageErr), action)
		return
	}
	pageSize, sizeErr := ctl.GetInt("page_size", 10)
	if sizeErr != nil {
		ctl.sendModelErrorAsResp(models.NewModelError(models.ErrSystemError, sizeErr), action)
		return
	}
	adminAdded, sizeErr := ctl.GetBool("admin_added", false)
	searchQuery := ctl.GetString("search") // 新增搜索参数

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	if r, merr := models.ListPageCorpSigning(pl.UserId, linkID, page, pageSize, adminAdded, searchQuery); merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
	} else {
		ctl.sendSuccessResp(action, r)
	}
}

// @Title ExportCSV
// @Description export corp signing list as csv
// @Tags CorpSigning
// @Accept json
// @Param  link_id      path  string  true  "link id"
// @Param  admin_added  query bool    false  "filter by admin added" default(false)
// @Success 200 file
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 405 unknown_link:               unkown link id
// @Failure 406 not_yours_org:              the link doesn't belong to your community
// @Failure 500 system_error:               system error
// @router /export/:link_id [get]
func (ctl *CorporationSigningController) ExportCSV() {
	action := "community manager exports corp signings as csv"
	linkID := ctl.GetString(routerParamLinkID)
	adminAdded, _ := ctl.GetBool("admin_added", false)

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	data, merr := models.ExportCorpSigningCSV(pl.UserId, linkID, adminAdded)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	var filename string
	if adminAdded {
		filename = "corp_signings_completed.csv"
	} else {
		filename = "corp_signings_pending.csv"
	}

	ctl.Ctx.Output.Header("Content-Type", "text/csv; charset=utf-8")
	ctl.Ctx.Output.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	ctl.Ctx.Output.Body(data)
}

// @Title ListDeleted
// @Description get all the corporations which have been deleted
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string  true  "link id"
// @Success 200 {object} models.CorporationSigningBasicInfo
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 405 unknown_link:               unkown link id
// @Failure 406 not_yours_org:              the link doesn't belong to your community
// @Failure 500 system_error:               system error
// @router /deleted/:link_id [get]
func (ctl *CorporationSigningController) ListDeleted() {
	ctl.sendSuccessResp("", nil)
}

// @Title GetCorpInfo
// @Description get all the corporations by email
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string  true  "link id"
// @Param  email    path  string  true  "email"
// @Success 200 {object} app.CorpSummaryDTO
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 unknown_link:               unkown link id
// @Failure 500 system_error:               system error
// @router /:link_id/corps/:email [get]
func (ctl *CorporationSigningController) GetCorpInfo() {
	action := "get corporation info"

	r, merr := models.FindCorpSummary(
		ctl.GetString(routerParamLinkID), ctl.GetString(routerParamEmail),
	)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
	} else {
		ctl.sendSuccessResp(action, r)
	}
}

// @Title GetProgress
// @Description query the approval progress of corp signing applications and the employee signing state by email in the given community (no auth required)
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string  true  "link id"
// @Param  email    path  string  true  "applicant email"
// @Param  code     query string  true  "one-time verification code"
// @Success 200 {object} controllers.respData
// @Failure 400 error_parsing_api_body:     the email is invalid or the code is missing
// @Failure 400 too_many_request:           IP triggered rate limiting
// @Failure 400 missing_url_path_parameter: missing path parameter
// @Failure 500 system_error:               system error
// @router /progress/:link_id/:email [get]
func (ctl *CorporationSigningController) GetProgress() {
	action := "query corp signing progress"

	if fr := ctl.checkProgressRateLimit(); fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	linkId := ctl.GetString(routerParamLinkID)
	email := ctl.GetString(routerParamEmail)

	log.InfoContext(ctl.Ctx.Request.Context(), "api access",
		"action", action, "email", util.MaskEmail(email))

	if _, err := dp.NewEmailAddr(email); err != nil {
		ctl.sendFailedResultAsResp(newFailedApiResult(400, errParsingApiBody, err), action)
		return
	}

	// a one-time verification code proves the caller controls the queried
	// mailbox, keeping the endpoint anonymous without opening it to anyone
	code := ctl.GetString("code")
	if code == "" {
		ctl.sendFailedResultAsResp(newFailedApiResult(
			400, errParsingApiBody,
			fmt.Errorf("missing required query parameter: code"),
		), action)
		return
	}

	r, merr := models.FindCorpSigningProgress(linkId, email, code)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
	} else {
		ctl.sendSuccessResp(action, r)
	}
}

// @Title SendProgressCode
// @Description send a one-time verification code to an email before querying its corp signing progress in the given community
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string  true  "link id"
// @Param  email    path  string  true  "applicant email"
// @Param  language query string  false "language of the code email (zh/en)"
// @Success 201 {object} controllers.respData
// @Failure 400 too_many_request:          IP triggered rate limiting
// @Failure 400 error_parsing_api_body:    invalid email
// @Failure 500 system_error:              system error
// @router /progress-code/:link_id/:email [post]
func (ctl *CorporationSigningController) SendProgressCode() {
	action := "send verification code for progress query"

	if fr := ctl.checkVCRateLimit(); fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	linkId := ctl.GetString(routerParamLinkID)
	email := ctl.GetString(routerParamEmail)

	log.InfoContext(ctl.Ctx.Request.Context(), "api access",
		"action", action, "email", util.MaskEmail(email))

	if _, err := dp.NewEmailAddr(email); err != nil {
		ctl.sendFailedResultAsResp(newFailedApiResult(400, errParsingApiBody, err), action)
		return
	}

	orgInfo, merr := models.GetLink(linkId)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	code, merr := models.VCOfProgressQuery(linkId, email)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	ctl.sendSuccessResp(action, "successfully")

	sendEmailToIndividual(
		email, &orgInfo,
		&emailtmpl.ProgressQueryCode{
			Lang:       ctl.GetString("language"),
			Email:      email,
			Org:        orgInfo.OrgAlias,
			ProjectURL: orgInfo.ProjectURL,
			Code:       code,
		},
	)
}

// @Title DownloadDiffPDF
// @Description get diff pdf
// @Tags CorpSigning
// @Accept json
// @Success 200
// @router /cla/diff [get]
func (ctl *CorporationSigningController) DownloadDiffPDF() {
	action := "corp admin download diff pdf"
	sendResp := ctl.newFuncForSendingFailedResp(action)

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		sendResp(fr)
		return
	}

	file, err := models.FindDiffCLAFileOfCorp(pl.SigningId)
	if err != nil {
		ctl.sendModelErrorAsResp(err, action)

		return
	}

	ctl.downloadFile(file)
}

// @Title Agree
// @Description agree with latest cla
// @Tags CorpSigning
// @Accept json
// @Success 200
// @router /cla/agree [put]
func (ctl *CorporationSigningController) Agree() {
	action := "agree with latest cla"
	sendResp := ctl.newFuncForSendingFailedResp(action)

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		sendResp(fr)
		return
	}

	if err := models.AgreeCorpCLA(pl.SigningId); err != nil {
		ctl.sendModelErrorAsResp(err, action)
	} else {
		ctl.sendSuccessResp(action, "successfully")
	}
}

// @Title UpdateRepresentative
// @Description update corporation representative info by community manager
// @Tags CorpSigning
// @Accept json
// @Param  link_id    path  string  true  "link id"
// @Param  signing_id path  string  true  "signing id"
// @Param  body       body   models.RepresentativeUpdateOption true  "representative info"
// @Success 200 {object} controllers.respData
// @router /{link_id}/{signing_id}/representative [put]
func (ctl *CorporationSigningController) UpdateRepresentative() {
	action := "update corporation representative"
	linkID := ctl.GetString(routerParamLinkID)
	signingID := ctl.GetString(":signing_id")

	var opt models.RepresentativeUpdateOption
	if fr := ctl.fetchInputPayload(&opt); fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	if merr := models.UpdateCorpRepresentative(pl.UserId, linkID, signingID, &opt); merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
	} else {
		ctl.sendSuccessResp(action, "representative updated successfully")
	}
}

// @Title GetPendingAgreements
// @Description list corp signings with pending CLA agreements
// @Tags CorpSigning
// @Accept json
// @Param  link_id  path  string  true  "link id"
// @Success 200 {object} models.CorporationSigningPendingItem
// @Failure 400 missing_url_path_parameter: missing url path parameter
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 405 not_yours_org:              the link doesn't belong to your community
// @Failure 500 system_error:               system error
// @router /pending/:link_id [get]
func (ctl *CorporationSigningController) GetPendingAgreements() {
	action := "community manager lists pending CLA agreements"
	linkID := ctl.GetString(routerParamLinkID)

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	if r, merr := models.FindPendingAgreements(pl.UserId, linkID); merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
	} else {
		ctl.sendSuccessResp(action, r)
	}
}

// @Title GetAutoApproval
// @Description get the auto-approval preference of corp signing
// @Tags CorpSigning
// @Accept json
// @Success 200 {object} models.CorpAutoApprovalOption
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 500 system_error:               system error
// @router /auto-approval [get]
func (ctl *CorporationSigningController) GetAutoApproval() {
	action := "corp admin gets auto-approval preference"

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	enabled, merr := models.GetCorpAutoApproval(pl.SigningId)
	if merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	ctl.sendSuccessResp(action, models.CorpAutoApprovalOption{Enabled: enabled})
}

// @Title UpdateAutoApproval
// @Description set the auto-approval preference of corp signing
// @Tags CorpSigning
// @Accept json
// @Param  body  body  models.CorpAutoApprovalOption  true  "auto-approval preference"
// @Success 200 {object} controllers.respData
// @Failure 400 error_parsing_api_body:     parse input parameter failed
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 500 system_error:               system error
// @router /auto-approval [put]
func (ctl *CorporationSigningController) UpdateAutoApproval() {
	action := "corp admin updates auto-approval preference"

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	enabled, fr := parseCorpAutoApprovalOption(ctl.Ctx.Input.RequestBody)
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	if merr := models.UpdateCorpAutoApproval(pl.SigningId, enabled); merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	direction := "close"
	if enabled {
		direction = "open"
	}

	ctl.sendAutoApprovalEmail(pl.LinkID, pl.SigningId, enabled, pl)

	ctl.addOperationLog(pl.UserId, "corp admin "+direction+" auto-approval", 200)

	ctl.sendSuccessResp(action, "successfully")
}

// @Title UpdateApprovalStatus
// @Description approve or reject a corp signing; approving also creates the corp admin and notifies it by email
// @Tags CorpSigning
// @Accept json
// @Param  link_id     path  string                          true  "link id"
// @Param  signing_id  path  string                          true  "corp signing id"
// @Param  body        body  models.CorpApprovalOption       true  "approval status"
// @Success 200 {object} controllers.respData
// @Failure 400 error_parsing_api_body:     parse input parameter failed
// @Failure 401 missing_token:              token is missing
// @Failure 402 unknown_token:              token is unknown
// @Failure 403 expired_token:              token is expired
// @Failure 404 unauthorized_token:         the permission of token is unmatched
// @Failure 500 system_error:               system error
// @router /:link_id/:signing_id/approval [put]
func (ctl *CorporationSigningController) UpdateApprovalStatus() {
	action := "community manager updates corp signing approval status"
	signingID := ctl.GetString(":signing_id")

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	status, reason, version, fr := parseCorpApprovalOption(ctl.Ctx.Input.RequestBody)
	if fr != nil {
		ctl.sendFailedResultAsResp(fr, action)
		return
	}

	auditLog := "community manager set corp signing approval to " + status + ", signing id: " + signingID
	if reason != "" {
		auditLog += ", reason: " + reason
	}

	if status == models.CorpApprovalStatusApproved {
		if ctl.createCorpAdminAndNotify(pl.UserId, signingID, version, action, corpSigningLangOf(pl, signingID)) {
			ctl.addOperationLog(pl.UserId, auditLog, 200)
		}
		return
	}

	opt := models.CorpApprovalOption{Status: status, Reason: reason}
	if version >= 0 {
		opt.Version = &version
	}
	if merr := models.UpdateCorpApprovalStatus(pl.UserId, signingID, &opt); merr != nil {
		ctl.sendModelErrorAsResp(merr, action)
		return
	}

	ctl.addOperationLog(pl.UserId, auditLog, 200)

	ctl.sendSuccessResp(action, "successfully")
}

func (ctl *CorporationSigningController) sendAutoApprovalEmail(linkId, signingId string, enabled bool, pl *acForCorpManagerPayload) {
	orgInfo, merr := models.GetLink(linkId)
	if merr != nil {
		log.ErrorContext(ctl.Ctx.Request.Context(), "failed to get org info for auto-approval email", "error", merr)
		return
	}

	managers, merr := models.ListEmployeeManagers(signingId)
	if merr != nil {
		log.ErrorContext(ctl.Ctx.Request.Context(), "failed to list employee managers for auto-approval email", "error", merr)
		return
	}

	to := make([]string, 0, len(managers))
	for _, item := range managers {
		to = append(to, item.Email)
	}

	lang := corpSigningLangOf(pl, signingId)

	if enabled {
		msg := emailtmpl.AutoApprovalEnabled{
			Lang:             lang,
			Org:              orgInfo.OrgAlias,
			ProjectURL:       orgInfo.ProjectURL,
			URLOfCLAPlatform: config.signingURL(linkId),
		}
		sendEmail(to, &orgInfo, &msg)
	} else {
		msg := emailtmpl.AutoApprovalDisabled{
			Lang:             lang,
			Org:              orgInfo.OrgAlias,
			ProjectURL:       orgInfo.ProjectURL,
			URLOfCLAPlatform: config.signingURL(linkId),
		}
		sendEmail(to, &orgInfo, &msg)
	}
}

// parseCorpAutoApprovalOption parses and validates the PUT body of the
// auto-approval preference. The "enabled" field is required and must be a
// boolean; a missing field or a non-bool value yields error_parsing_api_body
// (HTTP 400), consistent with the non-bool unmarshal failure path.
func parseCorpAutoApprovalOption(body []byte) (bool, *failedApiResult) {
	var opt struct {
		Enabled *bool `json:"enabled"`
	}
	if fr := fetchInputPayloadData(body, &opt); fr != nil {
		return false, fr
	}
	if opt.Enabled == nil {
		return false, newFailedApiResult(
			400, errParsingApiBody,
			fmt.Errorf("missing required field: enabled"),
		)
	}
	return *opt.Enabled, nil
}

func parseCorpApprovalOption(body []byte) (string, string, int, *failedApiResult) {
	var opt struct {
		Status  *string `json:"status"`
		Reason  *string `json:"reason"`
		Version *int    `json:"version"`
	}
	if fr := fetchInputPayloadData(body, &opt); fr != nil {
		return "", "", -1, fr
	}
	if opt.Status == nil || *opt.Status == "" {
		return "", "", -1, newFailedApiResult(
			400, errParsingApiBody,
			fmt.Errorf("missing required field: status"),
		)
	}

	if *opt.Status == models.CorpApprovalStatusRejected &&
		(opt.Reason == nil || *opt.Reason == "") {
		return "", "", -1, newFailedApiResult(
			400, errParsingApiBody,
			fmt.Errorf("missing required field: reason"),
		)
	}

	reason := ""
	if opt.Reason != nil {
		reason = *opt.Reason
	}

	version := -1
	if opt.Version != nil {
		version = *opt.Version
	}

	return *opt.Status, reason, version, nil
}
