package controllers

var pdfLimiter ipRateLimiter

// InitPDFRateLimiter sets the rate limiter used for template PDF requests.
func InitPDFRateLimiter(l ipRateLimiter) {
	pdfLimiter = l
}

// checkTemplatePDFRateLimit enforces IP-based rate limiting before a
// template PDF is generated on the unauthenticated export endpoint.
func (ctl *baseController) checkTemplatePDFRateLimit() *failedApiResult {
	return ctl.checkIPRateLimit(pdfLimiter, "template pdf")
}
