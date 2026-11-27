package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"
)

//go:embed templates/native_horse_terminal.html
var horseTerminalFiles embed.FS

func horseTerminalLang(lang, cn, tw, en string) string {
	if lang == "0" {
		return cn
	}
	if lang == "1" {
		return tw
	}
	return en
}

func horseTerminalTitle(v HorseTerminalView) string {
	if v.Kind == HorseTerminalPassword {
		return horseLang(v.Lang, "\u8bf7\u8f93\u5165\u5bc6\u7801", "show my password")
	}
	return horseLang(v.Lang, "\u63d0\u793a\u4fe1\u606f", "show Tip")
}

func horseTerminalBack(l HorseLink, siteID string) error {
	if err := horseBinding(l.HorseBinding); err != nil {
		return err
	}
	if !l.Bound {
		if l.URL != "" {
			return errors.New("horse unavailable terminal back is active")
		}
		return nil
	}
	if err := horseRedirect(l.URL, 0); err != nil {
		return err
	}
	u, _ := url.Parse(l.URL)
	q, _ := url.ParseQuery(u.RawQuery)
	if q.Get("siteid") != siteID {
		return errors.New("horse terminal back site changed")
	}
	return nil
}

func ValidateHorseTerminalView(v HorseTerminalView) error {
	if horsePath(v.Page) == "" || !horseVersion(v.SourceVersion) || !v.TerminalConfirmed || !v.OriginalPresentationConfirmed || v.Content == nil || !horseID(v.SiteID) || !horseID(v.ClassID) {
		return errors.New("horse actual terminal presentation missing")
	}
	if v.Kind != HorseTerminalTip && v.Kind != HorseTerminalPassword {
		return errors.New("horse unknown terminal kind")
	}
	if _, err := newPageLayout(v.PageContext, horseTerminalTitle(v)); err != nil {
		return err
	}
	if err := validateHorsePasswordShellSource(v); err != nil {
		return err
	}
	projection := v
	projection.CustomPasswordShell = nil
	if err := horseProjection(reflect.ValueOf(projection), v.PageContext); err != nil {
		return err
	}
	if err := horseLink(v.Home, "/wapindex.html", url.Values{"siteid": {v.SiteID}}); err != nil {
		return err
	}
	if v.Kind == HorseTerminalTip {
		if v.Password != nil {
			return errors.New("horse tip terminal contains password form")
		}
		if !reflect.DeepEqual(v.Back, HorseLink{}) {
			return horseTerminalBack(v.Back, v.SiteID)
		}
		return nil
	}
	if v.Password == nil || !reflect.DeepEqual(v.Back, HorseLink{}) {
		return errors.New("horse password terminal has missing/mixed controls")
	}
	p := v.Password
	if _, err := NativePageURL(p.ActionURL); err != nil {
		return err
	}
	if layoutURLHasLegacyTarget(p.ActionURL) {
		return errors.New("horse password action has legacy target")
	}
	u, err := url.Parse(p.ActionURL)
	if err != nil || u.Path != horsePath(v.Page) || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("horse password action must preserve original native page")
	}
	if v.SourceVersion == "1" {
		if len(p.QueryFields) != 0 || p.ClientIP != "" || p.ShowDisableHint {
			return errors.New("horse compact password carries modern fields")
		}
		if err := horseRedirect(p.ActionURL, 0); err != nil {
			return err
		}
		q, _ := url.ParseQuery(u.RawQuery)
		if q.Get("siteid") != v.SiteID {
			return errors.New("horse compact password action site changed")
		}
		return nil
	}
	if u.RawQuery != "" || !horseText(p.ClientIP) {
		return errors.New("horse modern password action/query differs")
	}
	seen := make(map[string]bool)
	for _, f := range p.QueryFields {
		if !nativeHiddenFieldName(f.Name) || !horseText(f.Value) || seen[f.Name] {
			return errors.New("horse password hidden fields differ from original first emissions")
		}
		seen[f.Name] = true
		switch strings.ToLower(f.Name) {
		case "n", "needpassword", "password", "passwd", "logpass":
			return errors.New("horse password hidden field contains raw credentials")
		case "siteid":
			if f.Value != v.SiteID {
				return errors.New("horse password hidden site changed")
			}
		case "classid":
			if f.Value != v.ClassID {
				return errors.New("horse password hidden class changed")
			}
		case "sid":
			if f.Value != v.SID {
				return errors.New("horse password hidden SID changed")
			}
		}
	}
	return nil
}

func CloneHorseTerminalView(v HorseTerminalView) HorseTerminalView {
	v.PageContext = horseClonePageContext(v.PageContext)
	v.Content = horseCloneContent(v.Content)
	if v.CustomPasswordShell != nil {
		x := *v.CustomPasswordShell
		v.CustomPasswordShell = &x
	}
	if v.CustomLayout != nil {
		x := *v.CustomLayout
		v.CustomLayout = &x
	}
	if v.Password != nil {
		x := *v.Password
		if x.QueryFields != nil {
			x.QueryFields = make([]NativeHiddenField, len(v.Password.QueryFields))
			copy(x.QueryFields, v.Password.QueryFields)
		}
		v.Password = &x
	}
	return v
}

type horseTerminalDisplay struct {
	HorseTerminalView
	Layout                  pageLayout
	Compact                 bool
	Title, Tips, BackLabel  string
	HomeLabel, ConfirmLabel string
}

var horseTerminalTemplate = template.Must(template.Must(template.New("native_horse_terminal.html").Funcs(template.FuncMap{
	"hlink": func(l HorseLink, label string) horseLinkData { return horseLinkData{l, label} },
	"hrich": horseRich,
}).ParseFS(files, "templates/layout.html")).ParseFS(horseTerminalFiles, "templates/native_horse_terminal.html"))

func RenderHorseTerminal(w io.Writer, source HorseTerminalView) error {
	if source.CustomPasswordShell != nil {
		return errors.New("horse custom password shell requires original request service")
	}
	v := CloneHorseTerminalView(source)
	if err := ValidateHorseTerminalView(v); err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, horseTerminalTitle(v))
	if err != nil {
		return err
	}
	d := horseTerminalDisplay{
		HorseTerminalView: v, Layout: layout, Compact: v.SourceVersion == "1", Title: horseTerminalTitle(v),
		Tips:      horseLang(v.Lang, "\u6e29\u99a8\u63d0\u793a\uff1a", "Tips:"),
		HomeLabel: horseTerminalLang(v.Lang, "\u8fd4\u56de\u9996\u9875", "\u8fd4\u56de\u9996\u9801", "back Index"),
		BackLabel: horseLang(v.Lang, "\u8fd4 \u56de", "Go Back"), ConfirmLabel: horseLang(v.Lang, "\u786e\u5b9a", "GO"),
	}
	if d.Compact {
		d.BackLabel = horseLang(v.Lang, "\u8fd4\u56de", "back")
	}
	var out layoutBuffer
	if err := renderNativeLayout(&out, horseTerminalTemplate, "native_horse_terminal.html", v.CustomLayout, nativeLayoutData{Layout: layout, Page: d}); err != nil {
		return err
	}
	if err := horseMainMarkers(out.Bytes(), 1); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}
