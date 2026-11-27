package frontend

const MemberMessageSourceError MemberMessageOutcome = "SOURCE_ERROR"

// A real caught source error keeps its original INFO and placement, never a
// normal SQL receipt. The service still returns its actual non-nil cause.
type MemberMessageDiagnostic struct {
	Operation, Info, HTML, Placement string
	RetryForbidden                   bool
	Continue                         *MemberMessageLink
}
