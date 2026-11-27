package httpapp

import (
	"context"
	"net/url"
	"strings"

	"kelin-go/internal/frontend"
)

// An optional side-effect-free capability from actual main registration.
// Existing homepage mappings are unchanged when this dependency is absent.
type NativeHomepageModuleTargetSource interface {
	ResolveNativeHomepageModuleTarget(context.Context, string, frontend.PageContext) (string, error)
}

func nativeHomepageRankRulesModulePath(value string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return "", false
	}
	switch strings.ToLower(strings.TrimPrefix(u.Path, "/")) {
	case "bbs/book_list_rank.aspx", "bbs/book_list_rank.html":
		return frontend.BookRankPath, true
	case "bbs/tomoneyinfo.aspx", "bbs/tomoneyinfo.html":
		return frontend.MoneyRulesPath, true
	case "bbs/totimeinfo.aspx", "bbs/totimeinfo.html":
		return frontend.MemberTimeRulesPath, true
	case "bbs/tolvlinfo.aspx", "bbs/tolvlinfo.html":
		return frontend.MemberLevelRulesPath, true
	case "bbs/toxunzhanginfo.aspx", "bbs/toxunzhanginfo.html":
		return frontend.MemberMedalRulesPath, true
	}
	return "", false
}

func nativeHomepageModulePath(value string) (string, bool) {
	if path, recognized := NativeGamesWaBaoModulePath(value); recognized {
		return path, true
	}
	if value == "/wapindex-1000-910.html" {
		return frontend.HomepagePath, true
	}
	if path, owned := nativeHomepageRankRulesModulePath(value); owned {
		return path, true
	}
	if path, owned := NativeAlipayWAPHomepageModulePath(value); owned {
		return path, true
	}
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return "", false
	}
	switch strings.ToLower(strings.TrimPrefix(u.Path, "/")) {
	case "sms.aspx", "sms.html":
		return frontend.LicenseGeneratorPath, true
	case "chinabank_wap/selbank_wap.aspx", "chinabank_wap/selbank_wap.html":
		return frontend.NativeSelBankWAPPath, true
	case "games/index.aspx", "games/gamesindex.aspx", "games/gamesindex.html":
		return frontend.NativeGamesDirectoryPath, true
	case "bbs/togroupbuy.aspx", "bbs/togroupbuy.html":
		return NativeGroupBuyPath, true
	case "signin/index.aspx", "signin/index.html", "signin/signin.aspx", "signin/signin.html":
		return frontend.SigninPath, true
	}
	return "", false
}
