package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSigninHomeShellSteps struct {
	WAPSigninPageShellSteps
	ObjectConcat func([]any) (legacy.Text, error)
}

// F's index body consists of separate Writes. The caller has already run
// its producer and the shared countdown/showTop/DayStar sequence.
func RenderWAPSigninHomeShell(prefix *auth.WAPSigninPrefixState, home *auth.WAPSigninHomeState, common *auth.WAPSigninCommonPageState, p WAPSigninHomeShellSteps) error {
	if prefix == nil || home == nil || common == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	if !slices.Equal(prefix.Action, x("index")) {
		return ErrWAPSigninPageShellPending
	}
	if p.Version == nil || p.Response == nil {
		return ErrWAPSigninPageShellPending
	}
	version, err := p.Version()
	if err != nil {
		return err
	}
	raw := version != nil && slices.Equal(version, x("1"))
	concat := func(parts ...legacy.Text) (legacy.Text, error) {
		if p.StringConcat == nil {
			return nil, ErrWAPSigninPageShellPending
		}
		return p.StringConcat(parts)
	}
	write := func(build func() (legacy.Text, error)) error {
		writer, err := p.Response()
		if err != nil {
			return err
		}
		text, err := build()
		if err != nil {
			return err
		}
		if writer == nil {
			return legacy.ErrCLRNullString
		}
		return writer(text)
	}
	literal := func(text string) error { return write(func() (legacy.Text, error) { return x(text), nil }) }
	strings := func(parts ...legacy.Text) error {
		return write(func() (legacy.Text, error) { return concat(parts...) })
	}
	objects := func(parts ...any) error {
		return write(func() (legacy.Text, error) {
			if p.ObjectConcat == nil {
				return nil, ErrWAPSigninPageShellPending
			}
			return p.ObjectConcat(parts)
		})
	}
	start, sidSep, end := "\u7b7e\u5230.[<a href=\"/WapIndex.aspx?siteid=", "&amp;sid=", "\">\u8fd4\u56de\u9996\u9875</a>]<br />"
	if !raw {
		start, sidSep, end = "<div class=\"title\">"+start, "&sid=", "\">\u8fd4\u56de\u9996\u9875</a>]</div>"
	}
	if err := strings(x(start), prefix.SiteID, x(sidSep), prefix.SID, x(end)); err != nil {
		return err
	}
	if home.ErrorText == nil || len(home.ErrorText) != 0 {
		if raw {
			err = strings(home.ErrorText, x("<br />"))
		} else {
			err = strings(x("<div class=\"tip\">"), home.ErrorText, x("</div>"))
		}
		if err != nil {
			return err
		}
	}
	start, end = "\u60a8\u7684\u7b7e\u5230\u6b21\u6570\uff1a", "\u6b21"
	if !raw {
		start = "<div class=\"content\">" + start
	}
	if err := objects(x(start), prefix.Total, x(end)); err != nil {
		return err
	}
	start = "<br />\u60a8\u5df2\u8fde\u7eed\u7b7e\u5230\uff1a"
	if !raw {
		start = "<br/>\u60a8\u5df2\u8fde\u7eed\u7b7e\u5230\uff1a"
	}
	if err := objects(x(start), prefix.Streak, x("\u5929")); err != nil {
		return err
	}
	end = "\">\u67e5\u770b\u7b7e\u5230\u89c4\u5219</a><br />"
	if !raw {
		end = "\">\u67e5\u770b\u7b7e\u5230\u89c4\u5219</a></div><div class=\"content\">"
	}
	if err := strings(x("<br /><a href=\"Signin.aspx?Action=Rules&amp;Mod=Rules&amp;siteid="), prefix.SiteID, x("&amp;sid="), prefix.SID, x(end)); err != nil {
		return err
	}
	if err := write(func() (legacy.Text, error) {
		if prefix.Greetings == nil {
			return nil, legacy.ErrCLRNullString
		}
		if prefix.GreetingIndex < 0 || int64(prefix.GreetingIndex) >= int64(len(prefix.Greetings)) {
			return nil, auth.ErrWAPSigninHomeFaceIndex
		}
		return prefix.Greetings[prefix.GreetingIndex], nil
	}); err != nil {
		return err
	}
	if raw {
		err = strings(x("<br /><input type=\"text\" name=\"content\" value=\"\" /><br />\u8868\u60c5:"), home.FaceSelect,
			x("<anchor><go href=\"Signin.aspx?Action=index&amp;Mod=Signin&amp;siteid="), prefix.SiteID, x("&amp;sid="), prefix.SID,
			x("\" method=\"post\" accept-charset=\"utf-8\"><postfield name=\"content\" value=\"$(content)\" /><postfield name=\"FaceSelect\" value=\"$(FaceSelect)\" /></go>\u7b7e\u5230</anchor>"))
	} else {
		err = strings(x("<br/><form name=\"f\" action=\"Signin.aspx?Action=index&amp;Mod=Signin&amp;siteid="), prefix.SiteID, x("&amp;sid="), prefix.SID,
			x("\" method=\"post\"><textarea name=\"content\" rows=\"3\" style=\"width:100%\"></textarea><br/>\u8868\u60c5:"), home.FaceSelect,
			x("<input type=\"submit\" name=\"g\" value=\"\u7b7e\u5230\" /></form></div><div class=\"content\">"))
	}
	if err != nil {
		return err
	}
	if raw {
		err = strings(x("<br />"), common.Countdown, common.DayStar)
	} else {
		err = strings(common.Countdown, common.DayStar, x("</div><div class=\"title\">"))
	}
	if err != nil {
		return err
	}
	start, end = "<br />----------<br />\u5927\u5bb6\u7684\u5fc3\u60c5<br />", "\">\u67e5\u770b\u66f4\u591a&gt;&gt;</a><br />"
	if !raw {
		start, end = "\u5927\u5bb6\u7684\u5fc3\u60c5</div><div class=\"content\">", "\"><span style=\"color:red\">\u67e5\u770b\u66f4\u591a&gt;&gt;</span></a>"
	}
	if err := strings(x(start), home.AllNew, x("<a href=\"Signin.aspx?Action=Page&amp;Mod=New&amp;siteid="), prefix.SiteID, x("&amp;sid="), prefix.SID, x(end)); err != nil {
		return err
	}
	start = "----------<br />\u4eca\u65e5\u7b7e\u5230\u4e4b\u661f<br />"
	if !raw {
		start = "</div><div class=\"title\">\u4eca\u65e5\u7b7e\u5230\u4e4b\u661f</div><div class=\"content\">"
	}
	if err := strings(x(start), home.NewDay); err != nil {
		return err
	}
	start = "----------<br />\u7b7e\u5230\u98ce\u4e91\u699c<br />"
	if !raw {
		start, end = "</div><div class=\"title\">\u7b7e\u5230\u98ce\u4e91\u699c</div><div class=\"content\">", end+"</div>"
	}
	if err := strings(x(start), home.AllHot, x("<a href=\"Signin.aspx?Action=Page&amp;Mod=FengYun&amp;siteid="), prefix.SiteID, x("&amp;sid="), prefix.SID, x(end)); err != nil {
		return err
	}
	return renderWAPSigninFooter(prefix, p.WAPSigninPageShellSteps, raw, write, literal, concat)
}
