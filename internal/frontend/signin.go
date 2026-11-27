package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
)

//go:embed templates/signin.html
var signinFiles embed.FS
var signinTemplate = template.Must(template.Must(template.New("signin.html").Funcs(template.FuncMap{
	"modSignin": func(n, divisor int) int { return n % divisor },
}).ParseFS(files, "templates/layout.html")).ParseFS(signinFiles, "templates/signin.html"))

type signinData struct {
	SigninView
	Layout                                                                         pageLayout
	TextBody, TextPager, Manager                                                   bool
	IsIndex, IsNew, IsHot, IsRules, IsAdmin, IsAdminIndex, IsInfo, IsCoin, IsOther bool
	Title                                                                          string
}

func signinNumber(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && strconv.FormatInt(n, 10) == s
}
func signinPositive(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == s
}
func signinText(values ...string) error {
	for _, s := range values {
		if strings.ContainsAny(s, "\x00\r") {
			return errors.New("signin display has control characters")
		}
	}
	return nil
}
func signinURL(value string, view SigninView, expectedPath, action, mod string) error {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" ||
		u.Path != expectedPath || u.ForceQuery || strings.ContainsAny(value, "\r\n\x00\\") {
		return errors.New("signin link is not the actual native target")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Get("siteid") != view.SiteID {
		return errors.New("signin link has wrong site")
	}
	for key, values := range q {
		if len(values) != 1 {
			return errors.New("signin link has duplicate query")
		}
		switch key {
		case "siteid", "classid", "touserid", "id", "page", "getTotal":
			if !signinNumber(values[0]) {
				return errors.New("signin link has invalid original number")
			}
			if key == "classid" && values[0] != view.ClassID {
				return errors.New("signin class differs")
			}
		case "sid":
			if view.SID == "" || values[0] != view.SID {
				return errors.New("signin SID differs")
			}
		case "Action", "Mod", "Mod2":
			if expectedPath != SigninPath {
				return errors.New("signin command on foreign family")
			}
		default:
			return errors.New("signin link has unknown query")
		}
	}
	if q.Get("Action") != action || q.Get("Mod") != mod {
		return errors.New("signin original action differs")
	}
	return nil
}
func signinLink(link SigninLink, view SigninView, path, action, mod string) error {
	if link.Label == "" {
		return errors.New("signin actual link label is missing")
	}
	if err := signinText(link.Label); err != nil {
		return err
	}
	if err := signinURL(link.URL, view, path, action, mod); err != nil {
		return err
	}
	u, _ := url.Parse(link.URL)
	if u.Query().Has("Mod2") || u.Query().Has("id") {
		return errors.New("signin ordinary link includes delete command")
	}
	return nil
}
func signinForm(form SigninForm, view SigninView, action, mod string) error {
	if err := signinURL(form.ActionURL, view, SigninPath, action, mod); err != nil {
		return err
	}
	u, _ := url.Parse(form.ActionURL)
	for _, key := range []string{"Mod2", "id", "page", "getTotal"} {
		if u.Query().Has(key) {
			return errors.New("signin form has unrelated command")
		}
	}
	for _, face := range form.Faces {
		if face.Label == "" || face.Value == "" || strings.ContainsAny(face.Value, "/\\") || strings.Contains(face.Value, "..") {
			return errors.New("signin actual face option is unsafe")
		}
		if err := signinText(face.Label, face.Value); err != nil {
			return err
		}
	}
	return nil
}
func signinRows(rows SigninRows, view SigninView, mode string, manager bool) error {
	if rows.Null && len(rows.Rows) != 0 {
		return errors.New("signin NULL list mixes rows")
	}
	for _, row := range rows.Rows {
		if err := signinText(row.Rank, row.Date, row.Streak); err != nil {
			return err
		}
		if row.Rank != "" && !signinNumber(row.Rank) || row.Streak != "" && !signinNumber(row.Streak) {
			return errors.New("signin row numeric display differs")
		}
		if row.Profile != nil {
			if err := signinLink(*row.Profile, view, "/bbs/userinfo.html", "", ""); err != nil {
				return err
			}
			u, _ := url.Parse(row.Profile.URL)
			if !signinPositive(u.Query().Get("touserid")) {
				return errors.New("signin row profile has no actual user")
			}
		}
		if row.Delete != nil {
			if mode != "New" || !manager {
				return errors.New("signin delete control has no manager presentation")
			}
			if row.Delete.Label == "" {
				return errors.New("signin delete label is missing")
			}
			if err := signinURL(row.Delete.URL, view, SigninPath, "Page", "New"); err != nil {
				return err
			}
			u, _ := url.Parse(row.Delete.URL)
			if u.Query().Get("Mod2") != "del" || !signinPositive(u.Query().Get("id")) {
				return errors.New("signin delete lacks exact original record")
			}
		}
		if mode != "Latest" && mode != "New" && len(row.Content) != 0 {
			return errors.New("signin ranked row mixes mood")
		}
		for _, item := range row.Content {
			count := 0
			if item.Text != "" {
				count++
				if err := signinText(item.Text); err != nil {
					return err
				}
			}
			if item.Break {
				count++
			}
			if item.Image != nil {
				count++
				u, err := url.Parse(item.Image.URL)
				if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.RawPath != "" || u.RawQuery != "" || u.Fragment != "" ||
					!strings.HasPrefix(u.Path, "/Signin/face/") || strings.ContainsAny(item.Image.URL, "\r\n\x00\\") ||
					strings.Contains(strings.TrimPrefix(u.Path, "/Signin/face/"), "/") || strings.Contains(u.Path, "..") || !strings.Contains(u.Path, ".") {
					return errors.New("signin mood image is unsafe")
				}
				if err := signinText(item.Image.Alt); err != nil {
					return err
				}
			}
			if count != 1 {
				return errors.New("signin inline display is ambiguous")
			}
		}
	}
	return nil
}
func signinSettings(settings SigninSettings) error {
	for _, value := range []string{settings.Coin, settings.Experience, settings.ALLCoinIncrease,
		settings.FirstSigninCoin, settings.FirstSigninExperience, settings.ALLFirstSigninCoin, settings.ALLFirstSigninExperience,
		settings.SigninCap, settings.SigninFloor, settings.NewSigninTop, settings.StarSigninTop} {
		if !signinNumber(value) {
			return errors.New("signin actual configuration number is missing")
		}
	}
	// Ratios are original strings, not recomputed doubles or reward amounts.
	if settings.CoinIncrease == "" || settings.ExperienceIncrease == "" {
		return errors.New("signin original ratio is missing")
	}
	return signinText(settings.CoinIncrease, settings.ExperienceIncrease, settings.SiteName, settings.Face, settings.Greetings)
}
func signinPrepare(view SigninView) (signinData, error) {
	data := signinData{SigninView: view, TextBody: view.SourceVersion == "11", TextPager: view.SourceVersion == "1"}
	if !signinPositive(view.SiteID) || !signinNumber(view.ClassID) || !signinNumber(view.SourceVersion) {
		return data, errors.New("signin actual source context/version is missing")
	}
	if err := ValidatePageContextNavigation(view.PageContext); err != nil {
		return data, err
	}
	if view.Navigation == nil {
		return data, errors.New("signin actual account navigation is missing")
	}
	if view.Admission != nil {
		if !view.Admission.Granted || !signinPositive(view.Admission.ActorUserID) ||
			view.Navigation.State != NativeAccountMember {
			return data, errors.New("signin actual actor admission differs")
		}
		data.Manager = view.Admission.Manager
	}
	success := view.Outcome == SigninSigned || view.Outcome == SigninDeleted || view.Outcome == SigninUpdated
	if success {
		receipt := view.Receipt
		if view.Admission == nil || receipt == nil || !receipt.Committed || !receipt.ReadBackVerified ||
			receipt.ActorUserID != view.Admission.ActorUserID || len(view.Messages) == 0 {
			return data, errors.New("signin success lacks real commit/readback and message")
		}
		if view.Outcome == SigninSigned && (view.Kind != SigninIndex || receipt.Operation != "Signin" || !signinPositive(receipt.RecordID)) ||
			view.Outcome == SigninDeleted && (view.Kind != SigninNew || receipt.Operation != "del" || !signinPositive(receipt.RecordID)) ||
			view.Outcome == SigninUpdated && (!data.Manager || receipt.Operation != string(view.Kind)) {
			return data, errors.New("signin actual receipt branch differs")
		}
	} else {
		if view.Receipt != nil {
			return data, errors.New("signin non-success has forged receipt")
		}
		switch view.Outcome {
		case SigninReady, SigninRepeated, SigninRejected, SigninDenied, SigninInvalid:
		default:
			return data, errors.New("signin unknown outcome")
		}
	}
	if view.Outcome != SigninReady && len(view.Messages) == 0 {
		return data, errors.New("signin actual result message is missing")
	}
	admittedOutcome := false
	switch view.Kind {
	case SigninIndex:
		admittedOutcome = view.Outcome == SigninReady || view.Outcome == SigninSigned || view.Outcome == SigninRepeated || view.Outcome == SigninRejected
	case SigninNew:
		admittedOutcome = view.Outcome == SigninReady || view.Outcome == SigninDeleted
	case SigninFengYun, SigninRules, SigninAdminIndex:
		admittedOutcome = view.Outcome == SigninReady
	case SigninAdminInfo, SigninAdminCoin, SigninAdminOther:
		admittedOutcome = view.Outcome == SigninReady || view.Outcome == SigninUpdated || view.Outcome == SigninRejected || view.Outcome == SigninInvalid
	case SigninError:
		admittedOutcome = view.Outcome == SigninDenied || view.Outcome == SigninInvalid
	}
	if !admittedOutcome {
		return data, errors.New("signin outcome belongs to another original branch")
	}
	for _, message := range view.Messages {
		if message == "" {
			return data, errors.New("signin message is empty")
		}
		if err := signinText(message); err != nil {
			return data, err
		}
	}
	if err := signinLink(view.HomeLink, view, "/wapindex.html", "", ""); err != nil {
		return data, err
	}
	if err := signinLink(view.Back, view, SigninPath, "index", ""); err != nil {
		// Admin editor's original parent is Admin, not index. No history script.
		if view.Kind != SigninAdminInfo && view.Kind != SigninAdminCoin && view.Kind != SigninAdminOther {
			return data, err
		}
		if err = signinLink(view.Back, view, SigninPath, "Admin", ""); err != nil {
			return data, err
		}
	}
	if view.AdminLink != nil {
		if !data.Manager {
			return data, errors.New("signin admin link has no admitted manager")
		}
		if err := signinLink(*view.AdminLink, view, SigninPath, "Admin", "index"); err != nil {
			return data, err
		}
	}
	switch view.Kind {
	case SigninIndex:
		data.IsIndex, data.Title = true, "每天签到"
		home := view.Home
		if home == nil || view.Rows != nil || view.Pager != nil || view.Settings != nil || view.Admin != nil {
			return data, errors.New("signin index slots differ")
		}
		if !signinNumber(home.Total) || !signinNumber(home.Streak) {
			return data, errors.New("signin actual counters missing")
		}
		if err := signinText(home.Greeting, home.Countdown); err != nil {
			return data, err
		}
		if err := signinForm(home.Form, view, "index", "Signin"); err != nil {
			return data, err
		}
		if home.CloseMessage && !data.TextBody && len(home.Form.Faces) != 0 {
			return data, errors.New("closed signin form contains face options")
		}
		if err := signinLink(home.RulesLink, view, SigninPath, "Rules", "Rules"); err != nil {
			return data, err
		}
		if err := signinLink(home.LatestMore, view, SigninPath, "Page", "New"); err != nil {
			return data, err
		}
		if err := signinLink(home.HotMore, view, SigninPath, "Page", "FengYun"); err != nil {
			return data, err
		}
		if home.DayStar != nil {
			if err := signinLink(*home.DayStar, view, "/bbs/userinfo.html", "", ""); err != nil {
				return data, err
			}
		}
		if home.DayStar == nil && home.Countdown != "" {
			return data, errors.New("signin countdown exists before actual day star")
		}
		for _, pair := range []struct {
			rows SigninRows
			mode string
		}{{home.Latest, "Latest"}, {home.Today, "Today"}, {home.Hot, "Hot"}} {
			if err := signinRows(pair.rows, view, pair.mode, false); err != nil {
				return data, err
			}
			if home.CloseMessage && len(pair.rows.Rows) > 0 {
				for _, row := range pair.rows.Rows {
					if len(row.Content) != 0 {
						return data, errors.New("closed signin projects mood")
					}
				}
			}
		}
	case SigninNew, SigninFengYun:
		data.IsNew, data.IsHot = view.Kind == SigninNew, view.Kind == SigninFengYun
		data.Title = "最新签到"
		if data.IsHot {
			data.Title = "签到风云榜"
		}
		if view.Rows == nil || view.Pager == nil || view.Home != nil || view.Settings != nil || view.Admin != nil {
			return data, errors.New("signin page slots differ")
		}
		if err := signinRows(*view.Rows, view, string(view.Kind), data.Manager); err != nil {
			return data, err
		}
		pager := view.Pager
		if !signinNumber(pager.Total) || !signinNumber(pager.Page) || !signinNumber(pager.Pages) {
			return data, errors.New("signin actual pager missing")
		}
		for _, link := range []*SigninLink{pager.Next, pager.Previous} {
			if link != nil {
				if err := signinLink(*link, view, SigninPath, "Page", string(view.Kind)); err != nil {
					return data, err
				}
				u, _ := url.Parse(link.URL)
				if !u.Query().Has("page") {
					return data, errors.New("signin actual pager target is missing")
				}
			}
		}
		if pager.Jump != nil {
			if err := signinForm(*pager.Jump, view, "Page", string(view.Kind)); err != nil {
				return data, err
			}
			if len(pager.Jump.Faces) != 0 {
				return data, errors.New("signin jump contains faces")
			}
		}
	case SigninRules:
		data.IsRules, data.Title = true, "签到规则"
		if view.Settings == nil || view.Home != nil || view.Rows != nil || view.Pager != nil || view.Admin != nil {
			return data, errors.New("signin rules slots differ")
		}
		if err := signinSettings(*view.Settings); err != nil {
			return data, err
		}
	case SigninAdminIndex, SigninAdminInfo, SigninAdminCoin, SigninAdminOther:
		data.IsAdmin, data.IsAdminIndex = true, view.Kind == SigninAdminIndex
		data.IsInfo, data.IsCoin, data.IsOther = view.Kind == SigninAdminInfo, view.Kind == SigninAdminCoin, view.Kind == SigninAdminOther
		data.Title = "参数设置"
		if data.IsInfo {
			data.Title = "基本信息设置"
		}
		if data.IsCoin {
			data.Title = "签到送币设置"
		}
		if data.IsOther {
			data.Title = "其他属性设置"
		}
		if !data.Manager || view.Admin == nil || view.Home != nil || view.Rows != nil || view.Pager != nil || view.Settings != nil || view.AdminLink != nil {
			return data, errors.New("signin admin has no actual authorized slots")
		}
		if err := signinSettings(view.Admin.Settings); err != nil {
			return data, err
		}
		if data.IsAdminIndex {
			if view.Admin.Form != nil {
				return data, errors.New("signin admin index mixes editor")
			}
			for _, item := range []struct {
				link SigninLink
				mod  string
			}{{view.Admin.InfoLink, "InfoSet"}, {view.Admin.CoinLink, "CoinSet"}, {view.Admin.OtherLink, "OtherSet"}} {
				if err := signinLink(item.link, view, SigninPath, "Admin", item.mod); err != nil {
					return data, err
				}
			}
		} else {
			if view.Admin.Form == nil {
				return data, errors.New("signin admin original form missing")
			}
			if err := signinForm(*view.Admin.Form, view, "Admin", string(view.Kind)); err != nil {
				return data, err
			}
			if len(view.Admin.Form.Faces) != 0 {
				return data, errors.New("signin admin mixes face select")
			}
		}
	case SigninError:
		data.Title = "Signin Error !!!"
		if len(view.Messages) == 0 || view.Home != nil || view.Rows != nil || view.Pager != nil || view.Settings != nil || view.Admin != nil {
			return data, errors.New("signin error mixes live branch")
		}
	default:
		return data, errors.New("signin unknown page kind")
	}
	layout, err := newPageLayout(view.PageContext, "签到 - "+view.SiteName)
	if err != nil {
		return data, err
	}
	data.Layout = layout
	return data, nil
}

func RenderSignin(w io.Writer, view SigninView) error {
	data, err := signinPrepare(view)
	if err != nil {
		return err
	}
	// The shared renderer executes a clone so the base remains reusable.
	return renderNativeLayout(w, signinTemplate, "signin.html", nil, nativeLayoutData{Layout: data.Layout, Page: data})
}
