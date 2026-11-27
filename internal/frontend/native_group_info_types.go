package frontend

const GroupInfoPath = "/bbs/togroupinfo.html"

type GroupInfoRow struct {
	ID, PriceRank, MoneyRate, ExperienceRate string
	// Already formatted using the original showImg; never the stored
	// image#color_moneyRate_experienceRate metadata string.
	Name                 *MyFileDisplayContent
	Purchase, Permission GroupBuyControl
}

type GroupInfoView struct {
	PageContext
	CustomLayout                                                                *NativePageLayout
	SourceVersion                                                               string
	AdmissionConfirmed, DisplayConfirmed, FormattingConfirmed, ManagerConfirmed bool
	Denied                                                                      bool
	// Original ver2 has no ERROR output slot. Message is only an explicit
	// backend admission-denied outcome, not a new ERROR banner in a ready page.
	Message                *HomepageContent
	CurrentIdentity        *MyFileDisplayContent
	CurrentExpiry, BackURL string
	Manager                bool
	Manage, Return         GroupBuyControl
	NullList               bool
	Rows                   []GroupInfoRow
	// Selection/order/count/fallback are actual backend Version35 results.
	// Frontend does not parse the configuration or choose allowed identities.
	ContactNames         []*MyFileDisplayContent
	DefaultContactCount  int
	ContactSpaceFallback bool
	RuleLinks            []GroupBuyControl
}
