package controllers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/stretchr/testify/assert"
)

const (
	routePatternList     = "/:link_id"
	routePatternTemplate = "/:link_id/:id/template"
)

func newCLAController(method, pattern string) *CLAController {
	ctx := beecontext.NewContext()

	recorder := httptest.NewRecorder()
	r := httptest.NewRequest(method, "/v1/cla/link1", nil)

	ctx.Request = r
	ctx.ResponseWriter = &beecontext.Response{
		ResponseWriter: recorder,
	}
	ctx.Input.Reset(ctx)
	ctx.Output.Context = ctx

	ctl := &CLAController{}
	ctl.Ctx = ctx
	ctl.Data = map[interface{}]interface{}{
		"RouterPattern": pattern,
	}

	return ctl
}

func TestCLAControllerShouldSkipPermission(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		pattern  string
		expected bool
	}{
		{"List GET /:link_id", http.MethodGet, routePatternList, false},
		{"DownloadPDF GET /:link_id/:id", http.MethodGet, "/:link_id/:id", true},
		{"TemplatePDF GET /:link_id/:id/template", http.MethodGet, routePatternTemplate, true},
		{"DownloadDiffPDF GET /individual/diff/:link_id/:email", http.MethodGet, "/individual/diff/:link_id/:email", true},
		{"Add POST /:link_id", http.MethodPost, routePatternList, false},
		{"Update PUT /:link_id", http.MethodPut, routePatternList, false},
		{"Delete DELETE /:link_id/:id", http.MethodDelete, "/:link_id/:id", false},
		{"DiffPreview POST /:link_id/diff-preview", http.MethodPost, "/:link_id/diff-preview", false},
		{"PreviewPDF GET /:link_id/:id/preview", http.MethodGet, "/:link_id/:id/preview", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctl := newCLAController(tt.method, tt.pattern)
			assert.Equal(t, tt.expected, ctl.shouldSkipPermission())
		})
	}
}

func TestTokenPayloadNoAccessControllerReturns500(t *testing.T) {
	ctl := newCLAController(http.MethodGet, routePatternTemplate)
	ctl.Data = map[interface{}]interface{}{}

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()

	assert.Nil(t, pl)
	assert.NotNil(t, fr)
	assert.Equal(t, 500, fr.statusCode)
	assert.Equal(t, errSystemError, fr.errCode)
}

func TestTokenPayloadWithAccessControllerSucceeds(t *testing.T) {
	ctl := newCLAController(http.MethodGet, routePatternTemplate)
	ctl.Data[apiAccessController] = accessController{
		RemoteAddr: "1.2.3.4",
		Permission: PermissionOwnerOfOrg,
		Payload:    &acForCorpManagerPayload{UserId: "admin1", LinkID: "link1"},
	}

	pl, fr := ctl.tokenPayloadBasedOnCorpManager()

	assert.NotNil(t, pl)
	assert.Nil(t, fr)
	assert.Equal(t, "admin1", pl.UserId)
	assert.Equal(t, "link1", pl.LinkID)
}

func TestPreviewFileServesInline(t *testing.T) {
	ctl := newCLAController(http.MethodGet, "/:link_id/:id/preview")

	file := t.TempDir() + "/preview.pdf"
	content := []byte("%PDF-1.4 fake cla pdf")
	assert.NoError(t, os.WriteFile(file, content, 0o600))

	ctl.previewFile(file)

	rec := ctl.Ctx.ResponseWriter.ResponseWriter.(*httptest.ResponseRecorder)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/pdf", rec.Header().Get("Content-Type"))
	assert.Empty(t, rec.Header().Get("Content-Disposition"))
	assert.Equal(t, content, rec.Body.Bytes())
}
