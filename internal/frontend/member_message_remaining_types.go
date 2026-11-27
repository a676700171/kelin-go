package frontend

const (
	MemberMessagePasswordRequired MemberMessageOutcome = "PASSWORD_REQUIRED"
	MemberMessagePasswordRejected MemberMessageOutcome = "PASSWORD_REJECTED"
	MemberMessageTaskCompleted    MemberMessageOutcome = "TASK_COMPLETED"
	MemberMessageNoop             MemberMessageOutcome = "NOOP"
)

// Terminal records original acknowledged no-command and completed-task branches,
// not a fabricated ordinary SQL receipt. The backend owns all four facts.
type MemberMessageTerminal struct {
	Operation, Message                                                 string
	NoopAcknowledged, TaskCompleted, WriteConfirmed, ReadbackConfirmed bool
	Continue                                                           *MemberMessageLink
}

type MemberMessagePagination struct {
	Mode, Page, Pages, Total string
	Links                    []MemberMessagePageLink
	Jump                     *MemberMessagePageJump
}

type MemberMessagePageLink struct {
	MemberMessageLink
	Current bool
	Kind    string
}

type MemberMessagePageJump struct {
	ActionURL, Value string
	HiddenFields     []NativeHiddenField
}
