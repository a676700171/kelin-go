package httpapp

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeHomepageStyleReader interface {
	GetNativeWAPStylePresentation(context.Context, legacy.Text, legacy.Text) (*repository.NativeWAPStylePresentation, error)
}

type NativeHomepageStyleSelection struct {
	Found           bool
	ID, SiteID      int64
	StyleWasSQLNull bool
}

type NativeHomepageStylePlan struct {
	Stylesheets    []string
	InlineCSS      []string
	OmittedScripts []string
	SelectedStyle  *NativeHomepageStyleSelection
	OriginalSource legacy.Text
}

// Read the selected live WAP CSS definition. Only display stylesheet resources
// and validated static CSS enter the page; stored script tags never execute.
func (s NativeHomepageService) style(ctx context.Context, page nativeMemberResolvedPage) (NativeHomepageStylePlan, error) {
	if s.Style == nil {
		return NativeHomepageStylePlan{}, ErrNativeMemberPageSource
	}
	row, err := s.Style.GetNativeWAPStylePresentation(ctx, legacy.TextFromString(page.context.SiteID), page.envelope.SIDFields.CS)
	if err != nil {
		return NativeHomepageStylePlan{}, err
	}
	if row == nil {
		return NativeHomepageStylePlan{}, ErrNativeMemberPageSource
	}
	source := row.Style.String()
	if strings.Contains(source, "[width]") {
		width := page.display.Width.String()
		if width == "0" {
			width = "100%"
		}
		source = strings.ReplaceAll(source, "[width]", width)
	}
	plan, err := nativeHomepageStyleDefinition(source)
	if err != nil {
		return plan, err
	}
	// Identity belongs to this CSS read, not to a separate global header source.
	plan.SelectedStyle = &NativeHomepageStyleSelection{
		Found: row.Found, ID: row.ID, SiteID: row.SiteID, StyleWasSQLNull: row.StyleWasSQLNull,
	}
	// Retain the exact selected source after its original width substitution.
	// Clan's original chrome consumes this read, not a second CSS selection.
	plan.OriginalSource = legacy.TextFromString(source)
	return plan, nil
}

func nativeHomepageStyleDefinition(source string) (NativeHomepageStylePlan, error) {
	var plan NativeHomepageStylePlan
	if len(source) > nativeLayoutMaxSource || strings.Contains(source, "{{") || strings.Contains(source, "<%") {
		return plan, ErrNativeHomepagePending
	}
	z := html.NewTokenizer(strings.NewReader(source))
	seen := map[string]bool{}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return plan, z.Err()
			}
			break
		}
		token := z.Token()
		if kind == html.TextToken {
			if strings.TrimSpace(token.Data) != "" {
				return plan, fmt.Errorf("%w: text outside selected style definition", ErrNativeHomepagePending)
			}
			continue
		}
		if kind == html.CommentToken || kind == html.EndTagToken {
			continue
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			return plan, ErrNativeHomepagePending
		}
		for _, attr := range token.Attr {
			if strings.HasPrefix(attr.Key, "on") || attr.Key == "runat" {
				return plan, ErrNativeHomepagePending
			}
		}
		node := &html.Node{Attr: token.Attr}
		switch token.Data {
		case "link":
			href := nativeLayoutAttribute(node, "href")
			u, err := url.Parse(href)
			if err != nil || !strings.EqualFold(nativeLayoutAttribute(node, "rel"), "stylesheet") || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" ||
				!strings.HasPrefix(u.Path, "/") || !strings.HasSuffix(strings.ToLower(u.Path), ".css") || strings.Contains(strings.ToLower(href), ".aspx") || strings.ContainsAny(href, "\\\r\n\x00") {
				return plan, fmt.Errorf("%w: selected nonlocal stylesheet", ErrNativeHomepagePending)
			}
			if !seen[href] {
				seen[href] = true
				plan.Stylesheets = append(plan.Stylesheets, href)
			}
		case "style":
			if z.Next() != html.TextToken {
				return plan, ErrNativeHomepagePending
			}
			css := z.Token().Data
			if err := nativeHomepageCSS(css); err != nil {
				return plan, err
			}
			plan.InlineCSS = append(plan.InlineCSS, css)
		case "script":
			path := nativeLayoutAttribute(node, "src")
			u, err := url.Parse(path)
			if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/") || !strings.HasSuffix(strings.ToLower(u.Path), ".js") {
				return plan, fmt.Errorf("%w: selected inline/nonlocal script requires native presentation migration", ErrNativeHomepagePending)
			}
			plan.OmittedScripts = append(plan.OmittedScripts, path)
		default:
			return plan, fmt.Errorf("%w: selected style element %s", ErrNativeHomepagePending, token.Data)
		}
	}
	plan.Stylesheets = slices.Clone(plan.Stylesheets)
	return plan, nil
}
