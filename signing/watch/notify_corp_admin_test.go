package watch

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/opensourceways/app-cla-server/models"
	"github.com/opensourceways/app-cla-server/signing/domain"
	"github.com/opensourceways/app-cla-server/signing/domain/dp"
	"github.com/opensourceways/app-cla-server/signing/domain/repository"
	"github.com/opensourceways/app-cla-server/worker"
	"github.com/opensourceways/obs-sdk/go/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPlatformURL     = "http://cla.example.com/sign/"
	msgUnexpectedErrFmt = "unexpected error: %v"
)

func newTestImpl() *notifyAdminWatchImpl {
	return &notifyAdminWatchImpl{
		config: &NotifyAdminConfig{
			NotifyCorpAdminRemindDays:  90,
			NotifyIndividualRemindDays: 90,
			NotifyBatchSize:            500,
		},
		defaultGracePeriodDays: 30,
	}
}

func TestHandleCorpSigningNoPDF(t *testing.T) {
	impl := newTestImpl()

	link := &repository.LinkCLA{Id: "link1"}
	corp := &repository.CorpSigningSummary{HasPDF: false}

	impl.handleCorpSigning(link, corp)
}

func TestHandleCorpSigningAlreadyLatest(t *testing.T) {
	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id: "link1",
		Clas: []domain.CLA{
			{Id: "10", Type: dp.CLATypeCorp, Language: dp.CreateLanguage("en")},
		},
	}
	corp := &repository.CorpSigningSummary{
		HasPDF: true,
		Link:   domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "10", Language: dp.CreateLanguage("en")}},
	}

	impl.handleCorpSigning(link, corp)
}

func TestHandleCorpSigningNoLatestCorpCLA(t *testing.T) {
	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id:   "link1",
		Clas: []domain.CLA{},
	}
	corp := &repository.CorpSigningSummary{
		HasPDF: true,
		Link:   domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "9", Language: dp.CreateLanguage("en")}},
	}

	impl.handleCorpSigning(link, corp)
}

func TestHandleCorpSigningNotifyWithin7Days(t *testing.T) {
	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id: "link1",
		Clas: []domain.CLA{
			{Id: "10", Type: dp.CLATypeCorp, Language: dp.CreateLanguage("en")},
		},
	}

	corp := &repository.CorpSigningSummary{
		HasPDF:    true,
		CLANotify: "10",
		Link:      domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "9", Language: dp.CreateLanguage("en")}},
	}

	impl.handleCorpSigning(link, corp)
}

func TestHandleIndividualSigningAlreadyLatest(t *testing.T) {
	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id: "link1",
		Clas: []domain.CLA{
			{Id: "10", Type: dp.CLATypeIndividual, Language: dp.CreateLanguage("en")},
		},
	}

	is := &domain.IndividualSigning{
		Link: domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "10", Language: dp.CreateLanguage("en")}},
	}

	impl.handleIndividualSigning(link, is)
}

func TestHandleIndividualSigningNoLatestCLA(t *testing.T) {
	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id:   "link1",
		Clas: []domain.CLA{},
	}

	is := &domain.IndividualSigning{
		Link: domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "9", Language: dp.CreateLanguage("en")}},
	}

	impl.handleIndividualSigning(link, is)
}

// fakeEmailWorker 用于在测试中替换 worker.GetEmailWorker()，记录发信调用。
type fakeEmailWorker struct {
	sendCount int
	platform  string
	to        []string
	subject   string
	content   string
}

func (f *fakeEmailWorker) SendSimpleMessage(platform string, msg *worker.EmailMessage) {
	f.sendCount++
	f.platform = platform
	if msg != nil {
		f.to = msg.To
		f.subject = msg.Subject
		f.content = msg.Content.String()
	}
}

func (f *fakeEmailWorker) GenCLAPDFForCorporationAndSendIt(string, *models.OrgInfo, *models.CLAInfo, *models.CorporationSigning) {
}

func (f *fakeEmailWorker) Shutdown() {}

// TestHandleSendEmailAuditLogCorp 注入假 worker 并直接调用 handleSendEmail，
// 验证企业 CLA 变更通知的发信（含 [audit] cla_notify_email: scene=corp 审计日志）路径被走到、不 panic。
func TestHandleSendEmailAuditLogCorp(t *testing.T) {
	fw := &fakeEmailWorker{}
	restore := worker.SetEmailWorker(fw)
	defer restore()

	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id:  "link1",
		Org: domain.OrgInfo{Alias: "test-org", ProjectURL: "http://project.example.com"},
		Email: domain.EmailInfo{
			Addr:     dp.CreateEmailAddr("from@example.com"),
			Platform: "plat1",
		},
	}
	corp := &repository.CorpSigningSummary{
		Id: "corp1",
		Admin: domain.Manager{Representative: domain.Representative{
			Name:      dp.CreateName("admin"),
			EmailAddr: dp.CreateEmailAddr("admin@example.com"),
		}},
		CLANotify:      "new-cla-id",
		Link:           domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "old-cla-id"}},
		ClaNotifyCount: 2,
	}

	if err := impl.handleSendEmail(link, corp); err != nil {
		t.Fatalf(msgUnexpectedErrFmt, err)
	}
	if fw.sendCount != 1 {
		t.Fatalf("expected SendSimpleMessage called once, got %d", fw.sendCount)
	}
	if fw.subject != "CLA has been updated" {
		t.Fatalf("unexpected subject: %s", fw.subject)
	}
	if len(fw.to) != 1 || fw.to[0] != "admin@example.com" {
		t.Fatalf("unexpected recipient: %v", fw.to)
	}
}

// TestHandleSendIndividualEmailAuditLogIndividual 注入假 worker 并直接调用 handleSendIndividualEmail，
// 验证个人 CLA 变更通知的发信（含 [audit] cla_notify_email: scene=individual 审计日志）路径被走到、不 panic。
func TestHandleSendIndividualEmailAuditLogIndividual(t *testing.T) {
	fw := &fakeEmailWorker{}
	restore := worker.SetEmailWorker(fw)
	defer restore()

	impl := newTestImpl()
	impl.claPlatformURL = testPlatformURL

	link := &repository.LinkCLA{
		Id:  "link1",
		Org: domain.OrgInfo{Alias: "test-org", ProjectURL: "http://project.example.com"},
		Email: domain.EmailInfo{
			Addr:     dp.CreateEmailAddr("from@example.com"),
			Platform: "plat1",
		},
	}
	is := &domain.IndividualSigning{
		Rep: domain.Representative{
			Name:      dp.CreateName("alice"),
			EmailAddr: dp.CreateEmailAddr("alice@example.com"),
		},
		Link:           domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "old-cla-id"}},
		ClaNotifyCount: 3,
	}
	latestCLA := &domain.CLA{Id: "new-cla-id", UpdatedAt: time.Now().Unix()}

	if err := impl.handleSendIndividualEmail(link, is, latestCLA); err != nil {
		t.Fatalf(msgUnexpectedErrFmt, err)
	}
	if fw.sendCount != 1 {
		t.Fatalf("expected SendSimpleMessage called once, got %d", fw.sendCount)
	}
	if fw.subject != "CLA has been updated - Action Required" {
		t.Fatalf("unexpected subject: %s", fw.subject)
	}
	if len(fw.to) != 1 || fw.to[0] != "alice@example.com" {
		t.Fatalf("unexpected recipient: %v", fw.to)
	}
}

// initWatchTestLogger replaces the global default logger with one writing
// to a buffer, returning the buffer and a cleanup to restore the original.
func initWatchTestLogger(t *testing.T) (*bytes.Buffer, func()) {
	t.Helper()
	var buf bytes.Buffer
	orig := log.Default()
	log.SetDefault(log.New(log.Config{
		Service:   "app-cla-server",
		Env:       "test",
		Instance:  "pod-1",
		Community: "openeuler",
		Output:    &buf,
	}))
	return &buf, func() { log.SetDefault(orig) }
}

func parseWatchLogLines(t *testing.T, buf *bytes.Buffer) []map[string]interface{} {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	result := make([]map[string]interface{}, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(line), &m), "line: %s", line)
		result = append(result, m)
	}
	return result
}

func findWatchLogEntryByMsg(t *testing.T, entries []map[string]interface{}, msg string) map[string]interface{} {
	t.Helper()
	for _, e := range entries {
		if e["msg"] == msg {
			return e
		}
	}
	t.Fatalf("log entry with msg=%q not found in %d entries", msg, len(entries))
	return nil
}

// TestAuditLogMsgClaNotifyEmailCorp verifies that the JSON log line emitted
// on corp CLA change notification has msg="[audit] cla_notify_email"
// (underscore event identifier, not space-separated) with scene="corp".
func TestAuditLogMsgClaNotifyEmailCorp(t *testing.T) {
	buf, cleanup := initWatchTestLogger(t)
	defer cleanup()

	fw := &fakeEmailWorker{}
	restore := worker.SetEmailWorker(fw)
	defer restore()

	impl := newTestImpl()

	link := &repository.LinkCLA{
		Id:  "link1",
		Org: domain.OrgInfo{Alias: "test-org", ProjectURL: "http://project.example.com"},
		Email: domain.EmailInfo{
			Addr:     dp.CreateEmailAddr("from@example.com"),
			Platform: "plat1",
		},
	}
	corp := &repository.CorpSigningSummary{
		Id: "corp1",
		Admin: domain.Manager{Representative: domain.Representative{
			Name:      dp.CreateName("admin"),
			EmailAddr: dp.CreateEmailAddr("admin@example.com"),
		}},
		CLANotify:      "new-cla-id",
		Link:           domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "old-cla-id"}},
		ClaNotifyCount: 2,
	}

	err := impl.handleSendEmail(link, corp)
	require.NoError(t, err)

	entries := parseWatchLogLines(t, buf)
	e := findWatchLogEntryByMsg(t, entries, "[audit] cla_notify_email")

	assert.Equal(t, "info", e["level"])
	assert.Equal(t, "corp", e["scene"])
	assert.Equal(t, "link1", e["link_id"])
}

// TestAuditLogMsgClaNotifyEmailIndividual verifies that the JSON log line
// emitted on individual CLA change notification has msg="[audit] cla_notify_email"
// (underscore event identifier) with scene="individual".
func TestAuditLogMsgClaNotifyEmailIndividual(t *testing.T) {
	buf, cleanup := initWatchTestLogger(t)
	defer cleanup()

	fw := &fakeEmailWorker{}
	restore := worker.SetEmailWorker(fw)
	defer restore()

	impl := newTestImpl()
	impl.claPlatformURL = testPlatformURL

	link := &repository.LinkCLA{
		Id:  "link1",
		Org: domain.OrgInfo{Alias: "test-org", ProjectURL: "http://project.example.com"},
		Email: domain.EmailInfo{
			Addr:     dp.CreateEmailAddr("from@example.com"),
			Platform: "plat1",
		},
	}
	is := &domain.IndividualSigning{
		Rep: domain.Representative{
			Name:      dp.CreateName("alice"),
			EmailAddr: dp.CreateEmailAddr("alice@example.com"),
		},
		Link:           domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "old-cla-id"}},
		ClaNotifyCount: 3,
	}
	latestCLA := &domain.CLA{Id: "new-cla-id", UpdatedAt: time.Now().Unix()}

	err := impl.handleSendIndividualEmail(link, is, latestCLA)
	require.NoError(t, err)

	entries := parseWatchLogLines(t, buf)
	e := findWatchLogEntryByMsg(t, entries, "[audit] cla_notify_email")

	assert.Equal(t, "info", e["level"])
	assert.Equal(t, "individual", e["scene"])
	assert.Equal(t, "link1", e["link_id"])
}

// fakeCLAConfirmTokenRepo 记录 Add 调用并返回可注入的结果。
type fakeCLAConfirmTokenRepo struct {
	addedLinkIds []string
	addedEmails  []string
	addedClaIds  []string
	addedTTLs    []time.Duration
	token        string
	err          error
}

func (f *fakeCLAConfirmTokenRepo) Add(linkId, email, newClaId string, ttl time.Duration) (string, error) {
	f.addedLinkIds = append(f.addedLinkIds, linkId)
	f.addedEmails = append(f.addedEmails, email)
	f.addedClaIds = append(f.addedClaIds, newClaId)
	f.addedTTLs = append(f.addedTTLs, ttl)

	if f.err != nil {
		return "", f.err
	}

	return f.token, nil
}

func (f *fakeCLAConfirmTokenRepo) Consume(token string) (repository.CLAConfirmTokenPayload, error) {
	return repository.CLAConfirmTokenPayload{}, nil
}

func (f *fakeCLAConfirmTokenRepo) Check(token string) (bool, error) {
	return f.token != "", nil
}

func newIndividualEmailCase() (*notifyAdminWatchImpl, *repository.LinkCLA, *domain.IndividualSigning, *domain.CLA) {
	impl := newTestImpl()
	impl.claPlatformURL = testPlatformURL
	impl.config.SendEmailInterval = 0
	impl.config.CLAConfirmTokenExpiry = 604800

	link := &repository.LinkCLA{
		Id:  "link1",
		Org: domain.OrgInfo{Alias: "test-org", ProjectURL: "http://project.example.com"},
		Email: domain.EmailInfo{
			Addr:     dp.CreateEmailAddr("from@example.com"),
			Platform: "plat1",
		},
	}
	is := &domain.IndividualSigning{
		Rep: domain.Representative{
			Name:      dp.CreateName("alice"),
			EmailAddr: dp.CreateEmailAddr("alice@example.com"),
		},
		Link:           domain.LinkInfo{CLAInfo: domain.CLAInfo{CLAId: "old-cla-id"}},
		ClaNotifyCount: 3,
	}
	latestCLA := &domain.CLA{Id: "new-cla-id", UpdatedAt: time.Now().Unix()}

	return impl, link, is, latestCLA
}

// TestHandleSendIndividualEmailWithConfirmToken 令牌生成成功时，邮件正文应包含
// 一键确认链接（含 token 与有效期）与原验证码签署链接。
func TestHandleSendIndividualEmailWithConfirmToken(t *testing.T) {
	fw := &fakeEmailWorker{}
	restore := worker.SetEmailWorker(fw)
	defer restore()

	impl, link, is, latestCLA := newIndividualEmailCase()
	impl.claConfirmToken = &fakeCLAConfirmTokenRepo{token: "testtoken"}

	if err := impl.handleSendIndividualEmail(link, is, latestCLA); err != nil {
		t.Fatalf(msgUnexpectedErrFmt, err)
	}

	if fw.sendCount != 1 {
		t.Fatalf("expected one email, got %d", fw.sendCount)
	}

	wantTokenParam := "/sign-cla/link1/individual-update?email=alice@example.com&t=testtoken"
	if !strings.Contains(fw.content, wantTokenParam) {
		t.Fatalf("email content should contain sign url with token %q, content:\n%s", wantTokenParam, fw.content)
	}
	if !strings.Contains(fw.content, "one-time use") {
		t.Fatalf("email content should mention one-time use, content:\n%s", fw.content)
	}
	if !strings.Contains(fw.content, "/sign-cla/link1/individual-update?email=alice@example.com") {
		t.Fatalf("email content should still contain the verification-code url, content:\n%s", fw.content)
	}
	if !strings.Contains(fw.content, "verification code") {
		t.Fatalf("email content should mention the fallback, content:\n%s", fw.content)
	}
}

// TestHandleSendIndividualEmailTokenGenFailed 令牌生成失败时降级：邮件仍发送，
// 正文不含一键确认链接，只保留验证码签署链接。
func TestHandleSendIndividualEmailTokenGenFailed(t *testing.T) {
	fw := &fakeEmailWorker{}
	restore := worker.SetEmailWorker(fw)
	defer restore()

	impl, link, is, latestCLA := newIndividualEmailCase()
	impl.claConfirmToken = &fakeCLAConfirmTokenRepo{err: errors.New("redis down")}

	if err := impl.handleSendIndividualEmail(link, is, latestCLA); err != nil {
		t.Fatalf("degraded email sending should still succeed, got: %v", err)
	}

	if fw.sendCount != 1 {
		t.Fatalf("email must still be sent when token generation fails, got %d", fw.sendCount)
	}
	if strings.Contains(fw.content, "&t=") {
		t.Fatalf("degraded email should not carry a token param, content:\n%s", fw.content)
	}
	if !strings.Contains(fw.content, "/sign-cla/link1/individual-update?email=alice@example.com") {
		t.Fatalf("degraded email must contain the verification-code url, content:\n%s", fw.content)
	}
}

// TestGenCLAConfirmURL 校验令牌生成入参（link_id/email/new_cla_id/ttl）与链接拼装。
func TestGenCLAConfirmTokenLink(t *testing.T) {
	impl, link, is, latestCLA := newIndividualEmailCase()
	impl.config.CLAConfirmTokenExpiry = 604800
	impl.claConfirmToken = &fakeCLAConfirmTokenRepo{token: "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}

	token, days := impl.genCLAConfirmToken(link, is, latestCLA)

	if token != "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff" {
		t.Fatalf("unexpected confirm token: %s", token)
	}
	if days != 7 {
		t.Fatalf("valid days = %d, want 7", days)
	}
}

func TestGenCLAConfirmTokenParams(t *testing.T) {
	impl, link, is, latestCLA := newIndividualEmailCase()
	impl.config.CLAConfirmTokenExpiry = 604800
	fake := &fakeCLAConfirmTokenRepo{token: "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}
	impl.claConfirmToken = fake

	impl.genCLAConfirmToken(link, is, latestCLA)

	if len(fake.addedLinkIds) != 1 || fake.addedLinkIds[0] != "link1" {
		t.Fatalf("unexpected link ids: %v", fake.addedLinkIds)
	}
	if len(fake.addedEmails) != 1 || fake.addedEmails[0] != "alice@example.com" {
		t.Fatalf("unexpected emails: %v", fake.addedEmails)
	}
	if len(fake.addedClaIds) != 1 || fake.addedClaIds[0] != "new-cla-id" {
		t.Fatalf("unexpected cla ids: %v", fake.addedClaIds)
	}
	if len(fake.addedTTLs) != 1 || fake.addedTTLs[0] != 604800*time.Second {
		t.Fatalf("unexpected ttls: %v", fake.addedTTLs)
	}
}

// TestGenCLAConfirmURLNilRepo 未注入令牌仓储（nil）时应降级为空链接，不 panic。
func TestGenCLAConfirmTokenNilRepo(t *testing.T) {
	impl, link, is, latestCLA := newIndividualEmailCase()
	impl.claConfirmToken = nil

	token, days := impl.genCLAConfirmToken(link, is, latestCLA)
	if token != "" || days != 0 {
		t.Fatalf("nil repo should degrade to empty token, got (%q, %d)", token, days)
	}
}
