package watch

import (
	"fmt"
	"math"
	"net/url"
	"sync"
	"time"

	"github.com/opensourceways/obs-sdk/go/log"

	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/opensourceways/app-cla-server/signing/infrastructure/emailtmpl"
	"github.com/opensourceways/app-cla-server/util"
	"github.com/opensourceways/app-cla-server/worker"
)

var notifyAdminWatchInstance *notifyAdminWatchImpl

func NotifyAdminWatchStart(cfg *NotifyAdminConfig, lk repoLink, corp corpSigningRepo, individual individualSigningRepo, claConfirmToken repository.CLAConfirmToken, claPlatformURL string, defaultGracePeriodDays int) {
	notifyAdminWatchInstance = &notifyAdminWatchImpl{
		config:                 cfg,
		link:                   lk,
		corpSigningRepo:        corp,
		individualRepo:         individual,
		claConfirmToken:        claConfirmToken,
		claPlatformURL:         claPlatformURL,
		defaultGracePeriodDays: defaultGracePeriodDays,
		stop:                   make(chan struct{}),
		corpTrigger:            make(chan struct{}, 1),
		individualTrigger:      make(chan struct{}, 1),
	}

	notifyAdminWatchInstance.start()
}

func NotifyAdminWatchStop() {
	if notifyAdminWatchInstance != nil {
		notifyAdminWatchInstance.exit()

		log.Info("stop watching send email")
	}
}

// TriggerNotify 立即触发一次通知扫描，不等待定时器周期。
// CLA 更新后应调用此函数，确保企业和个人都在最短时间内收到通知。
func TriggerNotify() {
	if notifyAdminWatchInstance == nil {
		return
	}
	select {
	case notifyAdminWatchInstance.corpTrigger <- struct{}{}:
	default:
	}
	select {
	case notifyAdminWatchInstance.individualTrigger <- struct{}{}:
	default:
	}
}

type corpSigningRepo interface {
	FindAll(linkId string) ([]repository.CorpSigningSummary, error)
	UpdateCLANotify(summary *repository.CorpSigningSummary) error
}

type individualSigningRepo interface {
	FindAll(linkId string) ([]domain.IndividualSigning, error)
	UpdateCLANotify(is *domain.IndividualSigning) error
}

type notifyAdminWatchImpl struct {
	config *NotifyAdminConfig

	link            repoLink
	corpSigningRepo corpSigningRepo
	individualRepo  individualSigningRepo
	claConfirmToken repository.CLAConfirmToken
	claPlatformURL  string

	defaultGracePeriodDays int

	wg                sync.WaitGroup
	stop              chan struct{}
	corpTrigger       chan struct{}
	individualTrigger chan struct{}
}

func (impl *notifyAdminWatchImpl) start() {
	impl.wg.Add(1)
	go impl.notifyCorpAdmin()

	impl.wg.Add(1)
	go impl.notifyIndividualSigner()
}

func (impl *notifyAdminWatchImpl) exit() {
	close(impl.stop)

	impl.wg.Wait()
}

func (impl *notifyAdminWatchImpl) notifyCorpAdmin() {
	interval := impl.config.genNotifyCorpAdminInterval()
	timer := time.NewTimer(impl.initialDelay(interval))
	for {
		select {
		case <-impl.stop:
			timer.Stop()
			impl.wg.Done()
			return
		case <-timer.C:
			impl.handleNotifyJob()
			timer.Reset(impl.nextDelay(interval))
		case <-impl.corpTrigger:
			impl.handleNotifyJob()
			timer.Reset(impl.nextDelay(interval))
		}
	}
}

func (impl *notifyAdminWatchImpl) handleNotifyJob() {
	needStop := func() bool {
		select {
		case <-impl.stop:
			return true
		default:
			return false
		}
	}

	sendCount := 0
	batchSize := impl.config.genNotifyBatchSize()

	links, err := impl.link.ListAll()
	if err != nil {
		log.Error("list all link failed in notify job", "error", err)
		return
	}

	for i := range links {
		if needStop() {
			return
		}

		link := &links[i]

		if !impl.config.isCommunityEnabled(link.Org.Alias) {
			continue
		}

		corpsSummary, err := impl.corpSigningRepo.FindAll(link.Id)
		if err != nil {
			log.Error("list corp signing failed in notify job", "link_id", link.Id, "error", err)
			continue
		}

		for j := range corpsSummary {
			if needStop() {
				return
			}
			if sendCount >= batchSize {
				log.Info("corp notify job reached batch limit", "batch_size", batchSize)
				return
			}

			if impl.handleCorpSigning(link, &corpsSummary[j]) {
				sendCount++
			}
		}
	}
}

func (impl *notifyAdminWatchImpl) handleCorpSigning(link *repository.LinkCLA, corp *repository.CorpSigningSummary) bool {
	if impl.isCorpSigningLatest(link.Clas, corp.Link.CLAInfo) {
		return false
	}

	latestCLA := impl.getLatestCorpCLA(link.Clas, corp.Link.Language)
	if latestCLA == nil {
		return false
	}

	remindDays := impl.config.genNotifyCorpAdminRemindDays()
	nowUnix := time.Now().Unix()

	if corp.CLANotify != latestCLA.Id {
		corp.CLANotify = latestCLA.Id
		corp.ClaNotifyCount = 0
		corp.ClaNotifyTime = 0
	}

	daysSinceLastNotify := 0
	if corp.ClaNotifyTime > 0 {
		daysSinceLastNotify = int((nowUnix - corp.ClaNotifyTime) / 86400)
	}

	if daysSinceLastNotify < remindDays && corp.ClaNotifyCount > 0 {
		return false
	}

	if err := impl.handleSendEmail(link, corp); err != nil {
		log.Error("send cla notify email failed", "corp_signing_id", corp.Id, "error", err)
		return false
	}

	if impl.config.genNotifyEmailTo() != "" {
		log.Info("skip updating cla notify record, email sent to configured")
		return true
	}

	corp.ClaNotifyCount++
	corp.ClaNotifyTime = nowUnix
	if err := impl.corpSigningRepo.UpdateCLANotify(corp); err != nil {
		log.Error("update cla notify failed", "corp_signing_id", corp.Id, "error", err)
	}

	return true
}

func (impl *notifyAdminWatchImpl) isCorpSigningLatest(latestCLAs []domain.CLA, signedInfo domain.CLAInfo) bool {
	var matchedCLA *domain.CLA

	for i := range latestCLAs {
		if latestCLAs[i].Type == dp.CLATypeCorp &&
			latestCLAs[i].Language == signedInfo.Language {
			matchedCLA = &latestCLAs[i]
			break
		}
	}

	return matchedCLA != nil && matchedCLA.Id == signedInfo.CLAId
}

func (impl *notifyAdminWatchImpl) handleSendEmail(link *repository.LinkCLA, corp *repository.CorpSigningSummary) error {
	if corp.Admin.Name == nil {
		return fmt.Errorf("failed to send email msg: admin name is null: %s", link.Id)
	}
	builder := emailtmpl.CLAUpdated{
		Lang:             langOf(corp.Link.Language),
		Org:              link.Org.Alias,
		AdminName:        corp.Admin.Name.Name(),
		ProjectURL:       link.Org.ProjectURL,
		URLOfCLAPlatform: impl.rootURL() + "/corporation-manager-login/" + link.Id,
	}
	emailMsg, err := builder.GenEmailMsg()
	if err != nil {
		return err
	}

	emailMsg.From = link.Email.Addr.EmailAddr()
	emailMsg.To = []string{corp.Admin.EmailAddr.EmailAddr()}
	if to := impl.config.genNotifyEmailTo(); to != "" {
		emailMsg.To = []string{to}
	}

	worker.GetEmailWorker().SendSimpleMessage(link.Email.Platform, &emailMsg)

	// [audit] 记录企业 CLA 变更通知的发信意图（4W + CLA 上下文），便于审计追溯。
	// 此时 corp.CLANotify 已在 handleCorpSigning 中更新为最新 CLA id。
	log.Info("[audit] cla_notify_email",
		"scene", "corp",
		"link_id", link.Id,
		"org", link.Org.Alias,
		"corp_signing_id", corp.Id,
		"recipient", util.MaskEmail(corp.Admin.EmailAddr.EmailAddr()),
		"from", emailMsg.From,
		"subject", emailMsg.Subject,
		"lang", emailtmpl.NormalizeLang(langOf(corp.Link.Language)),
		"new_cla_id", corp.CLANotify,
		"signed_cla_id", corp.Link.CLAInfo.CLAId,
		"notify_count", corp.ClaNotifyCount,
	)

	// Sending email is done in goroutine.
	// Prevent the concurrency from being too high, which would cause the email server refused to serve.
	time.Sleep(impl.config.genSendEmailInterval())

	return nil
}

func (impl *notifyAdminWatchImpl) notifyIndividualSigner() {
	interval := impl.config.genNotifyIndividualInterval()
	timer := time.NewTimer(impl.initialDelay(interval))
	for {
		select {
		case <-impl.stop:
			timer.Stop()
			impl.wg.Done()
			return
		case <-timer.C:
			impl.handleIndividualNotifyJob()
			timer.Reset(impl.nextDelay(interval))
		case <-impl.individualTrigger:
			impl.handleIndividualNotifyJob()
			timer.Reset(impl.nextDelay(interval))
		}
	}
}

func (impl *notifyAdminWatchImpl) handleIndividualNotifyJob() {
	needStop := func() bool {
		select {
		case <-impl.stop:
			return true
		default:
			return false
		}
	}

	sendCount := 0
	batchSize := impl.config.genNotifyBatchSize()

	links, err := impl.link.ListAll()
	if err != nil {
		log.Error("list all link failed in individual notify job", "error", err)
		return
	}

	for i := range links {
		if needStop() {
			return
		}

		link := &links[i]

		if !impl.config.isCommunityEnabled(link.Org.Alias) {
			continue
		}

		individuals, err := impl.individualRepo.FindAll(link.Id)
		if err != nil {
			log.Error("list individual signing failed in notify job", "link_id", link.Id, "error", err)
			continue
		}

		for j := range individuals {
			if needStop() {
				return
			}
			if sendCount >= batchSize {
				log.Info("individual notify job reached batch limit", "batch_size", batchSize)
				return
			}

			if impl.handleIndividualSigning(link, &individuals[j]) {
				sendCount++
			}
		}
	}
}

func (impl *notifyAdminWatchImpl) handleIndividualSigning(link *repository.LinkCLA, is *domain.IndividualSigning) bool {
	// 检查是否签署了最新版本
	if impl.isIndividualSigningLatest(link.Clas, is.Link.CLAInfo) {
		return false
	}

	// 获取当前 CLA 的更新时间
	latestCLA := impl.getLatestIndividualCLA(link.Clas, is.Link.Language)
	if latestCLA == nil {
		return false
	}

	remindDays := impl.config.genNotifyIndividualRemindDays()
	nowUnix := time.Now().Unix()

	if is.ClaNotify != latestCLA.Id {
		is.ClaNotify = latestCLA.Id
		is.ClaNotifyCount = 0
		is.ClaNotifyTime = 0
	}

	daysSinceLastNotify := 0
	if is.ClaNotifyTime > 0 {
		daysSinceLastNotify = int((nowUnix - is.ClaNotifyTime) / 86400)
	}

	// 如果距上次通知不足 remindDays 天，跳过
	if daysSinceLastNotify < remindDays && is.ClaNotifyCount > 0 {
		return false
	}

	if err := impl.handleSendIndividualEmail(link, is, latestCLA); err != nil {
		log.Error("send individual cla notify email failed", "recipient", is.Rep.EmailAddr.EmailAddr(), "error", err)
		return false
	}

	if impl.config.genNotifyEmailTo() != "" {
		log.Info("skip updating cla notify record, email sent to configured")
		return true
	}

	is.ClaNotifyCount++
	is.ClaNotifyTime = nowUnix
	if err := impl.individualRepo.UpdateCLANotify(is); err != nil {
		log.Error("update individual cla notify failed", "recipient", is.Rep.EmailAddr.EmailAddr(), "error", err)
	}

	return true
}

func (impl *notifyAdminWatchImpl) isIndividualSigningLatest(latestCLAs []domain.CLA, signedInfo domain.CLAInfo) bool {
	var matchedCLA *domain.CLA
	for i := range latestCLAs {
		if latestCLAs[i].Type == dp.CLATypeIndividual &&
			latestCLAs[i].Language == signedInfo.Language {
			matchedCLA = &latestCLAs[i]
			break
		}
	}
	return matchedCLA != nil && matchedCLA.Id == signedInfo.CLAId
}

func (impl *notifyAdminWatchImpl) getLatestIndividualCLA(clas []domain.CLA, language dp.Language) *domain.CLA {
	for i := range clas {
		if clas[i].Type == dp.CLATypeIndividual && clas[i].Language == language {
			return &clas[i]
		}
	}
	return nil
}

func (impl *notifyAdminWatchImpl) getLatestCorpCLA(clas []domain.CLA, language dp.Language) *domain.CLA {
	for i := range clas {
		if clas[i].Type == dp.CLATypeCorp && clas[i].Language == language {
			return &clas[i]
		}
	}
	return nil
}

func (impl *notifyAdminWatchImpl) handleSendIndividualEmail(link *repository.LinkCLA, is *domain.IndividualSigning, latestCLA *domain.CLA) error {
	name := ""
	if is.Rep.Name != nil {
		name = is.Rep.Name.Name()
	}

	// 格式化 CLA 更新时间，若 UpdatedAt 为 0（存量数据未记录）则用当前时间兜底
	claUpdatedAt := latestCLA.UpdatedAt
	if claUpdatedAt == 0 {
		claUpdatedAt = time.Now().Unix()
	}
	updateDate := time.Unix(claUpdatedAt, 0).Format("2006-01-02")

	// 生成一次性确认令牌；失败时降级为仅含验证码链接的邮件
	// 令牌挂在签署页链接上：前端确认时经 CLA-Confirm-Token 请求头提交，
	// 失效则同页回退验证码确认。
	confirmToken, validDays := impl.genCLAConfirmToken(link, is, latestCLA)
	signURL := fmt.Sprintf("%s/sign-cla/%s/individual-update?email=%s",
		impl.rootURL(), link.Id, is.Rep.EmailAddr.EmailAddr())
	if confirmToken != "" {
		signURL += "&t=" + confirmToken
	}

	builder := emailtmpl.CLAUpdatedIndividual{
		Lang:             langOf(is.Link.Language),
		Name:             name,
		Org:              link.Org.Alias,
		UpdateDate:       updateDate,
		GracePeriodDays:  link.GetEffectiveGracePeriodDays(impl.defaultGracePeriodDays),
		SignCLAURL:       signURL,
		ProjectURL:       link.Org.ProjectURL,
		ConfirmValidDays: validDays,
	}
	emailMsg, err := builder.GenEmailMsg()
	if err != nil {
		return err
	}

	emailMsg.From = link.Email.Addr.EmailAddr()
	emailMsg.To = []string{is.Rep.EmailAddr.EmailAddr()}
	if to := impl.config.genNotifyEmailTo(); to != "" {
		emailMsg.To = []string{to}
	}

	worker.GetEmailWorker().SendSimpleMessage(link.Email.Platform, &emailMsg)

	// [audit] 记录个人 CLA 变更通知的发信意图（4W + CLA 上下文），便于审计追溯。
	log.Info("[audit] cla_notify_email",
		"scene", "individual",
		"link_id", link.Id,
		"org", link.Org.Alias,
		"recipient", util.MaskEmail(is.Rep.EmailAddr.EmailAddr()),
		"from", emailMsg.From,
		"subject", emailMsg.Subject,
		"lang", emailtmpl.NormalizeLang(langOf(is.Link.Language)),
		"new_cla_id", latestCLA.Id,
		"signed_cla_id", is.Link.CLAInfo.CLAId,
		"notify_count", is.ClaNotifyCount,
	)

	time.Sleep(impl.config.genSendEmailInterval())

	return nil
}

// genCLAConfirmToken generates a one-time confirm token for the
// notification email together with its validity in days. On failure it
// logs the error and degrades gracefully (empty token), so the email is
// still sent with the verification-code link only.
func (impl *notifyAdminWatchImpl) genCLAConfirmToken(
	link *repository.LinkCLA, is *domain.IndividualSigning, latestCLA *domain.CLA,
) (string, int) {
	if impl.claConfirmToken == nil {
		return "", 0
	}

	ttl := impl.config.genCLAConfirmTokenExpiry()
	token, err := impl.claConfirmToken.Add(
		link.Id, is.Rep.EmailAddr.EmailAddr(), latestCLA.Id, ttl,
	)
	if err != nil {
		log.Error("generate cla confirm token failed, degrade to verification-code email: ",
			link.Id, util.MaskEmail(is.Rep.EmailAddr.EmailAddr()), err)

		return "", 0
	}

	log.Info("[audit] cla_confirm_token_gen",
		"link_id", link.Id,
		"org", link.Org.Alias,
		"recipient", util.MaskEmail(is.Rep.EmailAddr.EmailAddr()),
		"token_prefix", token[:8],
		"new_cla_id", latestCLA.Id,
	)

	// ceil so a sub-day ttl still reads as "1 day" instead of 0, which
	// would wrongly disable the one-click wording in the email template
	return token, int(math.Ceil(ttl.Hours() / 24))
}

// rootURL 从 claPlatformURL 中提取 scheme+host（去掉路径前缀），
// 用于构造前端签署页面 URL，避免 /sign/sign-cla 双前缀问题。
// 例如 https://clasign.osinfra.cn/sign/ -> https://clasign.osinfra.cn
func (impl *notifyAdminWatchImpl) rootURL() string {
	u, err := url.Parse(impl.claPlatformURL)
	if err != nil {
		return impl.claPlatformURL
	}
	return fmt.Sprintf("%s://%s", u.Scheme, u.Host)
}

func nextNoonOrMidnight() time.Duration {
	now := time.Now()
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	if now.After(noon) {
		noon = noon.Add(24 * time.Hour)
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	if noon.Before(midnight) {
		return noon.Sub(now)
	}
	return midnight.Sub(now)
}

// initialDelay 计算首次扫描的延迟。若 interval 为默认 86400（生产模式），
// 使用中午/凌晨对齐策略；否则直接使用配置的 interval（测试环境可配为短间隔）。
func (impl *notifyAdminWatchImpl) initialDelay(interval time.Duration) time.Duration {
	if interval >= 86400*time.Second {
		return nextNoonOrMidnight()
	}
	return interval
}

// nextDelay 计算后续扫描的间隔。生产模式用 12 小时（保证每日 2 次），
// 测试模式直接使用配置的 interval。
func (impl *notifyAdminWatchImpl) nextDelay(interval time.Duration) time.Duration {
	if interval >= 86400*time.Second {
		return 12 * time.Hour
	}
	return interval
}

func langOf(l dp.Language) string {
	if l == nil {
		return ""
	}
	return l.Language()
}
