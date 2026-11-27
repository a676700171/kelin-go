package frontend

const GroupBuyPath = "/bbs/togroupbuy.html"

type GroupBuyOutcome string

const (
	GroupBuyReady   GroupBuyOutcome = "READY"
	GroupBuyDenied  GroupBuyOutcome = "DENIED"
	GroupBuyMissing GroupBuyOutcome = "MISSING_IDENTITY"
)

// Bound is backend evidence of an actual native registrar/provider, not
// permission to buy. Group-info stays pending until actual registration and
// its real provider/renderer binding are confirmed, even with source available.
type GroupBuyControl struct {
	URL, PendingReason string
	Bound              bool
}

// Every value is original backend-resolved, PRE-purchase display data. The
// renderer never rounds RMB, formats identity/expiry, multiplies price, clamps
// months, validates a password, resolves permissions or performs a transaction.
type GroupBuyPurchaseDisplay struct {
	Num, ToID, BackURL                     string
	CurrentRMBF2, CurrentExpiry, PriceRank string
	CurrentIdentity, TargetName            *MyFileDisplayContent
	Preview, Payment                       GroupBuyControl
	FormattingConfirmed                    bool
}

type GroupBuyView struct {
	PageContext
	CustomLayout                                        *NativePageLayout
	SourceVersion                                       string
	Outcome                                             GroupBuyOutcome
	Info, ActorUserID                                   string
	Error                                               *HomepageContent
	AdmissionConfirmed, DisplayConfirmed, InfoConfirmed bool
	// These follow the real backend receipt/Visit result. INFO=OK, a request
	// or a rendered button is not evidence that either write actually committed.
	PurchaseCommitted, VisitReached, RetryForbidden bool
	Links                                           map[string]GroupBuyControl
	// Exactly present in the original visible-purchase branch; absent for
	// OK/CLOSE/NOTRIGHT/MASTERNO, a missing identity, or backend denial.
	Purchase *GroupBuyPurchaseDisplay
}
