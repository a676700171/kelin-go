package auth

import "kelin-go/internal/legacy"

// The original models have storage-only accessors and zero/null defaults.
// Text keeps CLR null distinct from an empty string; dates retain civil ticks.
type WAPSigninConfigModel struct {
	ID, Coin, Experience, SigninCap, SigninFloor int64
	NewSigninTop, StarSigninTop                  int64
	FirstSigninCoin, FirstSigninExperience       int64
	ALLFirstSigninCoin, ALLFirstSigninExperience int64
	ALLCoinIncrease, SiteID                      int64
	Face, CoinIncrease, ExperienceIncrease       legacy.Text
	SiteName, Greetings, DLLKEY                  legacy.Text
}

type WAPSigninTotalModel struct {
	IDNum          int64
	LastSigninTime legacy.CLRDateTimeValue
}

type WAPSigninUserModel struct {
	UserID, SiteID                int64
	Nickname, Password, MoneyName legacy.Text
}

type WAPSigninModel struct {
	ID, UserID, SiteID, Total, IDNum int64
	Content                          legacy.Text
	Date, LastSigninTime             legacy.CLRDateTimeValue
}
