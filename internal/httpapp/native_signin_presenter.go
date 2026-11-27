package httpapp

import (
	"context"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeSigninSettings(m auth.WAPSigninConfigModel) frontend.SigninSettings {
	n := func(x int64) string { return strconv.FormatInt(x, 10) }
	return frontend.SigninSettings{Coin: n(m.Coin), Experience: n(m.Experience), CoinIncrease: m.CoinIncrease.String(), ExperienceIncrease: m.ExperienceIncrease.String(), ALLCoinIncrease: n(m.ALLCoinIncrease), FirstSigninCoin: n(m.FirstSigninCoin), FirstSigninExperience: n(m.FirstSigninExperience), ALLFirstSigninCoin: n(m.ALLFirstSigninCoin), ALLFirstSigninExperience: n(m.ALLFirstSigninExperience), SiteName: m.SiteName.String(), Face: m.Face.String(), Greetings: m.Greetings.String(), SigninCap: n(m.SigninCap), SigninFloor: n(m.SigninFloor), NewSigninTop: n(m.NewSigninTop), StarSigninTop: n(m.StarSigninTop)}
}
func nativeSigninProfile(view frontend.SigninView, user int64, nickname legacy.Text) *frontend.SigninLink {
	if user <= 0 || len(nickname) == 0 {
		return nil
	}
	return &frontend.SigninLink{Label: html.UnescapeString(nickname.String()), URL: "/bbs/userinfo.html?" + url.Values{"siteid": {view.SiteID}, "touserid": {strconv.FormatInt(user, 10)}}.Encode()}
}
func nativeSigninFaces(value legacy.Text) ([]frontend.SigninFaceOption, error) {
	if len(value) == 0 {
		return nil, nil
	}
	parts := strings.Split(value.String(), "_")
	if len(parts) < 2 {
		return nil, auth.ErrNativeSignin
	}
	labels := strings.Split(parts[0], "|")
	values := strings.Split(parts[1], "|")
	if len(labels) > len(values) {
		return nil, auth.ErrNativeSignin
	}
	out := []frontend.SigninFaceOption{{Label: "\u8bf7\u9009\u62e9", Value: "\u8bf7\u9009\u62e9"}}
	for i, label := range labels {
		if label == "" || values[i] == "" || strings.ContainsAny(values[i], "/\\") || strings.Contains(values[i], "..") {
			return nil, auth.ErrNativeSignin
		}
		out = append(out, frontend.SigninFaceOption{Label: html.UnescapeString(label), Value: values[i]})
	}
	return out, nil
}

// Known imgubb face markup becomes a typed safe image; stored ToHtm entities
// are decoded once before html/template performs its single escaping pass.
func nativeSigninInline(content legacy.Text) []frontend.SigninInline {
	value := content.String()
	var out []frontend.SigninInline
	text := func(s string) {
		if s != "" {
			out = append(out, frontend.SigninInline{Text: html.UnescapeString(s)})
		}
	}
	for value != "" {
		start := strings.Index(value, "[img]/Signin/face/")
		if start < 0 {
			text(value)
			break
		}
		text(value[:start])
		value = value[start+len("[img]/Signin/face/"):]
		end := strings.Index(value, "[/img]")
		if end < 0 {
			text("[img]/Signin/face/" + value)
			break
		}
		face := value[:end]
		value = value[end+len("[/img]"):]
		if strings.ContainsAny(face, "/\\\r\n\x00") || strings.Contains(face, "..") || !strings.Contains(face, ".") || strings.ContainsAny(face, "?#%") {
			text("[img]/Signin/face/" + face + "[/img]")
			continue
		}
		out = append(out, frontend.SigninInline{Image: &frontend.SigninImage{URL: "/Signin/face/" + face, Alt: "."}})
	}
	return out
}
func nativeSigninDate(now time.Time) string {
	now = now.In(legacy.Shanghai())
	return now.Format("2006/1/2 ") + strconv.Itoa(now.Hour()) + now.Format(":04:05")
}
func nativeSigninCountdown(now time.Time, hasStar bool) string {
	if !hasStar {
		return ""
	}
	now = now.In(legacy.Shanghai()).Truncate(time.Second)
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, legacy.Shanghai())
	seconds := int(tomorrow.Sub(now).Seconds())
	hours := seconds / 3600 % 24
	if hours > 14 {
		return "\u62a2\u7b7e\u7ed3\u675f\u5566\uff0c\u4eb2\u4eec\u65e9\u70b9\u4f11\u606f\u5427\uff01"
	}
	if hours > 6 {
		return ""
	}
	return "\u8ddd\u79bb\u62a2\u591c\u732b\u8fd8\u6709" + strconv.Itoa(hours) + "\u5c0f\u65f6" + strconv.Itoa(seconds/60%60) + "\u5206" + strconv.Itoa(seconds%60) + "\u79d2\uff01"
}
func (s NativeSigninService) rows(ctx context.Context, view frontend.SigninView, rows []auth.NativeSigninRow, mode string, offset int64, close bool) (out frontend.SigninRows, err error) {
	out.Null = rows == nil
	for i, record := range rows {
		row := frontend.SigninRow{}
		if mode == "Latest" {
			if _, e := s.Storage.Total(ctx, record.UserID); e != nil {
				return out, e
			}
		}
		member, e := s.Storage.User(ctx, record.UserID)
		// Latest original catches a missing Duser/total per row, leaving the
		// already-emitted row wrapper. Do not synthesize a nickname or streak.
		if e != nil || member == nil {
			out.Rows = append(out.Rows, row)
			continue
		}
		profile := nativeSigninProfile(view, record.UserID, member.Nickname)
		if profile == nil {
			out.Rows = append(out.Rows, row)
			continue
		}
		if mode == "Latest" {
			row.Profile = profile
			if !close {
				row.Content = nativeSigninInline(record.Content)
			}
			total, e := s.Storage.Total(ctx, record.UserID)
			if e == nil && total != nil {
				row.Streak = strconv.FormatInt(total.Total, 10)
			}
		} else if mode == "New" {
			total, e := s.Storage.Total(ctx, record.UserID)
			if e == nil && total != nil {
				row.Profile = profile
				row.Streak = strconv.FormatInt(total.Total, 10)
				row.Date = nativeSigninDate(record.Date)
				if !close {
					row.Content = nativeSigninInline(record.Content)
				}
				if view.Admission != nil && view.Admission.Manager {
					link := nativeSigninLink(view.SiteID, "Page", "New", "\u5220")
					u, _ := url.Parse(link.URL)
					q := u.Query()
					q.Set("Mod2", "del")
					q.Set("id", strconv.FormatInt(record.ID, 10))
					u.RawQuery = q.Encode()
					link.URL = u.String()
					row.Delete = &link
				}
			}
		} else {
			row.Profile = profile
			row.Rank = strconv.FormatInt(offset+int64(i)+1, 10)
			if mode == "Today" {
				row.Date = nativeSigninDate(record.Date)
			} else {
				row.Streak = strconv.FormatInt(record.Total, 10)
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return
}
func (s NativeSigninService) home(ctx context.Context, view frontend.SigninView, state auth.NativeSigninState) (*frontend.SigninHome, error) {
	home := &frontend.SigninHome{Total: strconv.FormatInt(state.Total, 10), Streak: strconv.FormatInt(state.Streak, 10), CloseMessage: state.CloseMessage, Form: frontend.SigninForm{ActionURL: nativeSigninLink(view.SiteID, "index", "Signin", "form").URL}, RulesLink: nativeSigninLink(view.SiteID, "Rules", "Rules", "\u67e5\u770b\u7b7e\u5230\u89c4\u5219"), LatestMore: nativeSigninLink(view.SiteID, "Page", "New", "\u67e5\u770b\u66f4\u591a>>"), HotMore: nativeSigninLink(view.SiteID, "Page", "FengYun", "\u67e5\u770b\u66f4\u591a>>")}
	var e error
	home.Greeting, e = nativeSigninGreeting(s.ChooseGreeting, state.Config.Greetings)
	if e != nil {
		return nil, e
	}
	home.Greeting = html.UnescapeString(home.Greeting)
	if !state.CloseMessage || view.SourceVersion == "11" {
		home.Form.Faces, e = nativeSigninFaces(state.Config.Face)
		if e != nil {
			return nil, e
		}
	}
	home.Latest, e = s.rows(ctx, view, state.Latest, "Latest", 0, state.CloseMessage)
	if e != nil {
		return nil, e
	}
	home.Today, e = s.rows(ctx, view, state.Today, "Today", 0, state.CloseMessage)
	if e != nil {
		return nil, e
	}
	home.Hot, e = s.rows(ctx, view, state.Hot, "Hot", 0, state.CloseMessage)
	if e != nil {
		return nil, e
	}
	if state.DayStar != nil {
		member, e := s.Storage.User(ctx, state.DayStar.UserID)
		if e != nil || member == nil {
			return nil, auth.ErrNativeSignin
		}
		home.DayStar = nativeSigninProfile(view, state.DayStar.UserID, member.Nickname)
		if home.DayStar == nil {
			return nil, auth.ErrNativeSignin
		}
	}
	home.Countdown = nativeSigninCountdown(s.Now(), home.DayStar != nil)
	return home, nil
}
