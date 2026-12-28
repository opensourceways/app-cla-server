package controllers

import (
	"fmt"

	"github.com/opensourceways/obs-sdk/go/log"
)

// ipRateLimiter limits requests per client IP within a fixed time window.
// It is the shared contract behind the verification-code, template-PDF and
// corp-signing-progress limiters, all backed by the same
// ipratelimitimpl implementation with different key prefixes.
type ipRateLimiter interface {
	// Allow checks and records a request for the given IP. It returns
	// true when the request is within the allowed quota and false when
	// the quota has been exhausted.
	Allow(ip string) (bool, error)
}

// checkIPRateLimit enforces per-IP rate limiting for the given limiter and
// scene. When the limiter is not configured (nil) the check is skipped,
// preserving backward compatibility. When the client IP cannot be
// determined, the limiter fails, or the quota is exhausted, the request is
// rejected with errTooManyRequest.
func (ctl *baseController) checkIPRateLimit(l ipRateLimiter, scene string) *failedApiResult {
	if l == nil {
		return nil
	}

	ip, fr := ctl.getRemoteAddr()
	if fr != nil {
		return fr
	}

	allowed, err := l.Allow(ip)
	if err != nil {
		log.ErrorContext(ctl.Ctx.Request.Context(), "failed to check ip rate limit",
			"scene", scene, "error", err)
		return newFailedApiResult(400, errTooManyRequest, fmt.Errorf("rate limit check failed"))
	}

	if !allowed {
		return newFailedApiResult(400, errTooManyRequest, fmt.Errorf("too many %s requests", scene))
	}

	return nil
}
