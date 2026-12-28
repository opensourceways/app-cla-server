package controllers

var vcLimiter ipRateLimiter

// InitVCRateLimiter sets the rate limiter used for verification-code requests.
func InitVCRateLimiter(l ipRateLimiter) {
	vcLimiter = l
}

// checkVCRateLimit enforces IP-based rate limiting before a verification
// code is generated and sent.
func (ctl *baseController) checkVCRateLimit() *failedApiResult {
	return ctl.checkIPRateLimit(vcLimiter, "verification code")
}
