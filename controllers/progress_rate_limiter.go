package controllers

var progressLimiter ipRateLimiter

// InitProgressRateLimiter sets the rate limiter used for corp signing
// progress queries. Passing nil disables the check.
func InitProgressRateLimiter(l ipRateLimiter) {
	progressLimiter = l
}

// checkProgressRateLimit enforces IP-based rate limiting before a progress
// query runs, defending the public progress-by-email endpoint against
// email-enumeration and denial-of-service attacks.
func (ctl *baseController) checkProgressRateLimit() *failedApiResult {
	return ctl.checkIPRateLimit(progressLimiter, "progress")
}
