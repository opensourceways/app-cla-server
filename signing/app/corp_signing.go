package app

import (
	"errors"
	"fmt"
	"time"

	"github.com/opensourceways/obs-sdk/go/log"

	commonRepo "github.com/opensourceways/app-cla-server/common/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/claservice"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/emailservice"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/domain/userservice"
	"github.com/opensourceways/app-cla-server/signing/domain/vcservice"
	"github.com/opensourceways/app-cla-server/util"
)

func NewCorpSigningService(
	repo repository.CorpSigning,
	vc vcservice.VCService,
	interval time.Duration,
	linkRepo repository.Link,
	cla claservice.CLAService,
	userService userservice.UserService,
) *corpSigningService {
	return &corpSigningService{
		repo:        repo,
		vc:          verificationCodeService{vc},
		interval:    interval,
		linkRepo:    linkRepo,
		cla:         cla,
		userService: userService,
	}
}

type CorpSigningService interface {
	Verify(cmd *CmdToCreateVerificationCode) (string, error)
	Sign(cmd *CmdToSignCorpCLA) error
	SignWithPDF(cmd *CmdToSignCorpCLA, pdf []byte) error
	Remove(userId, csId string) error
	Get(userId, csId string, email dp.EmailAddr) (string, CorpSigningInfoDTO, error)
	List(userId, linkId string) ([]CorpSigningDTO, error)
	ListPage(userId, linkId string, page, pageSize int, adminAdded bool, searchQuery string) (CorpSigningPageDTO, error)
	FindCorpSummary(cmd *CmdToFindCorpSummary) ([]CorpSummaryDTO, error)
	FindDiffCLAFile(signingId string) (string, error)
	AgreeWithLatestCLA(signingId string) error
	UpdateRepresentative(userId, linkID, signingID, repName, repEmail string) error
	FindPendingAgreements(userId, linkId string) ([]CorpSigningPendingDTO, error)
	GetAutoApproval(signingId string) (bool, error)
	UpdateAutoApproval(signingId string, enabled bool) error
	UpdateApprovalStatus(userId, csId string, version int, status, reason string) error
	FindProgressByEmail(linkId, email, code string) (*CorpSigningProgressResult, error)
	SendProgressQueryCode(linkId, email string) (string, error)
}

type corpSigningService struct {
	vc          verificationCodeService
	cla         claservice.CLAService
	repo        repository.CorpSigning
	interval    time.Duration
	linkRepo    repository.Link
	userService userservice.UserService
}

func (s *corpSigningService) Verify(cmd *CmdToCreateVerificationCode) (string, error) {
	return s.vc.newCodeIfItCan((*cmdToCreateCodeForCorpSigning)(cmd), s.interval)
}

func (s *corpSigningService) Sign(cmd *CmdToSignCorpCLA) error {
	cmd1 := cmd.toCmd()
	if err := s.vc.validate(&cmd1, cmd.VerificationCode); err != nil {
		return err
	}

	existing, found, err := s.repo.FindByEmail(cmd.Link.Id, cmd.Rep.EmailAddr)
	if err != nil {
		return err
	}

	if !found {
		return s.createSigning(cmd)
	}

	// rejected applications may be resubmitted: the overwrite resets the
	// approval status to pending; only approved ones are final
	if existing.IsApproved() {
		return domain.NewDomainError(domain.ErrorCodeCorpSigningAlreadyApproved)
	}

	return s.overwriteExisting(&existing, cmd)
}

func (s *corpSigningService) SignWithPDF(cmd *CmdToSignCorpCLA, pdf []byte) error {
	cmd1 := cmd.toCmd()
	if err := s.vc.validate(&cmd1, cmd.VerificationCode); err != nil {
		return err
	}

	existing, found, err := s.repo.FindByEmail(cmd.Link.Id, cmd.Rep.EmailAddr)
	if err != nil {
		return err
	}

	if !found {
		return s.createSigningWithPDF(cmd, pdf)
	}

	if existing.IsApproved() {
		return domain.NewDomainError(domain.ErrorCodeCorpSigningAlreadyApproved)
	}

	return s.overwriteExistingWithPDF(&existing, cmd, pdf)
}

func (s *corpSigningService) createSigningWithPDF(cmd *CmdToSignCorpCLA, pdf []byte) error {
	v := cmd.toCorpSigning()
	if err := s.repo.AddWithPDF(&v, pdf); err != nil {
		if commonRepo.IsErrorDuplicateCreating(err) {
			return domain.NewDomainError(domain.ErrorCodeCorpSigningReSigning)
		}
		return err
	}

	s.notifySubmissionToCommunityAdmin(&v)

	return nil
}

func (s *corpSigningService) overwriteExistingWithPDF(existing *domain.CorpSigning, cmd *CmdToSignCorpCLA, pdf []byte) error {
	corpDomain := cmd.Rep.EmailAddr.Domain()
	conflict, err := s.repo.FindByNameAndDomain(
		cmd.Link.Id, cmd.CorpName.CorpName(), corpDomain, existing.Id,
	)
	if err != nil {
		return err
	}
	if conflict {
		return domain.NewDomainError(domain.ErrorCodeCorpSigningReSigning)
	}

	oldCorpName := existing.Corp.Name.CorpName()

	existing.OverwriteApplication(cmd.CorpName, cmd.Rep, cmd.AllSingingInfo, cmd.Link)

	log.Info("[audit] corp_signing_overwrite_with_pdf",
		"link_id", cmd.Link.Id,
		"corp_signing_id", existing.Id,
		"old_corp_name", oldCorpName,
		"new_corp_name", cmd.CorpName.CorpName(),
		"rep_email", util.MaskEmail(cmd.Rep.EmailAddr.EmailAddr()),
	)

	if err := s.repo.UpdateApplicationWithPDF(existing, pdf); err != nil {
		if commonRepo.IsErrorConcurrentUpdating(err) {
			if latest, e := s.repo.Find(existing.Id); e == nil && latest.IsApproved() {
				return domain.NewDomainError(domain.ErrorCodeCorpSigningAlreadyApproved)
			}
		}
		return err
	}

	s.notifyOverwriteToCommunityAdmin(existing, oldCorpName, cmd.CorpName.CorpName())
	return nil
}

func (s *corpSigningService) createSigning(cmd *CmdToSignCorpCLA) error {
	v := cmd.toCorpSigning()
	if err := s.repo.Add(&v); err != nil {
		if commonRepo.IsErrorDuplicateCreating(err) {
			return domain.NewDomainError(domain.ErrorCodeCorpSigningReSigning)
		}
		return err
	}

	return nil
}

func (s *corpSigningService) overwriteExisting(existing *domain.CorpSigning, cmd *CmdToSignCorpCLA) error {
	corpDomain := cmd.Rep.EmailAddr.Domain()
	conflict, err := s.repo.FindByNameAndDomain(
		cmd.Link.Id, cmd.CorpName.CorpName(), corpDomain, existing.Id,
	)
	if err != nil {
		return err
	}
	if conflict {
		return domain.NewDomainError(domain.ErrorCodeCorpSigningReSigning)
	}

	oldCorpName := existing.Corp.Name.CorpName()

	existing.OverwriteApplication(cmd.CorpName, cmd.Rep, cmd.AllSingingInfo, cmd.Link)

	log.Info("[audit] corp_signing_overwrite",
		"link_id", cmd.Link.Id,
		"corp_signing_id", existing.Id,
		"old_corp_name", oldCorpName,
		"new_corp_name", cmd.CorpName.CorpName(),
		"rep_email", util.MaskEmail(cmd.Rep.EmailAddr.EmailAddr()),
	)

	if err := s.repo.UpdateApplication(existing); err != nil {
		if commonRepo.IsErrorConcurrentUpdating(err) {
			if latest, e := s.repo.Find(existing.Id); e == nil && latest.IsApproved() {
				return domain.NewDomainError(domain.ErrorCodeCorpSigningAlreadyApproved)
			}
		}
		return err
	}

	s.notifyOverwriteToCommunityAdmin(existing, oldCorpName, cmd.CorpName.CorpName())
	return nil
}

func (s *corpSigningService) notifyOverwriteToCommunityAdmin(cs *domain.CorpSigning, oldCorpName, newCorpName string) {
	link, err := s.findLinkForNotification(cs.Link.Id, "overwrite")
	if err != nil {
		return
	}

	msg := emailservice.EmailMessage{
		From:    link.Email.Addr.EmailAddr(),
		To:      []string{link.Email.Addr.EmailAddr()},
		Subject: "Corporation signing application has been updated",
	}
	fmt.Fprintf(&msg.Content,
		"The corporation signing application (ID: %s) of \"%s\" has been updated by the applicant. "+
			"Old company name: %s, New company name: %s. "+
			"Please review the updated application at your earliest convenience.",
		cs.Id, link.Org.Alias, oldCorpName, newCorpName,
	)

	s.sendNotificationAsync(link, &msg)
}

// notifySubmissionToCommunityAdmin informs the community admin that a new
// corp signing application with the signed PDF has been submitted, since
// the email round-trip it replaced no longer alerts the admin.
func (s *corpSigningService) notifySubmissionToCommunityAdmin(cs *domain.CorpSigning) {
	link, err := s.findLinkForNotification(cs.Link.Id, "submission")
	if err != nil {
		return
	}

	msg := emailservice.EmailMessage{
		From:    link.Email.Addr.EmailAddr(),
		To:      []string{link.Email.Addr.EmailAddr()},
		Subject: "New corporation signing application has been submitted",
	}
	fmt.Fprintf(&msg.Content,
		"A new corporation signing application (ID: %s) of \"%s\" has been submitted by the applicant, "+
			"with the signed CLA PDF uploaded directly. "+
			"Please review the application at your earliest convenience.",
		cs.Id, link.Org.Alias,
	)

	s.sendNotificationAsync(link, &msg)
}

func (s *corpSigningService) findLinkForNotification(linkId, scene string) (*domain.Link, error) {
	if s.linkRepo == nil {
		return nil, fmt.Errorf("no link repo")
	}

	link, err := s.linkRepo.Find(linkId)
	if err != nil {
		log.Error("failed to find link for "+scene+" notification",
			"link_id", linkId, "error", err)
	}

	return &link, err
}

func (s *corpSigningService) sendNotificationAsync(link *domain.Link, msg *emailservice.EmailMessage) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic in community admin notification email", "error", r)
			}
		}()
		if err := emailservice.SendEmail(link.Email.Platform, msg); err != nil {
			log.Error("failed to send community admin notification email",
				"link_id", link.Id, "error", err)
		}
	}()
}

func (s *corpSigningService) Remove(userId, csId string) error {
	cs, err := s.repo.Find(csId)
	if err != nil {
		if commonRepo.IsErrorResourceNotFound(err) {
			return nil
		}

		return err
	}

	if err := cs.CanRemove(); err != nil {
		return err
	}

	if _, err := checkIfCommunityManager(userId, cs.Link.Id, s.linkRepo); err != nil {
		return err
	}

	return s.repo.Remove(&cs)
}

func (s *corpSigningService) Get(userId, csId string, email dp.EmailAddr) (linkId string, dto CorpSigningInfoDTO, err error) {
	item, err := s.repo.Find(csId)
	if err != nil {
		return
	}

	linkId = item.Link.Id

	if !item.IsAdmin(email) {
		if _, err = checkIfCommunityManager(userId, linkId, s.linkRepo); err != nil {
			return
		}
	}

	dto = CorpSigningInfoDTO{
		Date:     item.Date,
		CLAId:    item.Link.CLAId,
		Language: item.Link.Language.Language(),
		CorpName: item.Corp.Name.CorpName(),
		RepName:  item.Rep.Name.Name(),
		RepEmail: item.Rep.EmailAddr.EmailAddr(),
		AllInfo:  item.AllInfo,
	}

	return
}

func (s *corpSigningService) List(userId, linkId string) ([]CorpSigningDTO, error) {
	if _, err := checkIfCommunityManager(userId, linkId, s.linkRepo); err != nil {
		return nil, err
	}

	v, err := s.repo.FindAll(linkId)
	if err != nil || len(v) == 0 {
		return nil, err
	}

	dtos := make([]CorpSigningDTO, len(v))
	for i := range v {
		item := &v[i]

		dtos[i] = CorpSigningDTO{
			Id:              item.Id,
			Version:         item.Version,
			Date:            item.Date,
			Language:        item.Link.Language.Language(),
			CorpName:        item.Corp.Name.CorpName(),
			RepName:         item.Rep.Name.Name(),
			RepEmail:        item.Rep.EmailAddr.EmailAddr(),
			HasAdminAdded:   !item.Admin.IsEmpty(),
			HasPDFUploaded:  item.HasPDF,
			AdminAddedDate:  item.Admin.Date,
			ApprovalStatus:  domain.InferApprovalStatus(item.ApprovalStatus, item.Admin.IsEmpty()),
			RejectionReason: item.RejectionReason,
		}
	}

	return dtos, nil
}

func (s *corpSigningService) ListPage(userId, linkId string, page, pageSize int, adminAdded bool, searchQuery string) (CorpSigningPageDTO, error) {
	var pageData CorpSigningPageDTO
	pageData.Total = 0
	if _, err := checkIfCommunityManager(userId, linkId, s.linkRepo); err != nil {
		return pageData, err
	}

	v, err := s.repo.FindPage(linkId, page, pageSize, adminAdded, searchQuery)
	if err != nil || v.Total == 0 {
		return pageData, err
	}

	dtos := make([]CorpSigningDTO, len(v.Data))
	for i := range v.Data {
		item := &v.Data[i]

		dtos[i] = CorpSigningDTO{
			Id:              item.Id,
			Version:         item.Version,
			Date:            item.Date,
			Language:        item.Link.Language.Language(),
			CorpName:        item.Corp.Name.CorpName(),
			RepName:         item.Rep.Name.Name(),
			RepEmail:        item.Rep.EmailAddr.EmailAddr(),
			HasAdminAdded:   !item.Admin.IsEmpty(),
			HasPDFUploaded:  item.HasPDF,
			AdminAddedDate:  item.Admin.Date,
			ApprovalStatus:  domain.InferApprovalStatus(item.ApprovalStatus, item.Admin.IsEmpty()),
			RejectionReason: item.RejectionReason,
		}
	}
	pageData.Data = dtos
	pageData.Total = v.Total

	return pageData, nil
}

func (s *corpSigningService) FindCorpSummary(cmd *CmdToFindCorpSummary) ([]CorpSummaryDTO, error) {
	v, err := s.repo.FindCorpSummary(cmd.LinkId, cmd.EmailAddr.Domain())
	if err != nil || len(v) == 0 {
		return nil, err
	}

	r := make([]CorpSummaryDTO, 0, len(v))
	for i := range v {
		item := &v[i]
		r = append(r, CorpSummaryDTO{
			CorpName:      item.CorpName.CorpName(),
			CorpSigningId: item.CorpSigningId,
		})
	}

	return r, nil
}

func (s *corpSigningService) FindDiffCLAFile(signingId string) (string, error) {
	signed, err := s.repo.Find(signingId)
	if err != nil {
		return "", err
	}

	latestClaId := s.cla.GetClaId(signed.Link.Id, dp.CLATypeCorp, signed.Link.Language)
	if latestClaId == "" {
		return "", domain.NewNotFoundDomainError(domain.ErrorCodeCLANotExists)
	}

	if signed.HasSignedCLA(latestClaId) {
		return "", domain.NewDomainError(domain.ErrorCodeCorpSigningCLAIsLatest)
	}

	index := domain.CLAIndex{
		LinkId: signed.Link.Id,
		CLAId:  latestClaId,
	}

	return s.cla.DiffCLALocalFilePath(&index, signed.Link.CLAId)
}

func (s *corpSigningService) AgreeWithLatestCLA(signingId string) error {
	signed, err := s.repo.Find(signingId)
	if err != nil {
		return err
	}

	latestClaId := s.cla.GetClaId(signed.Link.Id, dp.CLATypeCorp, signed.Link.Language)
	if latestClaId == "" {
		return domain.NewNotFoundDomainError(domain.ErrorCodeCLANotExists)
	}

	if err = signed.SetLatestClaId(latestClaId); err != nil {
		return err
	}

	return s.repo.UpdateClaId(&signed)
}

func (s *corpSigningService) UpdateRepresentative(userId, linkID, signingID, repName, repEmail string) error {
	// 权限验证 - 只有社区管理员可以操作
	if _, err := checkIfCommunityManager(userId, linkID, s.linkRepo); err != nil {
		return err
	}

	// 查找企业签名
	cs, err := s.repo.Find(signingID)
	if err != nil {
		return err
	}

	// 验证link_id匹配
	if cs.Link.Id != linkID {
		return commonRepo.NewErrorResourceNotFound(errors.New("signing not found"))
	}

	oldEmail := cs.Admin.EmailAddr
	if err = cs.UpdateRepresentative(repName, repEmail); err != nil {
		return err
	}

	// 保存到数据库
	if err = s.repo.Update(&cs); err != nil {
		return err
	}

	// 同步更新 User 表中的邮箱
	if cs.Admin.Id != "" {
		if err = s.userService.UpdateEmail(cs.Link.Id, cs.Id, cs.Admin.Id, oldEmail, cs.Admin.EmailAddr); err != nil {
			return err
		}
	}

	return nil
}

func (s *corpSigningService) FindPendingAgreements(userId, linkId string) ([]CorpSigningPendingDTO, error) {
	if _, err := checkIfCommunityManager(userId, linkId, s.linkRepo); err != nil {
		return nil, err
	}

	summaries, err := s.repo.FindPendingAgreements(linkId)
	if err != nil {
		return nil, err
	}

	r := make([]CorpSigningPendingDTO, len(summaries))
	for i := range summaries {
		item := &summaries[i]
		r[i] = CorpSigningPendingDTO{
			Id:         item.Id,
			CorpName:   item.Corp.Name.CorpName(),
			AdminEmail: item.Admin.EmailAddr.EmailAddr(),
		}
	}

	return r, nil
}

func (s *corpSigningService) GetAutoApproval(signingId string) (bool, error) {
	cs, err := s.repo.Find(signingId)
	if err != nil {
		if commonRepo.IsErrorResourceNotFound(err) {
			err = domain.NewNotFoundDomainError(domain.ErrorCodeCorpSigningNotFound)
		}
		return false, err
	}

	return cs.AutoApproveEmployees, nil
}

func (s *corpSigningService) UpdateAutoApproval(signingId string, enabled bool) error {
	cs, err := s.repo.Find(signingId)
	if err != nil {
		if commonRepo.IsErrorResourceNotFound(err) {
			err = domain.NewNotFoundDomainError(domain.ErrorCodeCorpSigningNotFound)
		}
		return err
	}

	if cs.AutoApproveEmployees == enabled {
		return domain.NewDomainError(domain.ErrorCodeCorpSigningAutoApprovalUnchanged)
	}

	cs.SetAutoApprove(enabled)

	return s.repo.UpdateAutoApprove(&cs)
}

func (s *corpSigningService) UpdateApprovalStatus(userId, csId string, version int, status, reason string) error {
	cs, err := s.repo.Find(csId)
	if err != nil {
		if commonRepo.IsErrorResourceNotFound(err) {
			err = domain.NewNotFoundDomainError(domain.ErrorCodeCorpSigningNotFound)
		}
		return err
	}

	if _, err := checkIfCommunityManager(userId, cs.Link.Id, s.linkRepo); err != nil {
		return err
	}

	if err := cs.SetApprovalStatus(version, status, reason); err != nil {
		return err
	}

	if err := s.repo.UpdateApprovalStatus(&cs); err != nil {
		if commonRepo.IsErrorConcurrentUpdating(err) {
			return domain.NewDomainError(domain.ErrorCodeCorpSigningVersionMismatch)
		}
		return err
	}

	if status == domain.ApprovalStatusRejected {
		log.Info("[audit] corp_signing_approval_rejected",
			"link_id", cs.Link.Id,
			"corp_signing_id", cs.Id,
			"corp_name", cs.Corp.Name.CorpName(),
			"rep_email", util.MaskEmail(cs.Rep.EmailAddr.EmailAddr()),
			"reason", reason,
			"operator", userId,
		)

		s.notifyRejectionToApplicant(&cs, reason)
	}

	return nil
}

// FindProgressByEmail returns the approval progress of every corp signing
// application the given email has submitted, across all community links.
// It performs no permission check: the endpoint is intentionally anonymous
// and the email itself is the only authorization key. Rejection reasons are
// included because the caller is by construction the applicant.
// SendProgressQueryCode creates and returns a one-time verification code
// for querying the corp signing progress of the given email in the given
// community, rate limited by the standard verification-code interval.
func (s *corpSigningService) SendProgressQueryCode(linkId, email string) (string, error) {
	e, err := dp.NewEmailAddr(email)
	if err != nil {
		return "", err
	}

	return s.vc.newCodeIfItCan(&cmdToCreateCodeForProgressQuery{Id: linkId, EmailAddr: e}, s.interval)
}

func (s *corpSigningService) FindProgressByEmail(linkId, email, code string) (*CorpSigningProgressResult, error) {
	emailAddr, err := dp.NewEmailAddr(email)
	if err != nil {
		return nil, err
	}

	// the code proves the caller controls the queried mailbox, without
	// requiring a platform account; it is consumed on use and is bound to
	// the community it was requested for
	if err := s.vc.validate(&cmdToCreateCodeForProgressQuery{Id: linkId, EmailAddr: emailAddr}, code); err != nil {
		return nil, err
	}

	r := &CorpSigningProgressResult{}

	// reuse FindByEmail: an applicant has at most one application per
	// community (enforced by the signing flow's uniqueness filter)
	cs, found, err := s.repo.FindByEmail(linkId, emailAddr)
	if err != nil {
		return nil, err
	}

	if found {
		r.Applications = []CorpSigningProgressDTO{{
			CorpName:        cs.Corp.Name.CorpName(),
			Date:            cs.Date,
			ApprovalStatus:  domain.InferApprovalStatus(cs.ApprovalStatus, cs.Admin.IsEmpty()),
			RejectionReason: cs.RejectionReason,
		}}
	}

	// the employee signing bound to the same email, if any
	v, err := s.repo.FindEmployeesByEmail(linkId, emailAddr)
	if err != nil {
		if !commonRepo.IsErrorResourceNotFound(err) {
			return nil, err
		}
	} else {
		status := EmployeeSigningStatusEnabled
		if !v.Enabled {
			status = EmployeeSigningStatusPending
		}
		r.EmployeeSigning = &EmployeeSigningProgress{Status: status}
	}

	return r, nil
}

func (s *corpSigningService) notifyRejectionToApplicant(cs *domain.CorpSigning, reason string) {
	if s.linkRepo == nil {
		return
	}

	link, err := s.linkRepo.Find(cs.Link.Id)
	if err != nil {
		log.Error("failed to find link for rejection notification",
			"link_id", cs.Link.Id, "error", err)
		return
	}

	msg := emailservice.EmailMessage{
		From:    link.Email.Addr.EmailAddr(),
		To:      []string{cs.Rep.EmailAddr.EmailAddr()},
		Subject: "Corporation signing application has been rejected",
	}
	fmt.Fprintf(&msg.Content,
		"The corporation signing application (ID: %s) of \"%s\" has been rejected by the community manager. "+
			"Reason: %s. "+
			"You may update the application and resubmit it for review.",
		cs.Id, cs.Corp.Name.CorpName(), reason,
	)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic in rejection notification email", "error", r)
			}
		}()
		if err := emailservice.SendEmail(link.Email.Platform, &msg); err != nil {
			log.Error("failed to send rejection notification email",
				"link_id", cs.Link.Id, "error", err)
		}
	}()
}
