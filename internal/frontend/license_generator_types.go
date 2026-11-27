package frontend

import (
	"context"
	"net/http"
)

const (
	LicenseGeneratorPath           = "/sms.html"
	LicenseGeneratorStylesheetPath = "/Template/unified/kelin-license-generator.css"
	LicenseGeneratorScriptPath     = "/Template/unified/kelin-license-generator.js"
	LicenseGeneratorAssetVersion   = "20261119-original-license-v1"
)

type LicenseGeneratorOutcome string

const (
	LicenseGeneratorForm      LicenseGeneratorOutcome = "FORM"
	LicenseGeneratorGenerated LicenseGeneratorOutcome = "GENERATED"
	LicenseGeneratorWarning   LicenseGeneratorOutcome = "WARNING"
	LicenseGeneratorError     LicenseGeneratorOutcome = "ERROR"
)

// This independent original document has no selected-site header/footer.
// Values, counts, IP and all generation/admission decisions come from Go.
type LicenseGeneratorStats struct {
	GenerationCount, CurrentIP string
}

type LicenseGeneratorFormDisplay struct {
	ActionURL, Domain, Version, MachineCode, LicenseID string
	// Preserve the original hidden copy source, including redisplayed state.
	// The service must never trust this submitted field as a generated receipt.
	GeneratedLicense string
}

type LicenseGeneratorReceipt struct {
	Domain, MachineCode, Version, LicenseID, License string
	// The provider supplies the original CLR UTF-16 string length.
	Length int
}

type LicenseGeneratorView struct {
	Outcome LicenseGeneratorOutcome
	Stats   LicenseGeneratorStats
	Form    LicenseGeneratorFormDisplay
	Message string
	Receipt *LicenseGeneratorReceipt
}

type LicenseGeneratorResult struct {
	Status     int
	View       LicenseGeneratorView
	SetCookies []string
}

// Admission, raw request parsing, original Trim/validation order, password
// checks, default IDs, cryptography, logging and counters are backend-owned.
// Authorization passwords and private cryptographic constants are never view fields.
type LicenseGeneratorPageService interface {
	LoadLicenseGeneratorPage(context.Context, *http.Request) (LicenseGeneratorResult, error)
}
