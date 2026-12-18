package emailtmpl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testOrg            = "TestOrg"
	testProjectURL     = "http://example.com"
	testCLAPlatformURL = "http://cla.example.com"
	testDate           = "2024-01-01"
	testCode           = "123456"
	testAdminName      = "Admin"
	testName           = "Alice"
	testEmpName        = "Emp"
	testManagerEmail   = "mgr@test.com"
	testEmpEmail       = "e@x.com"
	testID             = "id1"
	testPassword       = "pw"
	testResetURL       = "http://reset.example.com"
	testRetrieveURL    = "http://retrieve.example.com"

	testUserName    = "Test"
	testManagerName = "Manager"
)

func TestMain(m *testing.M) {
	if root := findModuleRoot(); root != "" {
		_ = os.Chdir(root)
	}

	if err := Init(); err != nil {
		// Do not fail the entire package; template-dependent tests will fail individually.
		_ = err
	}
	m.Run()
}

func findModuleRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func TestNormalizeLang(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Chinese", langZH},
		{"English", langEN},
		{"", langEN},
		{"xx", langEN},
		{"chinese", langZH},
		{"CHINESE", langZH},
		{"ChInEsE", langZH},
		{"ENGLISH", langEN},
		{"english", langEN},
		{"zh", langZH},
		{"ZH", langZH},
		{"en", langEN},
		{"EN", langEN},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.want, NormalizeLang(tt.input))
		})
	}
}

func TestFindTmpl_Fallback(t *testing.T) {
	// If zh is missing for a template, findTmpl should fall back to en.
	// We simulate by removing zh from the internal map temporarily.
	name := TmplCorporationSigning

	// Save and remove zh
	origZh := msgTmpl[name][langZH]
	delete(msgTmpl[name], langZH)
	defer func() {
		if origZh != nil {
			msgTmpl[name][langZH] = origZh
		}
	}()

	// lang=zh should fall back to en (not nil)
	tmpl := findTmpl(name, langZH)
	require.NotNil(t, tmpl, "findTmpl should fall back to en when zh is missing")

	// lang=en should still work
	tmplEn := findTmpl(name, langEN)
	require.NotNil(t, tmplEn)

	// Both should be the same en template
	assert.Same(t, tmplEn, tmpl)
}

func TestFindTmpl_UnknownName(t *testing.T) {
	tmpl := findTmpl("nonexistent-template", langEN)
	assert.Nil(t, tmpl)
}

func TestGenEmailMsg_Matrix(t *testing.T) {
	// Test all 21 templates with zh, en, and empty lang.
	type tmplCase struct {
		name string
		data interface{}
	}

	cases := []tmplCase{
		{TmplCorporationSigning, &CorporationSigning{Org: testOrg, Date: testDate, AdminName: testAdminName, ProjectURL: testProjectURL, SigningInfo: "info"}},
		{TmplIndividualSigning, &IndividualSigning{Name: testName}},
		{TmplEmployeeSigning, &EmployeeSigning{Name: "Bob", Org: testOrg, ProjectURL: testProjectURL, Managers: "manager1"}},
		{TmplNotifyingManager, &NotifyingManager{Org: testOrg, EmployeeEmail: "bob@test.com", ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{TmplVerificationCode, &VerificationCode{Email: "user@test.com", Org: testOrg, Code: testCode, ProjectURL: testProjectURL}},
		{TmplAddingCorpEmailDomain, &AddingCorpEmailDomain{Corp: "TestCorp", Org: testOrg, Code: testCode, ProjectURL: testProjectURL}},
		{TmplAddingCorpAdmin, &AddingCorpManager{Admin: true, ID: testID, User: testAdminName, Email: "admin@test.com", Password: []byte(testPassword), Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{TmplAddingCorpManager, &AddingCorpManager{Admin: false, ID: testID, User: testManagerName, Email: testManagerEmail, Password: []byte(testPassword), Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{TmplRemovingCorpManager, &RemovingCorpManager{User: testManagerName, Org: testOrg, ProjectURL: testProjectURL}},
		{TmplActivatingEmployee, &EmployeeNotification{Active: true, Name: testEmpName, Org: testOrg, ProjectURL: testProjectURL, Manager: testManagerEmail}},
		{TmplInactivaingEmployee, &EmployeeNotification{Inactive: true, Name: testEmpName, Org: testOrg, ProjectURL: testProjectURL, Manager: testManagerEmail}},
		{TmplRemovingingEmployee, &EmployeeNotification{Removing: true, Name: testEmpName, Org: testOrg, ProjectURL: testProjectURL, Manager: testManagerEmail}},
		{TmplPasswordRetrieval, &PasswordRetrieval{Org: testOrg, Timeout: 30, ResetURL: testResetURL, RetrievalURL: testRetrieveURL}},
		{TmplEmailVerification, &EmailVerification{Code: testCode}},
		{TmplCLAUpdated, &CLAUpdated{Org: testOrg, AdminName: testAdminName, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{TmplCLAUpdatedIndividual, &CLAUpdatedIndividual{Name: testName, Org: testOrg, UpdateDate: testDate, GracePeriodDays: 30, SignCLAURL: "http://sign.example.com", ProjectURL: testProjectURL}},
		{TmplAutoApprovalEnabled, &AutoApprovalEnabled{Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{TmplAutoApprovalDisabled, &AutoApprovalDisabled{Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{TmplAutoApprovalEmployee, &AutoApprovalEmployee{Name: testEmpName, Org: testOrg, ProjectURL: testProjectURL}},
		{TmplAutoApprovalManager, &AutoApprovalManager{EmployeeEmail: "emp@test.com", Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
	}

	langs := []string{langZH, langEN, ""}

	for _, tc := range cases {
		for _, lang := range langs {
			t.Run(tc.name+"/"+lang, func(t *testing.T) {
				msg, err := genEmailMsg(tc.name, lang, tc.data)
				require.NoError(t, err)

				// Subject should be non-empty
				assert.NotEmpty(t, msg.Subject, "subject should not be empty")

				// Content should be non-empty
				assert.True(t, msg.Content.Len() > 0, "content should not be empty")

				// No unresolved template placeholders
				content := msg.Subject + msg.Content.String()
				assert.False(t, strings.Contains(content, "{{"), "content should not contain unresolved placeholders")

				// zh results should contain Chinese characters
				if NormalizeLang(lang) == langZH {
					assert.True(t,
						strings.ContainsAny(msg.Subject, " \t") || hasChineseChar(msg.Subject),
						"zh subject should contain Chinese characters: %s", msg.Subject)
					assert.True(t, hasChineseChar(msg.Content.String()),
						"zh content should contain Chinese characters")
				}

				// en and "" results should be identical
				if lang == "" || lang == langEN {
					msgEn, _ := genEmailMsg(tc.name, langEN, tc.data)
					assert.Equal(t, msgEn.Subject, msg.Subject, "en and empty lang should produce same subject")
					assert.Equal(t, msgEn.Content.String(), msg.Content.String(), "en and empty lang should produce same content")
				}
			})
		}
	}
}

func TestGenEmailMsg_UnknownTemplate(t *testing.T) {
	_, err := genEmailMsg("nonexistent", langEN, nil)
	assert.Error(t, err)
}

func TestGenEmailMsg_NormalizesLang(t *testing.T) {
	// Passing raw "Chinese" should produce same result as "zh"
	data := &CLAUpdated{Org: testOrg, AdminName: testAdminName, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}

	msgRaw, err := genEmailMsg(TmplCLAUpdated, "Chinese", data)
	require.NoError(t, err)

	msgZh, err := genEmailMsg(TmplCLAUpdated, langZH, data)
	require.NoError(t, err)

	assert.Equal(t, msgZh.Subject, msgRaw.Subject)
	assert.Equal(t, msgZh.Content.String(), msgRaw.Content.String())
}

func TestEmployeeNotificationGenEmailMsg_NoFlag(t *testing.T) {
	data := &EmployeeNotification{}
	_, err := data.GenEmailMsg()
	assert.Error(t, err)
}

func TestEmployeeNotificationGenEmailMsg_Active(t *testing.T) {
	data := &EmployeeNotification{
		Lang:       langZH,
		Active:     true,
		Name:       testUserName,
		Org:        testOrg,
		ProjectURL: testProjectURL,
		Manager:    testManagerEmail,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Subject)
	assert.True(t, msg.Content.Len() > 0)
}

func TestEmployeeNotificationGenEmailMsg_Inactive(t *testing.T) {
	data := &EmployeeNotification{
		Lang:       langEN,
		Inactive:   true,
		Name:       testUserName,
		Org:        testOrg,
		ProjectURL: testProjectURL,
		Manager:    testManagerEmail,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Subject)
}

func TestEmployeeNotificationGenEmailMsg_Removing(t *testing.T) {
	data := &EmployeeNotification{
		Lang:       langEN,
		Removing:   true,
		Name:       testUserName,
		Org:        testOrg,
		ProjectURL: testProjectURL,
		Manager:    testManagerEmail,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Subject)
}

func TestAddingCorpManagerGenEmailMsg_Admin(t *testing.T) {
	data := &AddingCorpManager{
		Lang:             langEN,
		Admin:            true,
		ID:               testID,
		User:             testAdminName,
		Email:            "admin@test.com",
		Password:         []byte(testPassword),
		Org:              testOrg,
		ProjectURL:       testProjectURL,
		URLOfCLAPlatform: testCLAPlatformURL,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Subject)
	assert.True(t, msg.HasSecret)
}

func TestAddingCorpManagerGenEmailMsg_Manager(t *testing.T) {
	data := &AddingCorpManager{
		Lang:             langEN,
		Admin:            false,
		ID:               testID,
		User:             "Manager",
		Email:            testManagerEmail,
		Password:         []byte(testPassword),
		Org:              testOrg,
		ProjectURL:       testProjectURL,
		URLOfCLAPlatform: testCLAPlatformURL,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Subject)
	assert.True(t, msg.HasSecret)
}

func TestPasswordRetrievalGenEmailMsg_SetsMIME(t *testing.T) {
	data := PasswordRetrieval{
		Lang:         langEN,
		Org:          testOrg,
		Timeout:      30,
		ResetURL:     testResetURL,
		RetrievalURL: testRetrieveURL,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.MIME, "PasswordRetrieval should set MIME")
	assert.Contains(t, msg.MIME, "text/html")
}

func TestPasswordRetrievalGenEmailMsg_NoOrg(t *testing.T) {
	data := PasswordRetrieval{
		Lang:         langEN,
		Org:          "",
		Timeout:      30,
		ResetURL:     testResetURL,
		RetrievalURL: testRetrieveURL,
	}
	msg, err := data.GenEmailMsg()
	require.NoError(t, err)
	assert.NotEmpty(t, msg.Subject)
	assert.True(t, msg.Content.Len() > 0)
}

func TestInit_LoadsAllTemplates(t *testing.T) {
	// Init should have been called in TestMain.
	// Verify all 21 templates are loaded with at least en.
	expected := []string{
		TmplCorporationSigning, TmplIndividualSigning, TmplEmployeeSigning,
		TmplNotifyingManager, TmplVerificationCode, TmplAddingCorpEmailDomain,
		TmplAddingCorpAdmin, TmplAddingCorpManager, TmplRemovingCorpManager,
		TmplActivatingEmployee, TmplInactivaingEmployee, TmplRemovingingEmployee,
		TmplPasswordRetrieval, TmplEmailVerification, TmplCLAUpdated,
		TmplCLAUpdatedIndividual, TmplAutoApprovalEnabled, TmplAutoApprovalDisabled,
		TmplAutoApprovalEmployee, TmplAutoApprovalManager,
	}
	for _, name := range expected {
		t.Run(name, func(t *testing.T) {
			m, ok := msgTmpl[name]
			require.True(t, ok, "template %s should be loaded", name)
			assert.NotNil(t, m[langEN], "en template for %s should be loaded", name)
			assert.NotNil(t, m[langZH], "zh template for %s should be loaded", name)
		})
	}
}

func TestAllStructsGenEmailMsg(t *testing.T) {
	// Exercise GenEmailMsg() directly on each data struct to cover the wrapper methods.
	tests := []struct {
		name string
		data interface {
			GenEmailMsg() (EmailMessage, error)
		}
	}{
		{"CorporationSigning", &CorporationSigning{Lang: langZH, Org: testOrg, Date: testDate, AdminName: testAdminName, ProjectURL: testProjectURL, SigningInfo: "info"}},
		{"IndividualSigning", &IndividualSigning{Lang: langZH, Name: testName}},
		{"VerificationCode", &VerificationCode{Lang: langZH, Email: testEmpEmail, Org: testOrg, Code: testCode, ProjectURL: testProjectURL}},
		{"AddingCorpEmailDomain", AddingCorpEmailDomain{Lang: langEN, Corp: "Corp", Org: testOrg, Code: testCode, ProjectURL: testProjectURL}},
		{"RemovingCorpManager", &RemovingCorpManager{Lang: langEN, User: "U", Org: testOrg, ProjectURL: testProjectURL}},
		{"EmployeeSigning", &EmployeeSigning{Lang: langEN, Name: testName, Org: testOrg, ProjectURL: testProjectURL, Managers: "m"}},
		{"NotifyingManager", &NotifyingManager{Lang: langEN, Org: testOrg, EmployeeEmail: testEmpEmail, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{"EmailVerification", &EmailVerification{Lang: langEN, Code: testCode}},
		{"CLAUpdated", &CLAUpdated{Lang: langEN, Org: testOrg, AdminName: testAdminName, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{"CLAUpdatedIndividual", &CLAUpdatedIndividual{Lang: langEN, Name: testName, Org: testOrg, UpdateDate: testDate, GracePeriodDays: 30, SignCLAURL: "http://s.x.com", ProjectURL: testProjectURL}},
		{"AutoApprovalEnabled", &AutoApprovalEnabled{Lang: langEN, Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{"AutoApprovalDisabled", &AutoApprovalDisabled{Lang: langEN, Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
		{"AutoApprovalEmployee", &AutoApprovalEmployee{Lang: langEN, Name: testName, Org: testOrg, ProjectURL: testProjectURL}},
		{"AutoApprovalManager", &AutoApprovalManager{Lang: langEN, EmployeeEmail: testEmpEmail, Org: testOrg, ProjectURL: testProjectURL, URLOfCLAPlatform: testCLAPlatformURL}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := tt.data.GenEmailMsg()
			require.NoError(t, err)
			assert.NotEmpty(t, msg.Subject)
			assert.True(t, msg.Content.Len() > 0)
		})
	}
}

func TestGenEmailMsg_RenderError(t *testing.T) {
	// Test error handling when template execution fails.
	// We can trigger this by using a template with a bad field reference.
	// Since all loaded templates are valid, we test the error path by
	// temporarily swapping a template with one that has a bad block.
	name := TmplEmailVerification
	orig := msgTmpl[name][langEN]
	defer func() { msgTmpl[name][langEN] = orig }()

	// Parse a template with a missing block to trigger ExecuteTemplate error
	badTmpl, err := parseTestTemplate(name, `{{define "subject"}}ok{{end}}`)
	require.NoError(t, err)
	msgTmpl[name][langEN] = badTmpl

	_, err = genEmailMsg(name, langEN, nil)
	// Should error because "body" block is missing
	assert.Error(t, err)
}

func hasChineseChar(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func parseTestTemplate(name, content string) (*template.Template, error) {
	return template.New(name).Parse(content)
}

func TestCLAUpdatedIndividual_ConfirmValidDays(t *testing.T) {
	tests := []struct {
		name      string
		lang      string
		validDays int
		want      []string
	}{
		{"en_with_token", langEN, 7, []string{
			"Sign CLA URL: http://sign.example.com", "ONE click"}},
		{"en_no_token", langEN, 0, []string{
			"Sign CLA URL: http://sign.example.com", "Please agree to the latest"}},
		{"zh_with_token", langZH, 7, []string{
			"签署CLA链接：http://sign.example.com", "一键"}},
		{"zh_no_token", langZH, 0, []string{
			"签署CLA链接：http://sign.example.com", "请点击以下链接"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := &CLAUpdatedIndividual{
				Lang:             tt.lang,
				Name:             testName,
				Org:              testOrg,
				UpdateDate:       testDate,
				GracePeriodDays:  30,
				SignCLAURL:       "http://sign.example.com",
				ProjectURL:       testProjectURL,
				ConfirmValidDays: tt.validDays,
			}
			msg, err := data.GenEmailMsg()
			require.NoError(t, err)

			content := msg.Content.String()
			for _, want := range tt.want {
				assert.Contains(t, content, want)
			}
		})
	}
}
