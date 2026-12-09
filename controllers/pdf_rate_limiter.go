package controllers

import (
	"fmt"

	"github.com/opensourceways/obs-sdk/go/log"
)

// pdfRateLimiter limits template PDF requests per client IP within a fixed
// time window, defending the unauthenticated generation endpoint against
// denial-of-service hammering.
type pdfRateLimiter interface {
	// Allow checks and records a template PDF request for the given IP.
	// It returns true when the request is within the allowed quota and
	// false when the quota has been exhausted.
	Allow(ip string) (bool, error)
}

var pdfLimiter pdfRateLimiter

// InitPDFRateLimiter sets the rate limiter used for template PDF requests.
func InitPDFRateLimiter(l pdfRateLimiter) {
	pdfLimiter = l
}

// checkTemplatePDFRateLimit enforces IP-based rate limiting before a template
// PDF is generated. When pdfLimiter is not configured (nil) the check is
// skipped, preserving backward compatibility. When the client IP cannot be
// determined, the limiter fails, or the quota is exhausted, the request is
// rejected with errTooManyRequest.
func (ctl *baseController) checkTemplatePDFRateLimit() *failedApiResult {
	if pdfLimiter == nil {
		return nil
	}

	ip, fr := ctl.getRemoteAddr()
	if fr != nil {
		return fr
	}

	allowed, err := pdfLimiter.Allow(ip)
	if err != nil {
		log.ErrorContext(ctl.Ctx.Request.Context(), "failed to check template pdf rate limit", "error", err)
		return newFailedApiResult(400, errTooManyRequest, fmt.Errorf("template pdf rate limit check failed"))
	}

	if !allowed {
		return newFailedApiResult(400, errTooManyRequest, fmt.Errorf("too many template pdf requests"))
	}

	return nil
}
