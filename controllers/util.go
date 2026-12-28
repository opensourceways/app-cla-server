package controllers

import (
	"encoding/json"
	"fmt"

	"github.com/opensourceways/obs-sdk/go/log"

	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/emailservice"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/emailtmpl"
	"github.com/opensourceways/app-cla-server/worker"
)

const (
	headerToken                = "Token"
	headerPasswordRetrievalKey = "Password-Retrieval-Key"

	routerParamLinkID              = ":link_id"
	routerParamEmail               = ":email"
	headerCLAConfirmToken          = "CLA-Confirm-Token"
	apiAccessController            = "access_controller"
	fileNameOfUploadingOrgSignatue = "org_signature_file"
)

func sendEmailToIndividual(to string, orgInfo *models.OrgInfo, builder emailservice.IEmailMessageBulder) {
	sendEmail([]string{to}, orgInfo, builder)
}

func sendEmail(to []string, orgInfo *models.OrgInfo, builder emailservice.IEmailMessageBulder) {
	msg, err := builder.GenEmailMsg()
	if err != nil {
		log.Error("failed to generate email msg", "error", err)

		return
	}
	msg.From = orgInfo.OrgEmail
	msg.To = to

	worker.GetEmailWorker().SendSimpleMessage(orgInfo.OrgEmailPlatform, &msg)
}

// corpSigningLangOf returns the signing language of the corp signing, so
// that emails follow the language the corporation signed in. On failure it
// returns "", which NormalizeLang maps to English.
func corpSigningLangOf(pl *acForCorpManagerPayload, signingId string) string {
	_, cs, merr := models.GetCorpSigning(pl.UserId, signingId, dp.CreateEmailAddr(pl.Email))
	if merr != nil {
		log.Error("failed to get corp signing for lang", "error", merr)
		return ""
	}

	return cs.CLALanguage
}

func notifyCorpAdmin(linkId string, orgInfo *models.OrgInfo, info *models.CorporationManagerCreateOption, lang string) {
	notifyCorpManagerWhenAdding(linkId, orgInfo, []models.CorporationManagerCreateOption{*info}, lang)
}

func notifyCorpManagerWhenAdding(linkId string, orgInfo *models.OrgInfo, info []models.CorporationManagerCreateOption, lang string) {
	admin := info[0].Role == models.RoleAdmin

	for i := range info {
		item := &info[i]
		d := emailtmpl.AddingCorpManager{
			Lang:             lang,
			Admin:            admin,
			ID:               item.ID,
			User:             item.Name,
			Email:            item.Email,
			Password:         item.Password,
			Org:              orgInfo.OrgAlias,
			ProjectURL:       orgInfo.ProjectURL,
			URLOfCLAPlatform: config.signingURL(linkId),
		}

		sendEmailToIndividual(item.Email, orgInfo, &d)

		// clear password
		for i := range item.Password {
			item.Password[i] = 0
		}
	}
}

func fetchInputPayloadData(input []byte, info interface{}) *failedApiResult {
	if err := json.Unmarshal(input, info); err != nil {
		return newFailedApiResult(
			400, errParsingApiBody, fmt.Errorf("invalid input payload: %s", err.Error()),
		)
	}
	return nil
}
