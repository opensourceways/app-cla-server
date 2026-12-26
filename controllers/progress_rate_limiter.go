package controllers

import (
	"fmt"

	"github.com/opensourceways/obs-sdk/go/log"
)

// progressRateLimiter limits unauthenticated corp signing progress queries
// per client IP within a fixed time window, defending the public
// progress-by-email endpoint against email-enumeration and denial-of-service
// attacks.
type progressRateLimiter interface {
	// Allow checks and records a progress query for the given IP.
	// It returns true when the request is within the allowed quota and
	// false when the quota has been exhausted.
	Allow(ip string) (bool, error)
}

var progressLimiter progressRateLimiter

// InitProgressRateLimiter sets the rate limiter used for corp signing
// progress queries. Passing nil disables the check.
func InitProgressRateLimiter(l progressRateLimiter) {
	progressLimiter = l
}

// checkProgressRateLimit enforces IP-based rate limiting before a progress
// query runs. When progressLimiter is not configured (nil) the check is
// skipped, preserving backward compatibility. When the client IP cannot be
// determined, the limiter returns an error, or the quota is exhausted, the
// request is rejected with errTooManyRequest (fail-closed, matching the VC
// and PDF limiters).
func (ctl *baseController) checkProgressRateLimit() *failedApiResult {
	if progressLimiter == nil {
		return nil
	}

	ip, fr := ctl.getRemoteAddr()
	if fr != nil {
		return fr
	}

	allowed, err := progressLimiter.Allow(ip)
	if err != nil {
		log.ErrorContext(ctl.Ctx.Request.Context(), "failed to check progress rate limit", "error", err)
		return newFailedApiResult(400, errTooManyRequest, fmt.Errorf("progress rate limit check failed"))
	}

	if !allowed {
		return newFailedApiResult(400, errTooManyRequest, fmt.Errorf("too many progress requests"))
	}

	return nil
}
