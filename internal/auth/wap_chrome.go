package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPChromeRandom interface {
	NextRange(min, max int) (int, error)
}

type WAPChromeSteps struct {
	KillNone            legacy.Text
	NewRandom           func() (WAPChromeRandom, error)
	ToWML               func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	IndexOf             WAPCultureIndexOf
	StartsWith          WAPCultureStartsWith
	OwnerID             func(any) (int64, error)
	Nickname            func(any) (legacy.Text, error)
	SiteName            func(any) (legacy.Text, error)
	ClassName           func(any) (legacy.Text, error)
	Observe             func(string)
	UnwrapLayoutChrome  bool
	UnwrapAllHTMLLayout bool
}

var ErrWAPChromeDependencies = errors.New("full WAP chrome dependencies are missing")

// ReadWAPNickname is the original user_Model getter's in-memory mutation,
// not HTML escaping or a database UPDATE. Null and empty remain distinct.
func ReadWAPNickname(raw *legacy.Text) (legacy.Text, error) {
	if raw == nil {
		return nil, legacy.ErrCLRNullString
	}
	// CLR Replace returns the original string object when no '&' is present.
	if *raw != nil && containsUnit(*raw, '&') {
		*raw = raw.Replace("&", "\uff06")
	}
	return *raw, nil
}

func wapChromeIndex(source legacy.Text, pattern string, p WAPChromeSteps) (int, error) {
	if source == nil {
		return 0, legacy.ErrCLRNullString
	}
	return p.IndexOf(source, legacy.TextFromString(pattern))
}

func wapChromeTrim(source legacy.Text) (legacy.Text, error) {
	if source == nil {
		return nil, legacy.ErrCLRNullString
	}
	return source.Trim(), nil
}

func wapChromeURL(w *WAPWMLContext, p WAPChromeSteps) (legacy.Text, error) {
	if w.URL == nil {
		return nil, legacy.ErrCLRNullString
	}
	absolute, err := p.StartsWith(w.URL, legacy.TextFromString("http://"))
	if err != nil {
		return nil, err
	}
	if absolute {
		return w.URL, nil
	}
	return concatWAPGateText(w.HTTPStart, w.URL, legacy.TextFromString("&amp;sid="), w.SID), nil
}

func wapChromeAppend(b *WAPTextBuffer, parts ...legacy.Text) {
	b.Text = append(b.Text, concatWAPGateText(parts...)...)
}

// ShowWAPTop preserves the original mutable context and metadata-only catch.
// ToWML and current-culture string searches must be explicitly bound before HTTP
// use; this is not the earlier empty-global PlainWAPTop approximation.
func ShowWAPTop(title legacy.Text, w *WAPWMLContext, p WAPChromeSteps) (*WAPTextBuffer, error) {
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.NewRandom == nil || p.ToWML == nil || p.IndexOf == nil || p.StartsWith == nil || p.OwnerID == nil || p.Nickname == nil || p.SiteName == nil || p.ClassName == nil {
		return nil, ErrWAPChromeDependencies
	}
	if w.Ver == nil {
		w.Ver = legacy.TextFromString("1")
		if p.Observe != nil {
			p.Observe("set-ver")
		}
	}
	if !textEqual(w.Ver, "1") && textEqual(p.KillNone, "1") {
		random, err := p.NewRandom()
		if err != nil {
			return nil, err
		}
		if random == nil {
			return nil, legacy.ErrCLRNullString
		}
		// The original random string is stored in an unread local. Preserve
		// constructor/Next ordering without inventing a URL/title cache buster.
		if _, err := random.NextRange(5000, 99999); err != nil {
			return nil, err
		}
	}
	b := &WAPTextBuffer{Text: legacy.Text{}}
	text := legacy.TextFromString
	appendString := func(value string) { wapChromeAppend(b, text(value)) }
	wml := textEqual(w.Ver, "1")
	xhtml := textEqual(w.Ver, "2")
	if wml {
		appendString("<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\n<wml>\n<head>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n")
		if w.Timer != nil && len(w.Timer) != 0 {
			url, err := wapChromeURL(w, p)
			if err != nil {
				return nil, err
			}
			// String.Parse happens after StartsWith; multiplication is unchecked.
			value, err := legacy.ParseInt64(w.Timer.String())
			if err != nil {
				return nil, err
			}
			wapChromeAppend(b, text(`</head><card id="main" ontimer="`), url, text(`" title="`), title, text(`"><timer value="`), text(strconv.FormatInt(value*10, 10)), text("\" />\n"))
		} else {
			wapChromeAppend(b, text(`</head><card id="main" title="`), title, text("\">\n"))
		}
		top, err := wapChromeTrim(w.GlobalTop)
		if err != nil {
			return nil, err
		}
		if len(top) != 0 {
			output, err := p.ToWML(w.GlobalTop, w)
			if err != nil {
				return nil, err
			}
			wapChromeAppend(b, text("<p>"), output, text("</p>"))
		}
		return b, nil
	}
	if xhtml {
		appendString("<?xml version=\"1.0\" encoding=\"UTF-8\"?><!DOCTYPE html PUBLIC \"-//WAPFORUM//DTD XHTML Mobile 1.0//EN\" \"http://www.wapforum.org/DTD/xhtml-mobile10.dtd\">\n<html xmlns=\"http://www.w3.org/1999/xhtml\">\n<head>\n<meta http-equiv=\"Content-Type\" content=\"application/xhtml+xml; charset=utf-8\"/>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n")
	} else {
		appendString("<html>\n<head>\n<meta http-equiv=\"Content-Type\" content=\"text/html;charset:utf-8\" />\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n<meta http-equiv=\"Pragma\" content=\"no-cache\"/>\n<meta http-equiv=\"Expires\" content=\"0\"/>\n")
	}
	appendString("<meta name=\"viewport\" content=\"width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=2.0\">\n")
	if w.Timer != nil && len(w.Timer) != 0 {
		url, err := wapChromeURL(w, p)
		if err != nil {
			return nil, err
		}
		wapChromeAppend(b, text(`<meta http-equiv="refresh" content="`), w.Timer, text(";url="), url, text("\" />\n"))
	}
	// Both original HTML branches swallow only the metadata block. Keep
	// already appended tags and mutations when a later getter/search fails.
	_ = wapChromeMetadata(b, w, p)
	index, err := wapChromeIndex(w.CSS, "]", p)
	if err != nil {
		return nil, err
	}
	css := w.CSS
	if index > 0 {
		css, err = p.ToWML(w.CSS, w)
		if err != nil {
			return nil, err
		}
		if css == nil {
			return nil, legacy.ErrCLRNullString
		}
		css = css.Replace("<br/>", "\r\n")
	}
	wapChromeAppend(b, css, text("\n<title>"), title, text("</title>\n"))
	if xhtml {
		appendString("</head>\n<body>\n")
	} else {
		appendString("</head><body>\n")
	}
	index, err = wapChromeIndex(w.GlobalTop, "]", p)
	if err != nil {
		return nil, err
	}
	top, err := wapChromeTrim(w.GlobalTop)
	if err != nil {
		return nil, err
	}
	if p.UnwrapLayoutChrome {
		top = unwrapWAPPageLayoutChrome(top, w, p.UnwrapAllHTMLLayout)
	}
	if index > 0 {
		top, err = p.ToWML(top, w)
		if err != nil {
			return nil, err
		}
	}
	wapChromeAppend(b, top)
	return b, nil
}

func wapChromeMetadata(b *WAPTextBuffer, w *WAPWMLContext, p WAPChromeSteps) error {
	text := legacy.TextFromString
	index, err := wapChromeIndex(w.CSS, "author", p)
	if err != nil {
		return err
	}
	if index < 0 {
		if w.Site == nil {
			return legacy.ErrCLRNullString
		}
		owner, err := p.OwnerID(w.Site)
		if err != nil {
			return err
		}
		if w.Site == nil {
			return legacy.ErrCLRNullString
		}
		nickname, err := p.Nickname(w.Site)
		if err != nil {
			return err
		}
		if w.Site == nil {
			return legacy.ErrCLRNullString
		}
		name, err := p.SiteName(w.Site)
		if err != nil {
			return err
		}
		wapChromeAppend(b, text(`<meta name="author" content="`), text(strconv.FormatInt(owner, 10)), text(","), nickname, text(","), name, text("\" />\r\n"))
	}
	index, err = wapChromeIndex(w.CSS, "keywords", p)
	if err != nil {
		return err
	}
	if index < 0 {
		if w.Class == nil {
			return legacy.ErrCLRNullString
		}
		name, err := p.ClassName(w.Class)
		if err != nil {
			return err
		}
		wapChromeAppend(b, text(`<meta name="keywords" content="`), name, text(","), w.Title, text(",3g,mp3,3g\u624b\u673a,3g\u95e8\u6237,3g\u5efa\u7ad9,\u624b\u673a\u4e0a\u7f51,\u624b\u673a\u770b\u7535\u5f71,\u624b\u673a\u6e38\u620f,\u624b\u673a\u770b\u5c0f\u8bf4,\u624b\u673a\u6d41\u5a92\u4f53,\u624b\u673a\u793e\u533a,\u624b\u673a\u4e0b\u8f7d,\u624b\u673a\u95e8\u6237,3G\u95e8\u6237\" />\r\n"))
	}
	index, err = wapChromeIndex(w.CSS, "description", p)
	if err != nil {
		return err
	}
	if index < 0 {
		if w.Site == nil {
			return legacy.ErrCLRNullString
		}
		name, err := p.SiteName(w.Site)
		if err != nil {
			return err
		}
		wapChromeAppend(b, text(`<meta name="description" content="`), name, text("\u2014\u2014\u624b\u673a\u4e0a\u7f51\u7b2c\u4e00\u7ad9\uff0c\u76f4\u63a5\u7528\u624b\u673a\u8f93\u5165\u7f51\u5740\uff1a"), w.HTTPStart, text("\uff0c\u83b7\u53d6\u7cbe\u5f693G\u5185\u5bb9\u3002\" />\r\n"))
	}
	return nil
}

func ShowWAPDown(w *WAPWMLContext, p WAPChromeSteps) (*WAPTextBuffer, error) {
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.ToWML == nil {
		return nil, ErrWAPChromeDependencies
	}
	wml := textEqual(w.Ver, "1")
	global, err := wapChromeTrim(w.GlobalDown)
	if err != nil {
		return nil, err
	}
	b := &WAPTextBuffer{Text: legacy.Text{}}
	if len(global) != 0 {
		source := w.GlobalDown
		if p.UnwrapLayoutChrome {
			unwrapped := unwrapWAPPageLayoutChrome(global, w, p.UnwrapAllHTMLLayout)
			if !slices.Equal(unwrapped, global) {
				source = unwrapped
			}
		}
		output, err := p.ToWML(source, w)
		if err != nil {
			return nil, err
		}
		if wml {
			wapChromeAppend(b, legacy.TextFromString("<p>"), output, legacy.TextFromString("</p>"))
		} else {
			wapChromeAppend(b, output)
		}
	}
	if wml {
		wapChromeAppend(b, legacy.TextFromString("\n</card>\n</wml>"))
	} else {
		wapChromeAppend(b, legacy.TextFromString("\n</body>\n</html>"))
	}
	return b, nil
}
