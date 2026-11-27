package frontend

import (
	"context"
	"net/http"
)

const NativeGamesDirectoryPath = "/Games/gamesindex.html"

type NativeGamesDirectoryOutcome string

const (
	NativeGamesDirectoryReady   NativeGamesDirectoryOutcome = "ready"
	NativeGamesDirectoryDenied  NativeGamesDirectoryOutcome = "denied"
	NativeGamesDirectoryPending NativeGamesDirectoryOutcome = "pending"
)

// Registered is a backend assertion about a real native handler, not a suffix rewrite.
type NativeGamesDirectoryLink struct {
	URL, PendingReason string
	Registered         bool
}

// Count and Amount are the original GetTodayState(key, "1"/"2") display strings.
type NativeGamesDirectoryRow struct {
	Key, ImageURL, Count, Amount string
	Primary                      NativeGamesDirectoryLink
	Extra                        []NativeGamesDirectoryLink
}

type NativeGamesDirectoryView struct {
	PageContext
	Outcome                                                    NativeGamesDirectoryOutcome
	SourceVersion, ClassName, ParentClassID, UserID, MoneyName string
	ClassConfirmed, IdentityConfirmed, MetricsConfirmed        bool
	ResourcesConfirmed, ManagerConfirmed, ShowManagerTip       bool
	LogoSourcePath, LogoURL                                    string
	Introduce, AdTop, AdDown, DownTip, OriginalError           *HomepageContent
	ConvertedBody                                              *HomepageContent
	Rows                                                       []NativeGamesDirectoryRow
	ReturnParent, ReturnHome                                   NativeGamesDirectoryLink
	Message                                                    string
}

type NativeGamesDirectoryResult struct {
	View       NativeGamesDirectoryView
	Status     int
	SetCookies []string
}

// This read-only admission service owns class/account resolution, aggregates,
// public-manifest lookup, original UBB migration and route-availability evidence.
type NativeGamesDirectoryPageService interface {
	LoadNativeGamesDirectoryPage(context.Context, *http.Request) (NativeGamesDirectoryResult, error)
}
