package controllers

import (
	"errors"
	"net/http"
	"testing"
)

type mockProgressRateLimiter struct {
	allowResult bool
	allowErr    error
	called      bool
	calledIP    string
}

func (m *mockProgressRateLimiter) Allow(ip string) (bool, error) {
	m.called = true
	m.calledIP = ip
	return m.allowResult, m.allowErr
}

const msgErrCodeFmt = "errCode: got %q, want %q"

func TestCheckProgressRateLimitNilLimiter(t *testing.T) {
	orig := progressLimiter
	progressLimiter = nil
	defer func() { progressLimiter = orig }()

	ctl := newBaseControllerWithIP("1.2.3.4")
	fr := ctl.checkProgressRateLimit()
	if fr != nil {
		t.Errorf("expected nil when progressLimiter is nil, got %v", fr)
	}
}

func TestCheckProgressRateLimitAllowed(t *testing.T) {
	orig := progressLimiter
	defer func() { progressLimiter = orig }()

	mock := &mockProgressRateLimiter{allowResult: true}
	progressLimiter = mock

	ctl := newBaseControllerWithIP("10.0.0.1")
	fr := ctl.checkProgressRateLimit()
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

func TestCheckProgressRateLimitDenied(t *testing.T) {
	orig := progressLimiter
	defer func() { progressLimiter = orig }()

	mock := &mockProgressRateLimiter{allowResult: false}
	progressLimiter = mock

	ctl := newBaseControllerWithIP("10.0.0.2")
	fr := ctl.checkProgressRateLimit()
	if fr == nil {
		t.Fatal("expected failed result when denied")
	}
	if fr.errCode != errTooManyRequest {
		t.Errorf(msgErrCodeFmt, fr.errCode, errTooManyRequest)
	}
	if fr.statusCode != 400 {
		t.Errorf("statusCode: got %d, want 400", fr.statusCode)
	}
}

func TestCheckProgressRateLimitLimiterError(t *testing.T) {
	orig := progressLimiter
	defer func() { progressLimiter = orig }()

	mock := &mockProgressRateLimiter{allowErr: errors.New("redis down")}
	progressLimiter = mock

	ctl := newBaseControllerWithIP("10.0.0.3")
	fr := ctl.checkProgressRateLimit()
	if fr == nil {
		t.Fatal("expected failed result when limiter errors (fail-closed)")
	}
	if fr.errCode != errTooManyRequest {
		t.Errorf(msgErrCodeFmt, fr.errCode, errTooManyRequest)
	}
}

func TestCheckProgressRateLimitNoIPHeader(t *testing.T) {
	orig := progressLimiter
	defer func() { progressLimiter = orig }()

	mock := &mockProgressRateLimiter{allowResult: true}
	progressLimiter = mock

	ctl := newBaseControllerWithIP("")
	fr := ctl.checkProgressRateLimit()
	if fr == nil {
		t.Fatal("expected failed result when IP cannot be fetched")
	}
	if fr.errCode != errCanNotFetchClientIP {
		t.Errorf(msgErrCodeFmt, fr.errCode, errCanNotFetchClientIP)
	}
	if mock.called {
		t.Error("Allow should not be called when IP is missing")
	}
}

// TestCheckProgressRateLimitGetRequest confirms the limiter works with a GET
// request (the progress endpoint is GET-only).
func TestCheckProgressRateLimitGetRequest(t *testing.T) {
	orig := progressLimiter
	defer func() { progressLimiter = orig }()

	mock := &mockProgressRateLimiter{allowResult: true}
	progressLimiter = mock

	ctx := newBaseControllerWithIP("10.0.0.4").Ctx
	ctx.Request.Method = http.MethodGet

	ctl := &baseController{}
	ctl.Ctx = ctx
	ctl.Data = map[interface{}]interface{}{}

	fr := ctl.checkProgressRateLimit()
	if fr != nil {
		t.Errorf("expected nil when allowed, got %v", fr)
	}
	if !mock.called {
		t.Error("expected Allow to be called")
	}
}
