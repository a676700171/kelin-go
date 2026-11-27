package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSigninRulesShellSteps struct {
	WAPSigninPageShellSteps
	ObjectConcat func([]any) (legacy.Text, error)
}

// F Rules writes one object[31] Concat after the common page prefix. Ratios
// remain original strings; the displayed cap is ALLCoinIncrease, not SigninCap.
func RenderWAPSigninRulesShell(prefix *auth.WAPSigninPrefixState, p WAPSigninRulesShellSteps) error {
	if prefix == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	if !slices.Equal(prefix.Action, x("Rules")) {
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
	if err := write(func() (legacy.Text, error) {
		if p.ObjectConcat == nil {
			return nil, ErrWAPSigninPageShellPending
		}
		br := "<br />"
		start := "\u7b7e\u5230\u89c4\u5219.[<a href=\"Signin.aspx?Action=index&amp;siteid="
		back := "\">\u8fd4\u56de\u4e0a\u7ea7</a>]" + br + "*\u9996\u6b21\u7b7e\u5230\u8d60\u9001\u9884\u8bbe\u7684"
		parameters := "\u500d\u7ecf\u9a8c" + br + "*\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u8005\u8d60\u9001\u52cb\u7ae0" + br + "*\u4e00\u5929\u53ea\u9001\u51fa\u4e00\u6b21\u52cb\u7ae0" + br + "*\u6240\u6709\u5956\u52b1\u6761\u4ef6\u53ef\u4ee5\u53e0\u52a0" + br + "\u53c2\u6570\u8bbe\u7f6e" + br + "\u57fa\u7840\u503c\uff1a"
		end := "\u500d\u7ecf\u9a8c+\u591c\u732b\u52cb\u7ae0\u4e00\u679a" + br
		if !raw {
			br = "<br/>"
			start = "<div class=\"title\">" + start
			back = "\">\u8fd4\u56de\u4e0a\u7ea7</a>]</div><div class=\"content\">*\u9996\u6b21\u7b7e\u5230\u8d60\u9001\u9884\u8bbe\u7684"
			parameters = "\u500d\u7ecf\u9a8c" + br + "*\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u8005\u8d60\u9001\u52cb\u7ae0" + br + "*\u4e00\u5929\u53ea\u9001\u51fa\u4e00\u6b21\u52cb\u7ae0" + br + "*\u6240\u6709\u5956\u52b1\u6761\u4ef6\u53ef\u4ee5\u53e0\u52a0</div><div class=\"title\">\u53c2\u6570\u8bbe\u7f6e</div><div class=\"content\">\u57fa\u7840\u503c\uff1a"
			end = "\u500d\u7ecf\u9a8c+\u591c\u732b\u52cb\u7ae0\u4e00\u679a</div>"
		}
		settings := prefix.Settings
		parts := []any{x(start), prefix.SiteID, x("&amp;sid="), prefix.SID, x(back),
			settings.FirstSigninCoin, x("\u500d\u5e01\uff0c"), settings.FirstSigninExperience,
			x("\u500d\u7ecf\u9a8c" + br + "*\u6bcf\u8fde\u7eed\u7b7e\u5230\u4e00\u5929\u5219\u9012\u589e\u5e01\u3001\u7ecf\u9a8c\uff0c\u53ea\u8981\u60a8\u6bcf\u5929\u575a\u6301\u7b7e\u5230\uff0c\u90a3\u4e48\u6bcf\u5929\u83b7\u5f97\u7684\u5956\u52b1\u90fd\u8981\u6bd4\u524d\u4e00\u5929\u4e30\u539a\uff01" + br + "*\u8fbe\u5230\u4e0a\u9650\u503c\u540e\u4e0d\u518d\u9012\u589e" + br + "*\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u8005\u83b7\u5f97\u7b7e\u5230\u4e4b\u661f\uff0c\u5c55\u793a\u4e00\u5929" + br + "*\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u8005\u5956\u52b1"),
			settings.ALLFirstSigninCoin, x("\u500d\u5e01\uff0c"), settings.ALLFirstSigninExperience, x(parameters),
			settings.Coin, x("\u5e01/"), settings.Experience, x("\u7ecf\u9a8c" + br + "\u6bcf\u65e5\u9012\u589e\uff1a"),
			settings.CoinIncrease, x("\u500d\u5e01/"), settings.ExperienceIncrease, x("\u500d\u7ecf\u9a8c" + br + "\u9012\u589e\u4e0a\u9650\uff1a"),
			settings.ALLCoinIncrease, x("\u5929" + br + "\u9996\u6b21\u7b7e\u5230\u5956\u52b1\uff1a"), settings.FirstSigninCoin,
			x("\u500d\u5e01/"), settings.FirstSigninExperience, x("\u500d\u7ecf\u9a8c" + br + "\u5168\u7ad9\u5f53\u5929\u9996\u4e2a\u7b7e\u5230\u5956\u52b1\uff1a" + br),
			settings.ALLFirstSigninCoin, x("\u500d\u5e01/"), settings.ALLFirstSigninExperience, x(end)}
		return p.ObjectConcat(parts)
	}); err != nil {
		return err
	}
	return renderWAPSigninFooter(prefix, p.WAPSigninPageShellSteps, raw, write, literal, concat)
}
