package frontend

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
)

func waBaoPath(page WaBaoPage) string { return "/games/waBao/" + string(page) + ".html" }

var waBaoPages = []WaBaoPage{WaBaoIndex, WaBaoDoit, WaBaoInfo, WaBaoHistory, WaBaoBets, WaBaoWinners, WaBaoRedeem, WaBaoRank, WaBaoRanking, WaBaoRebate}

type waBaoDisplayControl struct {
	Control WaBaoControl
	Label   string
}

func waBaoLink(links map[string]WaBaoControl, key, label string) (waBaoDisplayControl, error) {
	control, ok := links[key]
	if !ok {
		return waBaoDisplayControl{}, fmt.Errorf("missing original waBao control: %s", key)
	}
	return waBaoDisplayControl{control, label}, nil
}

var waBaoTemplate = template.Must(template.New("wabao_pages.html").Funcs(template.FuncMap{
	"wbLink":       waBaoLink,
	"controlLabel": func(c WaBaoControl, label string) waBaoDisplayControl { return waBaoDisplayControl{c, label} },
	"rowClass":     waBaoRowClass,
}).ParseFS(files, "templates/layout.html", "templates/wabao_pages.html"))

type waBaoMode struct{ ID, IndexLabel, RankLabel, BetLabel string }

var waBaoModes = []waBaoMode{
	{"1", "\u5927\u5c0f", "\u5927\u5c0f", "\u5927\u5c0f"},
	{"17", "\u5355\u53cc", "\u5355\u53cc", "\u5355\u53cc"},
	{"2", "9-12", "\u603b\u548c\uff1a9-12", "\u603b\u548c9-12"},
	{"3", "8,13", "\u603b\u548c\uff1a8,13", "\u603b\u548c8,13"},
	{"4", "7,14", "\u603b\u548c\uff1a7,14", "\u603b\u548c7,14"},
	{"5", "6,15", "\u603b\u548c\uff1a6,15", "\u603b\u548c6,15"},
	{"6", "5,16", "\u603b\u548c\uff1a5,16", "\u603b\u548c5,16"},
	{"13", "4,17", "\u603b\u548c\uff1a4,17", "\u603b\u548c4,17"},
	{"14", "\u5bf9\u5b50", "\u5bf9\u5b50", "\u5bf9\u5b50"},
	{"15", "\u6307\u5b9a\u8c79", "\u6307\u5b9a\u8c79\u5b50", "\u6307\u5b9a\u8c79\u5b50"},
	{"16", "\u4efb\u610f\u8c79", "\u4efb\u610f\u8c79\u5b50", "\u4efb\u610f\u8c79\u5b50"},
}

var waBaoIndexModeOrder = []string{"1", "17", "14", "15", "16", "2", "3", "4", "5", "6", "13"}

func waBaoModeFor(id string) (waBaoMode, bool) {
	for _, mode := range waBaoModes {
		if mode.ID == id {
			return mode, true
		}
	}
	return waBaoMode{}, false
}

type waBaoSelection struct {
	Value, Label, Space string
	Break               bool
	Control             WaBaoControl
}

func waBaoSelections(id string) []waBaoSelection {
	values := map[string][]string{"2": {"9", "10", "11", "12"}, "3": {"8", "13"}, "4": {"7", "14"}, "5": {"6", "15"}, "6": {"5", "16"}, "13": {"4", "17"}, "14": {"1", "2", "3", "4", "5", "6"}, "15": {"1", "2", "3", "4", "5", "6"}, "16": {"0"}}
	var result []waBaoSelection
	for i, value := range values[id] {
		item := waBaoSelection{Value: value, Label: "\u62bc " + value, Break: i == 0}
		switch id {
		case "2":
			item.Space, item.Break = "\u3000", i == 3
		case "14":
			item.Label, item.Break = "\u62bc \u4e24\u4e2a"+value, true
		case "15":
			item.Label, item.Break = "\u62bc \u8c79\u5b50"+value, true
		case "16":
			item.Label, item.Break = "\u62bc\u4efb\u610f\u8c79\u5b50", true
		}
		result = append(result, item)
	}
	return result
}

func waBaoText(values ...string) bool {
	for _, value := range values {
		if !utf8.ValidString(value) || len(value) > 16384 {
			return false
		}
		for _, r := range value {
			if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
				return false
			}
		}
	}
	return true
}

func waBaoID(value string) bool {
	if value == "" || len(value) > 20 {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func waBaoControlCheck(control WaBaoControl, path string, query url.Values) error {
	if control.URL == "" {
		if control.Bound || !waBaoText(control.UnavailableReason) || strings.TrimSpace(control.UnavailableReason) == "" {
			return errors.New("unbound waBao control requires a real dependency reason")
		}
		return nil
	}
	if !control.Bound || control.UnavailableReason != "" {
		return errors.New("waBao control requires a real native binding")
	}
	if _, err := NativePageURL(control.URL); err != nil {
		return err
	}
	u, err := url.Parse(control.URL)
	if err != nil || u.Path != path || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("waBao control native path differs from original role")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != len(query) {
		return errors.New("waBao control has unexpected query fields")
	}
	for key, want := range query {
		got, ok := q[key]
		if !ok || len(got) != 1 || len(want) != 1 || got[0] != want[0] {
			return fmt.Errorf("waBao control differs from actual context: %s", key)
		}
	}
	return nil
}

func waBaoQuery(v WaBaoView, extra ...string) url.Values {
	q := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}}
	for i := 0; i < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}

type waBaoLinkSpec struct {
	Path  string
	Query url.Values
}

func waBaoLinkSpecs(v WaBaoView) map[string]waBaoLinkSpec {
	s := map[string]waBaoLinkSpec{"parent": {waBaoPath(WaBaoIndex), waBaoQuery(v)}, "home": {"/wapindex.html", waBaoQuery(v, "classid", "0")}}
	if v.Page == WaBaoDoit || v.Page == WaBaoRebate {
		s["home"] = waBaoLinkSpec{"/wapindex.html", url.Values{"siteid": {v.SiteID}}}
	}
	if v.Page == WaBaoWinners {
		s["parent"] = waBaoLinkSpec{waBaoPath(WaBaoRank), waBaoQuery(v)}
	}
	if v.Page == WaBaoRebate {
		s["parent"] = waBaoLinkSpec{waBaoPath(WaBaoRanking), waBaoQuery(v)}
	}
	if v.Page == WaBaoIndex {
		i := v.Index
		s["parent"] = waBaoLinkSpec{"/Games/gamesindex.html", waBaoQuery(v)}
		s["balance"] = waBaoLinkSpec{"/bbs/banklist.html", waBaoQuery(v, "key", i.UserID, "backurl", v.BackURL)}
		for key, state := range map[string]string{"unopened": "0", "opened": "1", "won": "3", "past": "", "unredeemed": "4", "redeemed": "5"} {
			s[key] = waBaoLinkSpec{waBaoPath(WaBaoBets), waBaoQuery(v, "touserid", i.UserID, "tostate", state)}
		}
		s["redeem"] = waBaoLinkSpec{waBaoPath(WaBaoRedeem), waBaoQuery(v, "touserid", i.UserID)}
		s["refresh"] = waBaoLinkSpec{waBaoPath(WaBaoIndex), waBaoQuery(v, "r", i.RefreshToken)}
		s["details"] = waBaoLinkSpec{waBaoPath(WaBaoBets), waBaoQuery(v, "toyear", i.Year, "content", i.Period)}
		s["ranking"] = waBaoLinkSpec{waBaoPath(WaBaoRanking), waBaoQuery(v, "nid", "waBao", "type", "1")}
		s["rank"] = waBaoLinkSpec{waBaoPath(WaBaoRank), waBaoQuery(v)}
		s["history"] = waBaoLinkSpec{waBaoPath(WaBaoHistory), waBaoQuery(v)}
		s["rules"] = waBaoLinkSpec{waBaoPath(WaBaoInfo), waBaoQuery(v)}
		s["chat-more"] = waBaoLinkSpec{"/games/chat/book_re.html", waBaoQuery(v, "nid", "waBao")}
	}
	if v.Page == WaBaoDoit || v.Page == WaBaoRebate {
		s["success-return"] = s["parent"]
	}
	if v.Page == WaBaoHistory || v.Page == WaBaoBets {
		lpage, gameID := "", ""
		if v.History != nil {
			lpage, gameID = v.History.LPage, v.History.GameID
		}
		if v.Bets != nil {
			lpage, gameID = v.Bets.LPage, v.Bets.GameID
		}
		s["success-return"] = waBaoLinkSpec{waBaoPath(WaBaoIndex), waBaoQuery(v, "id", gameID, "lpage", lpage)}
	}
	if v.Page == WaBaoRedeem {
		s["success-return"] = waBaoLinkSpec{waBaoPath(WaBaoIndex), waBaoQuery(v, "nid", v.Redeem.GameID, "lpage", v.LinksContextLPage())}
	}
	if v.Page == WaBaoRanking {
		for _, t := range []string{"0", "1"} {
			s["rank-"+t] = waBaoLinkSpec{waBaoPath(WaBaoRanking), waBaoQuery(v, "type", t, "id", v.Ranking.GameID)}
		}
		if v.ShowManagerControls {
			s["rank-2"] = waBaoLinkSpec{waBaoPath(WaBaoRanking), waBaoQuery(v, "type", "2", "id", v.Ranking.GameID)}
		}
		s["rebate"] = waBaoLinkSpec{waBaoPath(WaBaoRebate), waBaoQuery(v)}
		s["parent"] = waBaoLinkSpec{waBaoPath(WaBaoIndex), waBaoQuery(v, "nid", v.Ranking.GameID)}
		s["home"] = waBaoLinkSpec{"/Games/gamesindex.html", waBaoQuery(v)}
	}
	if v.ShowManagerControls && (v.Page == WaBaoIndex || v.Page == WaBaoRanking) {
		s["configuration"] = waBaoLinkSpec{"/games/waBao/classconfigall.html", waBaoQuery(v, "backtype", "wap")}
		s["clear"] = waBaoLinkSpec{"/games/waBao/admin_bet.html", waBaoQuery(v)}
	}
	return s
}

// The original redemption return also carries lpage; keep it backend-supplied.
func (v WaBaoView) LinksContextLPage() string {
	if v.Redeem != nil {
		return v.Redeem.LPage
	}
	return ""
}

func waBaoRich(c *HomepageContent, p PageContext) (template.HTML, error) {
	if c == nil {
		return "", nil
	}
	return renderHomepageContent(c, p)
}

func ValidateWaBaoView(v WaBaoView) error {
	if _, err := newPageLayout(v.PageContext, v.Title); err != nil {
		return err
	}
	if (v.SourceVersion != "2" && v.SourceVersion != "3" && v.SourceVersion != "4") || !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.InfoConfirmed || !v.ManagerConfirmed || !waBaoID(v.SiteID) || !waBaoID(v.ClassID) || v.Navigation == nil ||
		!waBaoText(v.Title, v.MoneyName, v.Info, v.WaitingSeconds, v.SID) || strings.TrimSpace(v.Title) == "" {
		return errors.New("waBao original display/admission context is not confirmed")
	}
	payloads := []any{v.Index, v.Bet, v.Rules, v.History, v.Bets, v.Winners, v.Redeem, v.Rank, v.Ranking, v.Rebate}
	if v.ConvertedBody != nil {
		if v.Page != WaBaoIndex && v.Page != WaBaoHistory || v.Error != nil || v.FinalError != nil || v.Pagination != nil || v.AdTop != nil || v.AdDown != nil {
			return errors.New("whole waBao body is exclusive with original converted slots")
		}
		if _, err := waBaoRich(v.ConvertedBody, v.PageContext); err != nil {
			return err
		}
	}
	position := -1
	for i, page := range waBaoPages {
		if page == v.Page {
			position = i
		}
	}
	if position < 0 {
		return errors.New("unknown original waBao page")
	}
	for i, payload := range payloads {
		if (i == position) == reflect.ValueOf(payload).IsNil() {
			return errors.New("waBao page must carry exactly its typed payload")
		}
	}
	if v.OriginalNoMutationSuccessConfirmed && (v.Page != WaBaoRebate || v.Info != "OK" || v.MutationCommitted) {
		return errors.New("waBao no-mutation success evidence is exclusive to the original rebate no-op")
	}
	if v.Info == "OK" && (v.Page == WaBaoDoit || v.Page == WaBaoRedeem || v.Page == WaBaoRebate) && !v.MutationCommitted && !v.OriginalNoMutationSuccessConfirmed {
		return errors.New("waBao success requires a real backend commit")
	}
	if v.MutationCommitted && (v.Info != "OK" || v.Page != WaBaoDoit && v.Page != WaBaoRedeem && v.Page != WaBaoRebate) {
		return errors.New("waBao commit evidence has an unexpected source outcome")
	}
	for _, c := range []*HomepageContent{v.Error, v.FinalError, v.Pagination, v.AdTop, v.AdDown} {
		if _, err := waBaoRich(c, v.PageContext); err != nil {
			return err
		}
	}
	if v.Page != WaBaoIndex && (v.AdTop != nil || v.AdDown != nil) {
		return errors.New("this source waBao page has no original advertising slots")
	}
	if v.Page == WaBaoIndex && !reflect.DeepEqual(v.Error, v.FinalError) {
		return errors.New("original entry ERROR must remain the same in both source positions")
	}
	if (v.Page == WaBaoInfo || v.Page == WaBaoRank) && v.Error != nil || v.Page != WaBaoIndex && v.Page != WaBaoInfo && v.Page != WaBaoRank && v.FinalError != nil {
		return errors.New("waBao ERROR is supplied in a position absent from this original page")
	}
	if v.Pagination != nil && (v.Page == WaBaoIndex || v.Page == WaBaoDoit || v.Page == WaBaoInfo || v.Page == WaBaoRank || v.Page == WaBaoRebate) {
		return errors.New("this original waBao page has no pagination slot")
	}
	if v.BackURL != "" {
		if _, err := NativePageURL(v.BackURL); err != nil {
			return err
		}
		u, _ := url.Parse(v.BackURL)
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || u.Path != waBaoPath(v.Page) || u.RawPath != "" || u.Fragment != "" || len(q["siteid"]) != 1 || q.Get("siteid") != v.SiteID || len(q["classid"]) != 1 || q.Get("classid") != v.ClassID || layoutURLHasLegacyTarget(v.BackURL) {
			return errors.New("waBao return URL must preserve actual native page context")
		}
	}
	specs := waBaoLinkSpecs(v)
	if len(v.Links) != len(specs) {
		return errors.New("waBao original control set is incomplete or expanded")
	}
	for key, spec := range specs {
		c, ok := v.Links[key]
		if !ok {
			return fmt.Errorf("missing original waBao control: %s", key)
		}
		if err := waBaoControlCheck(c, spec.Path, spec.Query); err != nil {
			return err
		}
	}
	if v.Index != nil {
		i := v.Index
		if !waBaoID(i.UserID) || !waBaoID(i.RoundID) || !waBaoText(i.Money, i.Period, i.LeftTime, i.RefreshToken, i.LocalMoney, i.Year) || v.BackURL == "" || len(i.Plays) != 11 {
			return errors.New("waBao original entry fields are missing")
		}
		for n, id := range waBaoIndexModeOrder {
			play := i.Plays[n]
			if play.ID != id {
				return errors.New("waBao original enabled-mode order changed")
			}
			if play.Enabled {
				if err := waBaoControlCheck(play.Control, waBaoPath(WaBaoDoit), waBaoQuery(v, "mywaBao", id, "id", i.RoundID)); err != nil {
					return err
				}
			} else if play.Control != (WaBaoControl{}) {
				return errors.New("source-disabled waBao mode must not be active")
			}
		}
		if err := waBaoControlCheck(i.ChatForm, "/games/chat/book_re.html", nil); err != nil {
			return err
		}
		if _, err := waBaoRich(i.Content, v.PageContext); err != nil {
			return err
		}
		for _, row := range i.ChatRows {
			if !waBaoText(row.GameName, row.Time) || !waBaoID(row.UserID) || row.GameID == "" || strings.IndexFunc(row.GameID, func(r rune) bool { return r < '0' || r > '9' && r < 'A' || r > 'Z' && r < 'a' || r > 'z' }) >= 0 {
				return errors.New("invalid source waBao chat row")
			}
			if err := waBaoControlCheck(row.Game, "/games/"+row.GameID+"/index.html", waBaoQuery(v)); err != nil {
				return err
			}
			if err := waBaoControlCheck(row.User, "/bbs/userinfo.html", waBaoQuery(v, "touserid", row.UserID)); err != nil {
				return err
			}
			for _, c := range []*HomepageContent{row.Nickname, row.Content} {
				if v.ConvertedBody != nil {
					if c != nil {
						return errors.New("whole body repeats converted chat source")
					}
					continue
				}
				if c == nil {
					return errors.New("source chat display must not silently disappear")
				}
				if _, err := waBaoRich(c, v.PageContext); err != nil {
					return err
				}
			}
		}
		if !i.ChatShown && (len(i.ChatRows) != 0 || i.ChatListNull) || i.ChatListNull && len(i.ChatRows) != 0 {
			return errors.New("waBao chat null/visibility state is inconsistent")
		}
		if err := waBaoDraws(v, i.Draws); err != nil {
			return err
		}
	}
	if v.Bet != nil {
		b := v.Bet
		_, ok := waBaoModeFor(b.PlayID)
		if !ok || !waBaoID(b.RoundID) || !waBaoText(b.Period, b.Money, b.LeftTime, b.Odds, b.Min, b.Max, b.Num, b.Selected, b.FeePercent, b.FeeComplement) {
			return errors.New("invalid original waBao wager display")
		}
		if err := waBaoControlCheck(b.Form, waBaoPath(WaBaoDoit), nil); err != nil {
			return err
		}
		choices := waBaoSelections(b.PlayID)
		if len(b.Choices) != len(choices) {
			return errors.New("waBao original selection controls are incomplete")
		}
		if len(choices) > 0 {
			if err := waBaoControlCheck(b.Reset, waBaoPath(WaBaoDoit), waBaoQuery(v, "action", "", "mywaBao", b.PlayID, "id", b.RoundID, "selcontent", "", "selurl", "")); err != nil {
				return err
			}
			for i, choice := range choices {
				if err := waBaoControlCheck(b.Choices[i], waBaoPath(WaBaoDoit), waBaoQuery(v, "action", "sel", "mywaBao", b.PlayID, "id", b.RoundID, "selcontent", choice.Value, "selurl", b.Selected)); err != nil {
					return err
				}
			}
		} else if b.Reset != (WaBaoControl{}) || b.SelectionActive {
			return errors.New("waBao dropdown has no original reset/selection action")
		}
	}
	if v.Rules != nil {
		r := v.Rules
		if !waBaoText(r.Second, r.Percent, r.Min, r.Max, r.LimitCount, r.LimitMoney, r.LimitPlayMoney) {
			return errors.New("invalid waBao rules display strings")
		}
	}
	if v.History != nil {
		h := v.History
		if !strings.EqualFold(h.GameID, "waBao") || !waBaoText(h.Year, h.Period, h.LPage) || h.ListNull && len(h.Rows) != 0 {
			return errors.New("invalid waBao history state")
		}
		if err := waBaoControlCheck(h.Form, waBaoPath(WaBaoHistory), nil); err != nil {
			return err
		}
		if err := waBaoDraws(v, h.Rows); err != nil {
			return err
		}
	}
	if v.Bets != nil {
		b := v.Bets
		if !strings.EqualFold(b.GameID, "waBao") || !waBaoText(b.Year, b.Period, b.UserID, b.State, b.LPage) || b.ListNull && len(b.Rows) != 0 {
			return errors.New("invalid waBao bet-list state")
		}
		if err := waBaoControlCheck(b.Form, waBaoPath(WaBaoBets), nil); err != nil {
			return err
		}
		if b.Statistics != nil {
			s := b.Statistics
			if !waBaoText(s.People, s.Money, s.Count, s.Winners, s.WinningCount, s.Prize) {
				return errors.New("invalid backend waBao statistics")
			}
		}
		if err := waBaoBetRows(v, b.Rows); err != nil {
			return err
		}
	}
	if v.Winners != nil {
		if v.Winners.ListNull && len(v.Winners.Rows) != 0 {
			return errors.New("invalid waBao winner-list null state")
		}
		for _, row := range v.Winners.Rows {
			if !waBaoText(row.Position, row.Count, row.Attribute) || row.Nickname == nil {
				return errors.New("invalid source waBao winner row")
			}
			if _, err := waBaoRich(row.Nickname, v.PageContext); err != nil {
				return err
			}
		}
	}
	if v.Redeem != nil {
		r := v.Redeem
		if !strings.EqualFold(r.GameID, "waBao") || !waBaoText(r.Total, r.LPage) || r.ListNull && len(r.Rows) != 0 {
			return errors.New("invalid waBao redemption display")
		}
		if err := waBaoBetRows(v, r.Rows); err != nil {
			return err
		}
		if err := waBaoControlCheck(r.Redeem, waBaoPath(WaBaoRedeem), waBaoQuery(v, "action", "add")); err != nil {
			return err
		}
	}
	if v.Rank != nil {
		if len(v.Rank.Choices) != len(waBaoModes) {
			return errors.New("waBao rank chooser lost original modes")
		}
		for i, mode := range waBaoModes {
			if err := waBaoControlCheck(v.Rank.Choices[i], waBaoPath(WaBaoWinners), waBaoQuery(v, "typeid", mode.ID)); err != nil {
				return err
			}
		}
	}
	if v.Ranking != nil {
		r := v.Ranking
		if !strings.EqualFold(r.GameID, "waBao") || !waBaoText(r.Type, r.GameName) || r.ListNull && len(r.Rows) != 0 || len(r.Rows) > 0 && v.BackURL == "" {
			return errors.New("invalid original waBao ranking context")
		}
		for _, row := range r.Rows {
			if !waBaoID(row.UserID) || !waBaoText(row.Position, row.Times, row.Money) || row.Nickname == nil {
				return errors.New("invalid waBao ranking row")
			}
			if err := waBaoControlCheck(row.User, "/bbs/userinfo.html", waBaoQuery(v, "touserid", row.UserID, "backurl", v.BackURL)); err != nil {
				return err
			}
			if _, err := waBaoRich(row.Nickname, v.PageContext); err != nil {
				return err
			}
		}
	}
	if v.Rebate != nil {
		r := v.Rebate
		if !waBaoText(r.Num, r.Percent, r.Message) {
			return errors.New("invalid original waBao rebate form")
		}
		if err := waBaoControlCheck(r.Form, waBaoPath(WaBaoRebate), nil); err != nil {
			return err
		}
	}
	return nil
}

func waBaoDraws(v WaBaoView, rows []WaBaoDraw) error {
	for _, row := range rows {
		if !waBaoText(row.Year, row.Period, row.StateLabel) || !waBaoText(row.Balls[:]...) {
			return errors.New("invalid source waBao draw display")
		}
		if v.Page == WaBaoIndex && row.Waiting {
			if row.Details != (WaBaoControl{}) {
				return errors.New("original entry waiting row has no visible detail control")
			}
			continue
		}
		if err := waBaoControlCheck(row.Details, waBaoPath(WaBaoBets), waBaoQuery(v, "toyear", row.Year, "content", row.Period)); err != nil {
			return err
		}
	}
	return nil
}

func waBaoBetRows(v WaBaoView, rows []WaBaoBetRow) error {
	for _, row := range rows {
		if !waBaoID(row.UserID) || !waBaoText(row.Time, row.Year, row.Period, row.PlayName, row.Content, row.Count, row.BetMoney, row.Result, row.ReturnMoney) || row.Nickname == nil || v.BackURL == "" {
			return errors.New("invalid source waBao bet row")
		}
		if err := waBaoControlCheck(row.User, "/bbs/userinfo.html", url.Values{"siteid": {v.SiteID}, "touserid": {row.UserID}, "backurl": {v.BackURL}}); err != nil {
			return err
		}
		if _, err := waBaoRich(row.Nickname, v.PageContext); err != nil {
			return err
		}
	}
	return nil
}

type waBaoChatDisplay struct {
	WaBaoChatRow
	NickHTML, ContentHTML template.HTML
	RowClass              string
}
type waBaoBetDisplay struct {
	WaBaoBetRow
	NickHTML template.HTML
	RowClass string
}
type waBaoWinnerDisplay struct {
	WaBaoWinnerRow
	NickHTML template.HTML
	RowClass string
}
type waBaoRankingDisplay struct {
	WaBaoRankingRow
	NickHTML template.HTML
	RowClass string
}
type waBaoPlayDisplay struct {
	WaBaoPlay
	Label string
	Sum   bool
}

type waBaoTemplateData struct {
	WaBaoView
	Layout                                                                        pageLayout
	ErrorHTML, FinalErrorHTML, PaginationHTML, ContentHTML, AdTopHTML, AdDownHTML template.HTML
	ConvertedBodyHTML                                                             template.HTML
	Plays                                                                         []waBaoPlayDisplay
	Selections                                                                    []waBaoSelection
	Mode                                                                          waBaoMode
	RankChoices                                                                   []waBaoDisplayControl
	ChatRows                                                                      []waBaoChatDisplay
	BetRows                                                                       []waBaoBetDisplay
	WinnerRows                                                                    []waBaoWinnerDisplay
	RankingRows                                                                   []waBaoRankingDisplay
}

func waBaoRowClass(i int) string {
	if i%2 == 0 {
		return "line1"
	}
	return "line2"
}

func RenderWaBaoPage(w io.Writer, v WaBaoView) error {
	v.PageContext = ClonePageContext(v.PageContext)
	if err := ValidateWaBaoView(v); err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return err
	}
	d := waBaoTemplateData{WaBaoView: v, Layout: layout}
	if v.ConvertedBody != nil {
		d.ConvertedBodyHTML, err = waBaoRich(v.ConvertedBody, v.PageContext)
		if err != nil {
			return err
		}
		return renderNativeLayout(w, waBaoTemplate, "wabao_pages.html", nil, nativeLayoutData{Layout: layout, Page: d})
	}
	for i, c := range []*HomepageContent{v.Error, v.FinalError, v.Pagination, v.AdTop, v.AdDown} {
		h, err := waBaoRich(c, v.PageContext)
		if err != nil {
			return err
		}
		switch i {
		case 0:
			d.ErrorHTML = h
		case 1:
			d.FinalErrorHTML = h
		case 2:
			d.PaginationHTML = h
		case 3:
			d.AdTopHTML = h
		case 4:
			d.AdDownHTML = h
		}
	}
	if v.Index != nil {
		d.ContentHTML, err = waBaoRich(v.Index.Content, v.PageContext)
		if err != nil {
			return err
		}
		for i, p := range v.Index.Plays {
			mode, _ := waBaoModeFor(p.ID)
			d.Plays = append(d.Plays, waBaoPlayDisplay{p, mode.IndexLabel, i >= 5})
		}
		for i, row := range v.Index.ChatRows {
			nick, err := waBaoRich(row.Nickname, v.PageContext)
			if err != nil {
				return err
			}
			content, err := waBaoRich(row.Content, v.PageContext)
			if err != nil {
				return err
			}
			d.ChatRows = append(d.ChatRows, waBaoChatDisplay{row, nick, content, waBaoRowClass(i)})
		}
	}
	if v.Bet != nil {
		d.Mode, _ = waBaoModeFor(v.Bet.PlayID)
		d.Selections = waBaoSelections(v.Bet.PlayID)
		for i := range d.Selections {
			d.Selections[i].Control = v.Bet.Choices[i]
		}
	}
	if v.Rank != nil {
		for i, c := range v.Rank.Choices {
			d.RankChoices = append(d.RankChoices, waBaoDisplayControl{c, waBaoModes[i].RankLabel})
		}
	}
	var betRows []WaBaoBetRow
	if v.Bets != nil {
		betRows = v.Bets.Rows
	}
	if v.Redeem != nil {
		betRows = v.Redeem.Rows
	}
	for i, row := range betRows {
		nick, err := waBaoRich(row.Nickname, v.PageContext)
		if err != nil {
			return err
		}
		d.BetRows = append(d.BetRows, waBaoBetDisplay{row, nick, waBaoRowClass(i)})
	}
	if v.Winners != nil {
		for i, row := range v.Winners.Rows {
			nick, err := waBaoRich(row.Nickname, v.PageContext)
			if err != nil {
				return err
			}
			d.WinnerRows = append(d.WinnerRows, waBaoWinnerDisplay{row, nick, waBaoRowClass(i)})
		}
	}
	if v.Ranking != nil {
		for i, row := range v.Ranking.Rows {
			nick, err := waBaoRich(row.Nickname, v.PageContext)
			if err != nil {
				return err
			}
			d.RankingRows = append(d.RankingRows, waBaoRankingDisplay{row, nick, waBaoRowClass(i)})
		}
	}
	return renderNativeLayout(w, waBaoTemplate, "wabao_pages.html", nil, nativeLayoutData{Layout: layout, Page: d})
}
