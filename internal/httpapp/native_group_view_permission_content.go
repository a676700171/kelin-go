package httpapp

import (
	htmltext "html"
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func NativeGroupViewLatestTextTail() *frontend.MemberProfileViewTextTail {
	return nativeProfileSourceTextTail()
}

// The ABI supports ordered text/images, not arbitrary stored class markup.
// Never flatten an unsupported formatted class into a falsely aligned page.
func NativeGroupViewClassNameDisplay(source legacy.Text) (*frontend.MyFileDisplayContent, error) {
	out := &frontend.MyFileDisplayContent{}
	z := html.NewTokenizer(strings.NewReader(source.String()))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		token := z.Token()
		if kind == html.TextToken {
			out.Parts = append(out.Parts, frontend.MyFileDisplayPart{Text: token.Data})
			continue
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			return nil, ErrNativeIdentityDefinitions
		}
		if token.Data == "br" && len(token.Attr) == 0 {
			out.Parts = append(out.Parts, frontend.MyFileDisplayPart{Text: "\n"})
			continue
		}
		if token.Data != "img" {
			return nil, ErrNativeIdentityDefinitions
		}
		img := &frontend.MyFileDisplayImage{}
		seen := map[string]bool{}
		for _, attr := range token.Attr {
			if attr.Namespace != "" || seen[attr.Key] {
				return nil, ErrNativeIdentityDefinitions
			}
			seen[attr.Key] = true
			switch attr.Key {
			case "src":
				img.URL = attr.Val
			case "alt":
				img.Alt = attr.Val
			default:
				return nil, ErrNativeIdentityDefinitions
			}
		}
		if !seen["src"] {
			return nil, ErrNativeIdentityDefinitions
		}
		out.Parts = append(out.Parts, frontend.MyFileDisplayPart{Image: img})
	}
	if z.Err() != io.EOF {
		return nil, z.Err()
	}
	return out, nil
}

func nativeGroupViewErrorContent(source legacy.Text) (*frontend.HomepageContent, error) {
	fragment, err := nativeMemberRulesFragment(source, true)
	if err != nil {
		return nil, err
	}
	return &frontend.HomepageContent{Template: fragment.Template, Values: fragment.Values}, nil
}

func nativeGroupViewPagerContent(source legacy.Text, state *auth.WAPToGroupViewState, page frontend.PageContext, bottom bool) (*frontend.HomepageContent, error) {
	if len(source) == 0 {
		return nil, nil
	}
	value := source.String()
	if bottom && state.Ver.String() == "1" {
		start := strings.Index(value, "<input title=")
		if start >= 0 {
			end := strings.Index(value[start:], "</anchor>")
			if end < 0 {
				return nil, ErrNativeIdentityDefinitions
			}
			end += start + len("</anchor>")
			current := strconv.FormatInt(state.CurrentPage, 10)
			url := nativeGroupViewPagerURL(state, page).String()
			want := `<input title="` + "\u8f93\u5165\u9875\u7801" + `" name="page" format="*N" size="3" maxlength="8" value="` + current + `"/><anchor><go href="` + url + `" method="get" accept-charset="utf-8"><postfield name="page" value="$(page)"/></go>` + "\u7ffb\u9875" + `</anchor>`
			if value[start:end] != want {
				return nil, ErrNativeIdentityDefinitions
			}
			// The actual WML go/postfield becomes an independent native HTML
			// GET form; the original query fields and page input are retained.
			var form strings.Builder
			form.WriteString(`<form name="go" method="get" action="` + frontend.GroupViewPermissionPath + `" accept-charset="utf-8"><input title="` + "\u8f93\u5165\u9875\u7801" + `" name="page" type="text" size="3" maxlength="8" value="` + current + `"/>`)
			for _, field := range []struct{ name, value string }{{"siteid", page.SiteID}, {"classid", page.ClassID}, {"toid", state.ToID.String()}, {"getTotal", strconv.FormatInt(state.Total, 10)}} {
				form.WriteString(`<input type="hidden" name="` + field.name + `" value="` + htmltext.EscapeString(field.value) + `"/>`)
			}
			form.WriteString(`<input type="submit" name="go" value="` + "\u7ffb\u9875" + `"/></form>`)
			value = value[:start] + form.String() + value[end:]
		}
	}
	fragment, err := nativeMemberRulesFragment(legacy.TextFromString(value), true)
	if err != nil {
		return nil, err
	}
	return &frontend.HomepageContent{Template: fragment.Template, Values: fragment.Values}, nil
}
