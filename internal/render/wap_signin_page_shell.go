package render

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPSigninPageShellPending = errors.New("original signin Page shell dependency is pending")

type WAPSigninPageShellSteps struct {
	Response     func() (func(legacy.Text) error, error)
	Version      func() (legacy.Text, error)
	ManagerLevel func() (legacy.Text, error)
	WML          func() (*auth.WAPWMLContext, error)
	GetVS        func(*auth.WAPWMLContext) (legacy.Text, error)
	Down         func(*auth.WAPWMLContext) (legacy.Text, error)
	StringConcat func([]legacy.Text) (legacy.Text, error)
}

// The caller has completed F's producer and showTop. This is the original
// Page body and common footer, not a template conversion or a new lifecycle.
func RenderWAPSigninPageShell(prefix *auth.WAPSigninPrefixState, rows *auth.WAPSigninRenderState, p WAPSigninPageShellSteps) error {
	x := legacy.TextFromString
	equal := func(text legacy.Text, value string) bool { return text != nil && slices.Equal(text, x(value)) }
	if prefix == nil || rows == nil {
		return legacy.ErrCLRNullString
	}
	if !equal(prefix.Action, "Page") {
		return ErrWAPSigninPageShellPending
	}
	if p.Version == nil || p.Response == nil {
		return ErrWAPSigninPageShellPending
	}
	version, err := p.Version()
	if err != nil {
		return err
	}
	raw := equal(version, "1")
	concat := func(parts ...legacy.Text) (legacy.Text, error) {
		if p.StringConcat == nil {
			return nil, ErrWAPSigninPageShellPending
		}
		return p.StringConcat(parts)
	}
	// Each Response receiver is evaluated before its arguments, exactly as in
	// the IL. A later helper failure must not discard already-written fragments.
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
	literal := func(value string) error {
		return write(func() (legacy.Text, error) { return x(value), nil })
	}
	name := ""
	if equal(prefix.Mod, "New") {
		name = "\u6700\u65b0\u7b7e\u5230"
	} else if equal(prefix.Mod, "FengYun") {
		name = "\u7b7e\u5230\u98ce\u4e91\u699c"
	}
	if name == "" {
		message := "\u51fa\u9519\u5566\uff0cURL\u53c2\u6570\u6709\u8bef\uff0c\u5982\u679c\u60a8\u662f\u6b63\u5e38\u4f7f\u7528\u9047\u5230\u6b64\u95ee\u9898\uff0c\u8bf7\u8054\u7cfb\u7a0b\u5e8f\u5f00\u53d1\u5546\u3002"
		if raw {
			message += "<br />----------"
		} else {
			message = "<div class=\"tip\">" + message + "</div>"
		}
		if err := literal(message); err != nil {
			return err
		}
	} else {
		start, end := name+".[<a href=\"Signin.aspx?Action=index&amp;siteid=", "\">\u8fd4\u56de\u4e0a\u7ea7</a>]<br />----------<br />"
		if !raw {
			start, end = "<div class=\"title\">"+start, "\">\u8fd4\u56de\u4e0a\u7ea7</a>]</div>"
		}
		if err := write(func() (legacy.Text, error) {
			return concat(x(start), prefix.SiteID, x("&amp;sid="), prefix.SID, x(end))
		}); err != nil {
			return err
		}
		for _, fragment := range []legacy.Text{rows.Rows, rows.Pager} {
			if err := write(func() (legacy.Text, error) {
				if raw {
					return fragment, nil
				}
				return concat(x("<div class=\"content\">"), fragment, x("</div>"))
			}); err != nil {
				return err
			}
		}
	}
	return renderWAPSigninFooter(prefix, p, raw, write, literal, concat)
}

func renderWAPSigninFooter(prefix *auth.WAPSigninPrefixState, p WAPSigninPageShellSteps, raw bool,
	write func(func() (legacy.Text, error)) error, literal func(string) error,
	concat func(...legacy.Text) (legacy.Text, error)) error {
	x := legacy.TextFromString
	equal := func(text legacy.Text, value string) bool { return text != nil && slices.Equal(text, x(value)) }
	if p.ManagerLevel == nil {
		return ErrWAPSigninPageShellPending
	}
	level, err := p.ManagerLevel()
	if err != nil {
		return err
	}
	manager := equal(level, "00")
	if !manager {
		level, err = p.ManagerLevel()
		if err != nil {
			return err
		}
		manager = equal(level, "01")
	}
	if manager && !equal(prefix.Action, "Admin") {
		start, end := "<br />\u3010<a href=\"Signin.aspx?Action=Admin&amp;Mod=index&amp;siteid=", "\">\u7b7e\u5230\u540e\u53f0\u7ba1\u7406</a>\u3011"
		if !raw {
			start, end = "<div class=\"content\">\u3010<a href=\"Signin.aspx?Action=Admin&amp;Mod=index&amp;siteid=", end+"</div>"
		}
		if err := write(func() (legacy.Text, error) {
			return concat(x(start), prefix.SiteID, x("&amp;sid="), prefix.SID, x(end))
		}); err != nil {
			return err
		}
	}
	if !raw {
		if err := literal("<div class=\"mylink\">"); err != nil {
			return err
		}
	}
	if err := write(func() (legacy.Text, error) {
		if p.WML == nil || p.GetVS == nil {
			return nil, ErrWAPSigninPageShellPending
		}
		wml, err := p.WML()
		if err != nil {
			return nil, err
		}
		return p.GetVS(wml)
	}); err != nil {
		return err
	}
	if !raw {
		if err := literal("</div>"); err != nil {
			return err
		}
	}
	return write(func() (legacy.Text, error) {
		if p.WML == nil || p.Down == nil {
			return nil, ErrWAPSigninPageShellPending
		}
		wml, err := p.WML()
		if err != nil {
			return nil, err
		}
		return p.Down(wml)
	})
}
