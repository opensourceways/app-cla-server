package controllers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/opensourceways/obs-sdk/go/sdkctx"
)

type mockIPRateLimiter struct {
	allowResult bool
	allowErr    error
	called      bool
	calledIP    string
}

func (m *mockIPRateLimiter) Allow(ip string) (bool, error) {
	m.called = true
	m.calledIP = ip
	return m.allowResult, m.allowErr
}

const (
	msgErrCodeFmt = "errCode: got %q, want %q"

	testProgressQueryURL = "/v1/progress/a@b.com"
)

func newBaseControllerWithIP(method, url, ip string) *baseController {
	ctx := beecontext.NewContext()

	recorder := httptest.NewRecorder()
	r := httptest.NewRequest(method, url, nil)
	inner := sdkctx.WithRequestID(context.Background(), "req-test")
	r = r.WithContext(inner)

	if ip != "" {
		r.Header.Set("x-forwarded-for", ip)
	}

	ctx.Request = r
	ctx.ResponseWriter = &beecontext.Response{
		ResponseWriter: recorder,
	}
	ctx.Input.Reset(ctx)
	ctx.Output.Context = ctx

	ctl := &baseController{}
	ctl.Ctx = ctx
	ctl.Data = map[interface{}]interface{}{}

	return ctl
}

func TestCheckIPRateLimitNilLimiter(t *testing.T) {
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "1.2.3.4")

	fr := ctl.checkIPRateLimit(nil, "progress")
	if fr != nil {
		t.Errorf("expected nil when limiter is nil, got %v", fr)
	}
}

func TestCheckIPRateLimitAllowed(t *testing.T) {
	mock := &mockIPRateLimiter{allowResult: true}
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "10.0.0.1")

	fr := ctl.checkIPRateLimit(mock, "progress")
	if fr != nil {
		t.Errorf("expected nil when allowed, got %v", fr)
	}
	if !mock.called {
		t.Error("expected Allow to be called")
	}
	if mock.calledIP != "10.0.0.1" {
		t.Errorf("expected IP 10.0.0.1, got %s", mock.calledIP)
	}
}

func TestCheckIPRateLimitDenied(t *testing.T) {
	mock := &mockIPRateLimiter{allowResult: false}
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "10.0.0.2")

	fr := ctl.checkIPRateLimit(mock, "progress")
	if fr == nil {
		t.Fatal("expected failed result when denied, got nil")
	}
	if fr.errCode != errTooManyRequest {
		t.Errorf(msgErrCodeFmt, fr.errCode, errTooManyRequest)
	}
	if fr.statusCode != 400 {
		t.Errorf("statusCode: got %d, want 400", fr.statusCode)
	}
}

func TestCheckIPRateLimitLimiterError(t *testing.T) {
	mock := &mockIPRateLimiter{allowErr: errors.New("redis down")}
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "10.0.0.3")

	fr := ctl.checkIPRateLimit(mock, "progress")
	if fr == nil {
		t.Fatal("expected failed result on limiter error, got nil")
	}
	if fr.errCode != errTooManyRequest {
		t.Errorf(msgErrCodeFmt, fr.errCode, errTooManyRequest)
	}
}

func TestCheckIPRateLimitNoIPHeader(t *testing.T) {
	mock := &mockIPRateLimiter{allowResult: true}
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "")

	fr := ctl.checkIPRateLimit(mock, "progress")
	if fr == nil {
		t.Fatal("expected failed result when client IP is missing, got nil")
	}
	if mock.called {
		t.Error("Allow should not be called without a client IP")
	}
}

func TestCheckIPRateLimitGetRequest(t *testing.T) {
	mock := &mockIPRateLimiter{allowResult: true}
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "10.0.0.4")

	fr := ctl.checkIPRateLimit(mock, "progress")
	if fr != nil {
		t.Errorf("expected nil when allowed, got %v", fr)
	}
	if !mock.called {
		t.Error("expected Allow to be called")
	}
}

func TestCheckSceneWrappersUseSharedCore(t *testing.T) {
	origVC, origPDF, origProgress := vcLimiter, pdfLimiter, progressLimiter
	defer func() {
		vcLimiter, pdfLimiter, progressLimiter = origVC, origPDF, origProgress
	}()

	// progress wrapper rejects when the shared limiter denies
	progressLimiter = &mockIPRateLimiter{allowResult: false}
	ctl := newBaseControllerWithIP(http.MethodGet, testProgressQueryURL, "10.0.0.5")
	if fr := ctl.checkProgressRateLimit(); fr == nil {
		t.Error("progress wrapper should reject when denied")
	}

	// template pdf wrapper skips when its limiter is nil
	pdfLimiter = nil
	if fr := ctl.checkTemplatePDFRateLimit(); fr != nil {
		t.Errorf("pdf wrapper should skip when limiter is nil, got %v", fr)
	}

	// vc wrapper passes through to the shared limiter
	vcMock := &mockIPRateLimiter{allowResult: true}
	vcLimiter = vcMock
	ctl2 := newBaseControllerWithIP(http.MethodPost, "/v1/link/abc/code", "10.0.0.6")
	if fr := ctl2.checkVCRateLimit(); fr != nil {
		t.Errorf("vc wrapper should allow, got %v", fr)
	}
	if !vcMock.called {
		t.Error("vc wrapper should call the shared limiter")
	}
}
