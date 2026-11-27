package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSigninAdminShellSteps struct {
	WAPSigninPageShellSteps
	ObjectConcat func([]any) (legacy.Text, error)
}

// The Admin renderer performs its own fresh permission reads. The saved Config
// supplies Greetings while the other fields use post-save display locals.
func RenderWAPSigninAdminShell(prefix *auth.WAPSigninPrefixState, admin *auth.WAPSigninAdminState, p WAPSigninAdminShellSteps) error {
	if prefix == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	equal := func(text legacy.Text, value string) bool { return text != nil && slices.Equal(text, x(value)) }
	if !equal(prefix.Action, "Admin") || p.Version == nil || p.Response == nil || p.ManagerLevel == nil {
		return ErrWAPSigninPageShellPending
	}
	version, err := p.Version()
	if err != nil {
		return err
	}
	raw := equal(version, "1")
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
	concat := func(parts ...legacy.Text) (legacy.Text, error) {
		if p.StringConcat == nil {
			return nil, ErrWAPSigninPageShellPending
		}
		return p.StringConcat(parts)
	}
	literal := func(text string) error { return write(func() (legacy.Text, error) { return x(text), nil }) }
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
	if manager {
		if admin == nil {
			return legacy.ErrCLRNullString
		}
		start, end := "<div class=\"title\">[", "]</div>"
		if raw {
			start, end = "\u7cfb\u7edf\u4fe1\u606f.[", "]"
		}
		if err := literal(start); err != nil {
			return err
		}
		index := equal(prefix.Mod, "") || equal(prefix.Mod, "index")
		back := "Admin"
		if index {
			back = "index"
		}
		if err := write(func() (legacy.Text, error) {
			return concat(x("<a href=\"Signin.aspx?Action="+back+"&amp;siteid="), prefix.SiteID, x("&amp;sid="), prefix.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))
		}); err != nil {
			return err
		}
		if err := literal(end); err != nil {
			return err
		}
		if !equal(admin.ErrorText, "") {
			if raw {
				if err := literal("<br />"); err != nil {
					return err
				}
			}
			if err := write(func() (legacy.Text, error) {
				start, end := "<div class=\"tip\">", "</div>"
				if raw {
					start, end = "<br />", "<br />"
				}
				return concat(x(start), admin.ErrorText, x(end))
			}); err != nil {
				return err
			}
		}
		mod := prefix.Mod.String()
		if index {
			mod = "index"
		}
		switch mod {
		case "index":
			if err := write(func() (legacy.Text, error) {
				return signinAdminStringSlots(signinAdminFormFragments(raw, "index"), []legacy.Text{prefix.SiteID, prefix.SID, prefix.SiteID, prefix.SID, prefix.SiteID, prefix.SID}, p.StringConcat)
			}); err != nil {
				return err
			}
		case "InfoSet":
			if err := write(func() (legacy.Text, error) {
				if prefix.Config == nil {
					return nil, legacy.ErrCLRNullString
				}
				values := []legacy.Text{prefix.Mod, prefix.SiteID, prefix.SID, prefix.Settings.SiteName, prefix.Settings.Face, prefix.Config.Greetings, prefix.Mod}
				if raw {
					values = []legacy.Text{prefix.Settings.SiteName, prefix.Settings.Face, prefix.Config.Greetings, prefix.Mod, prefix.SiteID, prefix.SID, prefix.Mod}
				}
				return signinAdminStringSlots(signinAdminFormFragments(raw, mod), values, p.StringConcat)
			}); err != nil {
				return err
			}
		case "CoinSet", "OtherSet":
			if err := write(func() (legacy.Text, error) {
				settings := prefix.Settings
				values := []any{settings.Coin, settings.Experience, settings.CoinIncrease, settings.ExperienceIncrease, settings.ALLCoinIncrease, settings.FirstSigninCoin, settings.FirstSigninExperience, settings.ALLFirstSigninCoin, settings.ALLFirstSigninExperience}
				if mod == "OtherSet" {
					values = []any{settings.SigninCap, settings.SigninFloor, settings.NewSigninTop, settings.StarSigninTop}
				}
				if raw {
					values = append(values, prefix.Mod, prefix.SiteID, prefix.SID, prefix.Mod)
				} else {
					values = append([]any{prefix.Mod, prefix.SiteID, prefix.SID}, append(values, prefix.Mod)...)
				}
				if p.ObjectConcat == nil {
					return nil, ErrWAPSigninPageShellPending
				}
				fragments := signinAdminFormFragments(raw, mod)
				parts := make([]any, 0, len(values)*2+1)
				for i, value := range values {
					parts = append(parts, x(fragments[i]), value)
				}
				parts = append(parts, x(fragments[len(values)]))
				return p.ObjectConcat(parts)
			}); err != nil {
				return err
			}
		default:
			message := "\u51fa\u9519\u5566\uff0cURL\u53c2\u6570\u6709\u8bef\uff0c\u5982\u679c\u60a8\u662f\u6b63\u5e38\u4f7f\u7528\u9047\u5230\u6b64\u95ee\u9898\uff0c\u8bf7\u8054\u7cfb\u7a0b\u5e8f\u5f00\u53d1\u5546\u3002"
			if raw {
				message += "<br />----------"
			} else {
				message = "<div class=\"tip\">" + message + "</div>"
			}
			if err := literal(message); err != nil {
				return err
			}
		}
	}
	return renderWAPSigninFooter(prefix, p.WAPSigninPageShellSteps, raw, write, literal, concat)
}

func signinAdminStringSlots(fragments []string, values []legacy.Text, concat func([]legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
	if concat == nil {
		return nil, ErrWAPSigninPageShellPending
	}
	parts := make([]legacy.Text, 0, len(values)*2+1)
	for i, value := range values {
		parts = append(parts, legacy.TextFromString(fragments[i]), value)
	}
	parts = append(parts, legacy.TextFromString(fragments[len(values)]))
	return concat(parts)
}
