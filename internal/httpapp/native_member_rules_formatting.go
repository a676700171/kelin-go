package httpapp

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberRulesFormatting = errors.New("native member rules reached an unbound or unsafe formatter")

// Main binds the real original-context builder and native ToWML producers.
// Never substitute identity callbacks or error.Error() as a CLR stack string.
type NativeMemberRulesFormatting struct {
	WML           func(context.Context, NativeMemberRulesFrame) (*auth.WAPWMLContext, error)
	ToWML         auth.WAPToWMLSteps
	StepBuilder   func(context.Context, NativeMemberRulesFrame) (auth.WAPToWMLSteps, error)
	ExceptionText func(error) (legacy.Text, error)
}

func (f NativeMemberRulesFormatting) context(ctx context.Context, frame NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
	if f.WML == nil || frame.Site == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	wml, err := f.WML(ctx, frame)
	if err != nil {
		return nil, err
	}
	userID := int64(0)
	if frame.User != nil {
		userID = frame.User.UserID
	}
	if wml == nil || wml.Site != frame.Site || wml.SiteID.String() != frame.Page.SiteID ||
		wml.ClassID.String() != frame.Page.ClassID || wml.SID.String() != frame.Page.SID ||
		wml.UserID.String() != strconv.FormatInt(userID, 10) || wml.Ver.String() != frame.Display.Ver.String() ||
		wml.Lang.String() != frame.Display.Lang.String() {
		return nil, ErrNativeMemberRulesFormatting
	}
	if frame.User == nil {
		if !nativeMemberLoginMissing(wml.User) {
			return nil, ErrNativeMemberRulesFormatting
		}
	} else {
		user, ok := wml.User.(*auth.WAPUserModel)
		if !ok || user == nil || user.UserID != frame.User.UserID || user.SiteID != frame.User.SiteID ||
			user.SiteID != frame.Site.SiteID {
			return nil, ErrNativeMemberRulesFormatting
		}
	}
	if frame.Class == nil {
		if !nativeMemberLoginMissing(wml.Class) {
			return nil, ErrNativeMemberRulesFormatting
		}
	} else {
		class, ok := wml.Class.(*auth.WAPClassModel)
		if !ok || class == nil || class.ClassID != frame.Class.ClassID || class.UserID != frame.Class.UserID ||
			class.UserID != frame.Site.SiteID {
			return nil, ErrNativeMemberRulesFormatting
		}
	}
	return wml, nil
}

func nativeMemberRulesImageProjection(source auth.NativeMemberRulesImageSection) (frontend.MemberRulesImageSection, error) {
	result := frontend.MemberRulesImageSection{Failure: frontend.MemberRulesFailure(source.Failure)}
	if source.Tail != nil && errors.Is(source.Tail, legacy.ErrCLRRuleFormatPending) {
		return result, source.Tail
	}
	for _, row := range source.Rows {
		z := html.NewTokenizer(strings.NewReader(row.Markup.String()))
		var prefix strings.Builder
		image, lineBreak := false, false
		out := frontend.MemberRulesImageRow{}
		for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
			token := z.Token()
			if kind == html.TextToken && !image {
				prefix.WriteString(token.Data)
				continue
			}
			if kind == html.TextToken && token.Data == "" {
				continue
			}
			if (kind == html.StartTagToken || kind == html.SelfClosingTagToken) && token.Data == "img" && !image {
				if len(token.Attr) != 2 {
					return result, ErrNativeMemberRulesFormatting
				}
				seen := map[string]bool{}
				for _, attr := range token.Attr {
					if seen[attr.Key] || attr.Namespace != "" {
						return result, ErrNativeMemberRulesFormatting
					}
					seen[attr.Key] = true
					switch attr.Key {
					case "src":
						out.Image.URL = attr.Val
					case "alt":
						out.Image.Alt = attr.Val
					default:
						return result, ErrNativeMemberRulesFormatting
					}
				}
				if !seen["src"] || !seen["alt"] {
					return result, ErrNativeMemberRulesFormatting
				}
				image = true
				continue
			}
			if (kind == html.StartTagToken || kind == html.SelfClosingTagToken) && token.Data == "br" && image && !lineBreak && len(token.Attr) == 0 {
				lineBreak = true
				continue
			}
			return result, ErrNativeMemberRulesFormatting
		}
		if z.Err() != io.EOF || !image || !lineBreak || !strings.HasSuffix(prefix.String(), ":") {
			return result, ErrNativeMemberRulesFormatting
		}
		out.Range = strings.TrimSuffix(prefix.String(), ":")
		result.Rows = append(result.Rows, out)
	}
	return result, nil
}

// Stored markup is parsed, then every text/attribute becomes an escaped value
// in a new native definition. Raw braces cannot become Go template directives.
func nativeMemberRulesInline(source legacy.Text) (*frontend.BookListFragment, error) {
	return nativeMemberRulesFragment(source, false)
}

func nativeMemberRulesFragment(source legacy.Text, block bool) (*frontend.BookListFragment, error) {
	value := source.String()
	if !utf8.ValidString(value) || len(value) > 256<<10 || strings.Contains(value, "<%") || nativeLayoutToken.MatchString(value) {
		return nil, ErrNativeMemberRulesFormatting
	}
	allowed := map[string]bool{"span": true, "font": true, "b": true, "strong": true, "i": true, "em": true, "u": true, "s": true, "strike": true, "small": true, "big": true, "br": true, "sub": true, "sup": true, "img": true}
	attrs := map[string]bool{"color": true, "size": true, "face": true, "class": true, "style": true, "src": true, "alt": true, "width": true, "height": true, "title": true}
	if block {
		for _, tag := range []string{"div", "p", "a", "hr", "ul", "ol", "li", "table", "tbody", "thead", "tfoot", "tr", "td", "th", "caption", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "code", "form", "input", "button", "label", "select", "option", "textarea"} {
			allowed[tag] = true
		}
		for _, attr := range []string{"href", "id", "data-link-key", "aria-disabled", "method", "action", "name", "value", "type", "checked", "selected", "rows", "cols", "placeholder", "accept-charset", "enctype", "for", "colspan", "rowspan", "align", "valign", "border", "cellspacing", "cellpadding", "target", "rel", "lang", "dir", "tabindex", "role", "disabled", "readonly", "required", "multiple", "maxlength", "min", "max", "step", "autocomplete", "download"} {
			attrs[attr] = true
		}
	}
	fragment := &frontend.BookListFragment{Values: map[string]string{}}
	var definition strings.Builder
	bind := func(value string) string {
		key := "v" + strconv.Itoa(len(fragment.Values))
		fragment.Values[key] = value
		return "{{.Values." + key + "}}"
	}
	z := html.NewTokenizer(strings.NewReader(value))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		token := z.Token()
		if kind == html.TextToken {
			definition.WriteString(bind(token.Data))
			continue
		}
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken || !allowed[token.Data] {
			return nil, ErrNativeMemberRulesFormatting
		}
		if kind == html.EndTagToken {
			definition.WriteString("</" + token.Data + ">")
			continue
		}
		definition.WriteString("<" + token.Data)
		seen := map[string]bool{}
		for _, attr := range token.Attr {
			if !(attrs[attr.Key] || block && (strings.HasPrefix(attr.Key, "data-") || strings.HasPrefix(attr.Key, "aria-"))) || seen[attr.Key] || attr.Namespace != "" {
				return nil, ErrNativeMemberRulesFormatting
			}
			seen[attr.Key] = true
			definition.WriteString(" " + attr.Key + "=\"" + bind(attr.Val) + "\"")
		}
		if kind == html.SelfClosingTagToken {
			definition.WriteString("/>")
		} else {
			definition.WriteString(">")
		}
	}
	if z.Err() != io.EOF {
		return nil, z.Err()
	}
	if definition.Len() == 0 {
		definition.WriteString(bind(""))
	}
	fragment.Template = definition.String()
	return fragment, nil
}

// Only TEXT and the custom-view raw insertion use individual inline projection.
// The normal modern page is handled by levelBody, never per-cell ToWML.
func (f NativeMemberRulesFormatting) levelProjection(ctx context.Context, frame NativeMemberRulesFrame, source auth.NativeMemberRulesLevelSection) (frontend.MemberRulesLevelSection, error) {
	result := frontend.MemberRulesLevelSection{Failure: frontend.MemberRulesFailure(source.Failure)}
	if frame.Display.Ver.String() != "1" && frame.CustomLayout == nil {
		return result, ErrNativeMemberRulesFormatting
	}
	for _, row := range source.Rows {
		title, level := row.Title, row.Level
		// This native inline domain cannot join dynamic producers across row or
		// title/level boundaries. Reject them instead of falsely confirming raw.
		if nativeLayoutToken.MatchString(title.String()) || nativeLayoutToken.MatchString(level.String()) {
			return result, ErrNativeMemberRulesFormatting
		}
		titleFragment, err := nativeMemberRulesInline(title)
		if err != nil {
			return result, err
		}
		levelFragment, err := nativeMemberRulesInline(level)
		if err != nil {
			return result, err
		}
		result.Rows = append(result.Rows, frontend.MemberRulesLevelRow{Range: row.Range.String(), Title: titleFragment, Level: levelFragment})
	}
	text, err := f.levelException(frame, source)
	if err != nil {
		return result, err
	}
	result.ExceptionText = text.String()
	return result, nil
}

func (f NativeMemberRulesFormatting) levelException(frame NativeMemberRulesFrame, source auth.NativeMemberRulesLevelSection) (legacy.Text, error) {
	if source.Failure != auth.NativeMemberRulesConfigurationError || frame.Display.Ver.String() == "1" {
		return legacy.Text{}, nil
	}
	if source.Tail == nil || f.ExceptionText == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	text, err := f.ExceptionText(source.Tail)
	if err != nil {
		return nil, err
	}
	if len(text) == 0 {
		return nil, ErrNativeMemberRulesFormatting
	}
	return text, nil
}
