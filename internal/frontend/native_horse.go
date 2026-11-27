package frontend

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed templates/native_horse.html
var horseFiles embed.FS

var horseKinds = []HorsePageKind{HorseIndex, HorseDoit, HorseHistory, HorseBets, HorseInfo, HorseConfig}

func horsePath(kind HorsePageKind) string {
	for _, k := range horseKinds {
		if kind == k {
			return "/games/horse/" + string(k) + ".html"
		}
	}
	return ""
}

func horseLang(lang, cn, en string) string {
	if lang == "0" || lang == "1" {
		return cn
	}
	return en
}

func horseID(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func horseText(s string) bool { return utf8.ValidString(s) && len(s) <= 16384 }

func horseChoiceImage(s string) bool {
	if !horseText(s) || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && !strings.ContainsRune("._- ", c) {
			return false
		}
	}
	return true
}

func horseVersion(s string) bool {
	if s == "" || len(s) > 128 || !horseText(s) {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

func horseRich(c *HomepageContent, p PageContext) (template.HTML, error) {
	if c == nil {
		return "", nil
	}
	body, err := renderHomepageContent(horseCloneContent(c), p)
	if err != nil {
		return "", err
	}
	if err := horseMainMarkers([]byte(body), 0); err != nil {
		return "", err
	}
	return body, nil
}

func horseProjection(x reflect.Value, p PageContext) error {
	if !x.IsValid() {
		return nil
	}
	if x.Kind() == reflect.Pointer {
		if x.IsNil() {
			return nil
		}
		if c, ok := x.Interface().(*HomepageContent); ok {
			_, err := horseRich(c, p)
			return err
		}
		if _, ok := x.Interface().(*NativePageLayout); ok {
			// Custom layout source has its own protected-slot and size preflight.
			return nil
		}
		return horseProjection(x.Elem(), p)
	}
	switch x.Kind() {
	case reflect.String:
		if !horseText(x.String()) {
			return errors.New("horse invalid source string")
		}
	case reflect.Struct:
		for i := 0; i < x.NumField(); i++ {
			if x.Type().Field(i).Name == "PageContext" {
				continue
			}
			if err := horseProjection(x.Field(i), p); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		if x.Len() > 10000 {
			return errors.New("horse list exceeds display limit")
		}
		for i := 0; i < x.Len(); i++ {
			if err := horseProjection(x.Index(i), p); err != nil {
				return err
			}
		}
	}
	return nil
}

func horseBinding(b HorseBinding) error {
	if b.Bound && b.PendingReason == "" || !b.Bound && (b.PendingReason == HorseOwnerMissing || b.PendingReason == HorseOperationUnavailable) {
		return nil
	}
	return errors.New("horse requires actual binding or explicit dependency")
}

func horseQ(v HorsePageView, fields ...string) url.Values {
	q := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}}
	for i := 0; i < len(fields); i += 2 {
		q.Set(fields[i], fields[i+1])
	}
	return q
}

func horseLink(l HorseLink, target string, q url.Values) error {
	if err := horseBinding(l.HorseBinding); err != nil {
		return err
	}
	if !l.Bound {
		if l.URL != "" {
			return errors.New("horse unavailable link is active")
		}
		return nil
	}
	if _, err := NativePageURL(l.URL); err != nil {
		return err
	}
	if layoutURLHasLegacyTarget(l.URL) {
		return errors.New("horse active legacy target")
	}
	u, err := url.Parse(l.URL)
	if err != nil || u.Path != target || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("horse original role path changed")
	}
	got, err := url.ParseQuery(u.RawQuery)
	if err != nil || !reflect.DeepEqual(got, q) {
		return errors.New("horse original role query changed")
	}
	return nil
}

func horseTitle(v HorsePageView) string {
	switch v.Kind {
	case HorseIndex:
		return "\u8d5b\u9a6c\u573a\u6e38\u620f"
	case HorseDoit:
		return "\u538b" + v.MoneyName
	case HorseHistory:
		return "\u5386\u53f2\u67e5\u8be2"
	case HorseBets:
		return "\u6295\u6ce8\u8bb0\u5f55"
	case HorseInfo:
		return "\u8d5b\u9a6c\u573a\u6e38\u620f\u89c4\u5219"
	case HorseConfig:
		return horseLang(v.Lang, "\u8d5b\u9a6c\u573a\u914d\u7f6e", "site setup")
	}
	return ""
}

func horseOutcome(v HorsePageView) *HorseOutcome {
	if v.Doit != nil {
		return &v.Doit.HorseOutcome
	}
	if v.Config != nil {
		return &v.Config.HorseOutcome
	}
	return nil
}

func ValidateHorsePageView(v HorsePageView) error {
	if horsePath(v.Kind) == "" || !v.AdmissionConfirmed || !v.DisplayConfirmed || !horseVersion(v.SourceVersion) || !horseID(v.SiteID) || !horseID(v.ClassID) || !horseID(v.UserID) {
		return errors.New("horse original context/admission missing")
	}
	if _, err := newPageLayout(v.PageContext, horseTitle(v)); err != nil {
		return err
	}
	if err := horseProjection(reflect.ValueOf(v), v.PageContext); err != nil {
		return err
	}
	if horseWhole(v.Kind) {
		if _, err := horseWholeBindings(v); err != nil {
			return err
		}
	} else if v.WholeSource != nil {
		return errors.New("horse direct page acquired whole source")
	}
	compact := v.SourceVersion == "1"
	vs := compact || v.Kind == HorseConfig
	if vs != v.VersionSwitchConfirmed || vs && v.VersionSwitch == nil || !vs && v.VersionSwitch != nil {
		return errors.New("horse actual original GetVS branch missing/changed")
	}
	if compact && v.Kind != HorseDoit && v.Kind != HorseConfig && (strings.TrimSpace(v.Position) == "" || len(v.Position) > 128) {
		return errors.New("horse actual source alignment missing")
	}
	count := 0
	for _, present := range []bool{v.Index != nil, v.Doit != nil, v.History != nil, v.Bets != nil, v.Info != nil, v.Config != nil} {
		if present {
			count++
		}
	}
	if count != 1 {
		return errors.New("horse requires exactly one typed page")
	}
	if o := horseOutcome(v); o != nil && o.Info == "OK" && !o.SuccessConfirmed {
		return errors.New("horse unconfirmed source success")
	}
	if o := horseOutcome(v); o != nil && o.Info != "OK" && o.SuccessConfirmed {
		return errors.New("horse non-success source carries success confirmation")
	}
	var failure error
	check := func(l HorseLink, path string, q url.Values) {
		if err := horseLink(l, path, q); failure == nil && err != nil {
			failure = err
		}
	}
	link := func(l HorseLink, k HorsePageKind, fields ...string) { check(l, horsePath(k), horseQ(v, fields...)) }
	zero := func(l HorseLink) {
		if !reflect.DeepEqual(l, HorseLink{}) && failure == nil {
			failure = errors.New("horse hidden source link must be zero")
		}
	}
	form := func(b HorseBinding) {
		if err := horseBinding(b); failure == nil && err != nil {
			failure = err
		}
	}
	home := func(l HorseLink, class bool) {
		q := url.Values{"siteid": {v.SiteID}}
		if class {
			q.Set("classid", "0")
		}
		check(l, "/wapindex.html", q)
	}
	center := func(l HorseLink) { check(l, NativeGamesDirectoryPath, horseQ(v)) }
	switch v.Kind {
	case HorseIndex:
		p := v.Index
		if p == nil || !p.ChatListConfirmed || !p.ManagerConfirmed || !horseID(p.PeriodID) {
			return errors.New("horse index projections missing")
		}
		if p.Bank.Bound {
			u, err := url.Parse("/" + strings.TrimPrefix(p.BankBackURL, "/"))
			if err != nil || u.Path != horsePath(HorseIndex) || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || layoutURLHasLegacyTarget(p.BankBackURL) {
				return errors.New("horse original bank backurl missing")
			}
			q, err := url.ParseQuery(u.RawQuery)
			if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != v.SiteID || len(q["classid"]) != 1 || q.Get("classid") != v.ClassID {
				return errors.New("horse bank return context changed")
			}
		}
		check(p.Bank, "/bbs/banklist.html", horseQ(v, "key", v.UserID, "backurl", p.BankBackURL))
		link(p.Mine, HorseBets, "touserid", v.UserID)
		link(p.History, HorseHistory)
		link(p.RefreshLink, HorseIndex, "r", p.Refresh)
		for i, l := range p.Enter {
			link(l, HorseDoit, "myhorse", string(rune('1'+i)), "id", p.PeriodID)
		}
		link(p.CurrentBets, HorseBets, "toid", p.PeriodID)
		link(p.Rules, HorseInfo)
		if p.Last != nil {
			if !horseID(p.Last.Number) || !horseID(p.Last.PeriodID) {
				return errors.New("horse actual last draw number/period missing")
			}
			link(p.Last.Winners, HorseBets, "towin", "1", "toid", p.Last.PeriodID)
		}
		form(p.ChatForm)
		if p.ShowChat > 0 {
			if p.ChatRows == nil {
				zero(p.ChatMore)
			} else {
				check(p.ChatMore, "/games/chat/book_re.html", horseQ(v, "nid", "horse"))
			}
			for _, r := range p.ChatRows {
				if r.GameID == "" || strings.ContainsAny(r.GameID, "/\\.") || r.Content == nil || r.Nickname == nil || !horseID(r.UserID) {
					return errors.New("horse actual chat row missing")
				}
				check(r.Game, "/games/"+r.GameID+"/index.html", horseQ(v))
				check(r.User, "/bbs/userinfo.html", horseQ(v, "touserid", r.UserID))
			}
		} else {
			zero(p.ChatMore)
			if len(p.ChatRows) != 0 {
				return errors.New("horse hidden chat rows must be absent")
			}
		}
		check(p.WinnerRank, "/games/rank/book_list.html", horseQ(v, "nid", "horse", "type", "0"))
		check(p.MoneyRank, "/games/rank/book_list.html", horseQ(v, "nid", "horse", "type", "1"))
		if p.IsManager {
			link(p.Config, HorseConfig, "backtype", "wap")
			link(p.Clear, HorseIndex, "action", "del")
		} else {
			zero(p.Config)
			zero(p.Clear)
		}
		center(p.Center)
		home(p.Home, true)
	case HorseDoit:
		p := v.Doit
		if p == nil || !p.ChoiceConfirmed {
			return errors.New("horse actual doit projection missing")
		}
		if p.Info == "OK" {
			if !reflect.DeepEqual(p.Form, HorseBinding{}) {
				return errors.New("horse successful bet has active form")
			}
			link(p.SuccessReturn, HorseIndex)
		} else {
			if !horseChoiceImage(p.Choice) || !horseID(p.PeriodID) {
				return errors.New("horse actual displayed choice/id missing")
			}
			form(p.Form)
			zero(p.SuccessReturn)
		}
		link(p.Return, HorseIndex)
		home(p.Home, false)
	case HorseHistory:
		p := v.History
		if p == nil || !p.ListConfirmed {
			return errors.New("horse actual history missing")
		}
		for _, r := range p.Rows {
			if r.Result == "" {
				zero(r.Record)
				continue
			}
			if !horseID(r.Number) || !horseID(r.PeriodID) {
				return errors.New("horse actual history image/period missing")
			}
			link(r.Record, HorseBets, "toid", r.PeriodID)
		}
		link(p.Return, HorseIndex)
		center(p.Center)
	case HorseBets:
		p := v.Bets
		if p == nil || !p.ListConfirmed {
			return errors.New("horse actual bet records missing")
		}
		form(p.Form)
		for _, r := range p.Rows {
			if !horseID(r.UserID) || r.Number == "" {
				return errors.New("horse original row identity/number missing")
			}
			if r.UserID == v.UserID {
				zero(r.User)
			} else {
				if r.Nickname == nil {
					return errors.New("horse actual other-user nickname missing")
				}
				q := url.Values{"siteid": {v.SiteID}, "touserid": {r.UserID}}
				if !compact {
					q.Set("sid", v.SID)
				}
				check(r.User, "/bbs/userinfo.html", q)
			}
		}
		link(p.Return, HorseIndex)
		center(p.Center)
	case HorseInfo:
		if v.Info == nil {
			return errors.New("horse actual rules missing")
		}
		link(v.Info.Return, HorseIndex)
		home(v.Info.Home, true)
	case HorseConfig:
		p := v.Config
		if p == nil || compact && p.CheckAll == nil || !compact && p.CheckAll != nil {
			return errors.New("horse actual chkall branch missing/changed")
		}
		form(p.Form)
		switch p.BackType {
		case "wap":
			link(p.Return, HorseIndex)
		case "gamesadmin":
			check(p.Return, "/games/gamesadmin.html", horseQ(v))
		default:
			zero(p.Return)
		}
	}
	return failure
}

func CloneHorsePageView(v HorsePageView) HorsePageView {
	v.PageContext = horseClonePageContext(v.PageContext)
	v.WholeSource = cloneHorseWholeSource(v.WholeSource)
	v.Error = horseCloneContent(v.Error)
	v.VersionSwitch = horseCloneContent(v.VersionSwitch)
	if v.CustomLayout != nil {
		x := *v.CustomLayout
		v.CustomLayout = &x
	}
	if v.Index != nil {
		x := *v.Index
		x.AdTop, x.AdDown = horseCloneContent(x.AdTop), horseCloneContent(x.AdDown)
		if x.Last != nil {
			y := *x.Last
			x.Last = &y
		}
		if x.ChatRows != nil {
			x.ChatRows = make([]HorseChatRow, len(v.Index.ChatRows))
			copy(x.ChatRows, v.Index.ChatRows)
			for i := range x.ChatRows {
				x.ChatRows[i].Nickname = horseCloneContent(x.ChatRows[i].Nickname)
				x.ChatRows[i].Content = horseCloneContent(x.ChatRows[i].Content)
			}
		}
		v.Index = &x
	}
	if v.Doit != nil {
		x := *v.Doit
		v.Doit = &x
	}
	if v.History != nil {
		x := *v.History
		x.Pagination = horseCloneContent(x.Pagination)
		if x.Rows != nil {
			x.Rows = make([]HorseHistoryRow, len(v.History.Rows))
			copy(x.Rows, v.History.Rows)
		}
		v.History = &x
	}
	if v.Bets != nil {
		x := *v.Bets
		x.Pagination = horseCloneContent(x.Pagination)
		if x.Rows != nil {
			x.Rows = make([]HorseBetRow, len(v.Bets.Rows))
			copy(x.Rows, v.Bets.Rows)
			for i := range x.Rows {
				x.Rows[i].Nickname = horseCloneContent(x.Rows[i].Nickname)
			}
		}
		v.Bets = &x
	}
	if v.Info != nil {
		x := *v.Info
		v.Info = &x
	}
	if v.Config != nil {
		x := *v.Config
		if x.CheckAll != nil {
			y := *x.CheckAll
			x.CheckAll = &y
		}
		v.Config = &x
	}
	return v
}

type horseDisplay struct {
	HorsePageView
	Layout    pageLayout
	Compact   bool
	Title     string
	Whole     bool
	WholeBody template.HTML
}

type horseLinkData struct {
	Link  HorseLink
	Label string
}

type horseBetData struct {
	Row  HorseBetRow
	View horseDisplay
}

type horseChatData struct {
	Row  HorseChatRow
	View horseDisplay
	Line string
}

func horseLine(i int) string {
	if i%2 == 0 {
		return "line1"
	}
	return "line2"
}

var horseTemplate = template.Must(template.Must(template.New("native_horse.html").Funcs(template.FuncMap{
	"hlink": func(l HorseLink, label string) horseLinkData { return horseLinkData{l, label} },
	"hrich": horseRich, "hlang": horseLang, "hline": horseLine,
	"htopad": horseTopAdPresent,
	"hnum":   func(i int) int { return i + 1 },
	"hbet":   func(r HorseBetRow, v horseDisplay) horseBetData { return horseBetData{r, v} },
	"hchat": func(r HorseChatRow, v horseDisplay, i int) horseChatData {
		return horseChatData{r, v, horseLine(i)}
	},
	"hnil": func(v any) bool {
		x := reflect.ValueOf(v)
		return !x.IsValid() || (x.Kind() == reflect.Slice || x.Kind() == reflect.Pointer) && x.IsNil()
	},
	"hconfiglabel": func(i int) string {
		labels := [13]string{"\u6bcf\u6b21\u8d62\u5bb6\u83b7\u5f97\u8d4c\u6ce8", "\u538b1\u53f7\u9a6c1\u8d54", "\u538b2\u53f7\u9a6c1\u8d54", "\u538b3\u53f7\u9a6c1\u8d54", "\u538b4\u53f7\u9a6c1\u8d54", "\u538b5\u53f7\u9a6c1\u8d54", "\u538b6\u53f7\u9a6c1\u8d54", "\u5f00\u8d5b\u65f6\u95f4\u6bcf\u9694", "\u538b\u6ce8\u6700\u5c0f\u5e01", "\u538b\u6ce8\u6700\u5927\u5e01", "\u663e\u793a\u804a\u5929\u5217\u8868", "\u6bcf\u671f\u6700\u591a\u6295", "\u6bcf\u671f\u6700\u591a\u6295"}
		return labels[i]
	},
}).ParseFS(files, "templates/layout.html")).ParseFS(horseFiles, "templates/native_horse.html"))

func RenderHorsePage(w io.Writer, source HorsePageView) error {
	return RenderHorsePageWithWhole(w, context.Background(), source, nil)
}

func RenderHorseHTML(ctx context.Context, v HorsePageView) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("horse context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := RenderHorsePage(&out, v); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
