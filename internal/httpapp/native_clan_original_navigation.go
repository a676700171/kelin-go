package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/frontend"
)

// Only page-navigation attributes are migrated. Actual original head, scripts,
// stylesheet resources, event handlers and outer containers are not projected
// through the generic fragment renderer or replaced with a native wrapper.
func (s *NativeClanService) migrateClanOriginalNavigation(ctx context.Context, request *http.Request, page nativeMemberResolvedPage, frame *nativeClanFrame, source string) (string, error) {
	if s == nil || ctx == nil || request == nil || request.URL == nil || source == "" || len(source) > nativeLayoutMaxSource || strings.Contains(source, "\x00") {
		return "", ErrNativeClanTerminalSource
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	root, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", err
	}
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			for index, attr := range n.Attr {
				if attr.Namespace != "" || !(n.Data == "a" && attr.Key == "href" || n.Data == "form" && attr.Key == "action") {
					continue
				}
				method := http.MethodGet
				if n.Data == "form" {
					method = strings.ToUpper(nativeLayoutAttribute(n, "method"))
					if method == "" {
						method = http.MethodGet
					}
				}
				target, e := s.clanOriginalNavigationTarget(ctx, request, page, frame, method, attr.Val)
				if e != nil {
					return e
				}
				n.Attr[index].Val = target
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := html.Render(&out, root); err != nil {
		return "", err
	}
	return out.String(), nil
}

func (s *NativeClanService) clanOriginalNavigationTarget(ctx context.Context, request *http.Request, page nativeMemberResolvedPage, frame *nativeClanFrame, method, source string) (string, error) {
	if strings.HasPrefix(source, "#") {
		return source, nil
	}
	u, err := url.Parse(source)
	if err != nil || u.User != nil || strings.ContainsAny(source, "\\\r\n\x00") {
		return "", ErrNativeClanTerminalSource
	}
	// These are original external/client behaviours, not local route aliases.
	if u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return source, nil
	}
	if u.Host != "" && !strings.EqualFold(u.Host, request.Host) {
		return source, nil
	}
	u.Scheme, u.Host = "", ""
	if !strings.HasPrefix(u.Path, "/") {
		base := &url.URL{Path: request.URL.Path}
		u = base.ResolveReference(u)
	}
	local := u.String()
	if target, e := frontend.NativePageURL(local); e == nil {
		parsed, e := url.Parse(target)
		if e == nil && (frame != nil && frame.OriginalNativeDescriptor(method, target, page.context) || s.Controls != nil && s.Controls.OriginalGamesControlInstalled(method, parsed.Path)) {
			return target, nil
		}
	}
	if path, ok := nativeClanOriginalSourcePath(u.Path); ok {
		u.Path, u.RawPath = path, ""
		if s.Controls == nil || !s.Controls.OriginalGamesControlInstalled(method, path) {
			return "", ErrNativeClanTerminalSource
		}
		return u.String(), nil
	}
	if target, e := nativeHomepageStoredNavigation(local); e == nil {
		parsed, e := url.Parse(target)
		if e == nil && s.Controls != nil && s.Controls.OriginalGamesControlInstalled(method, parsed.Path) {
			return target, nil
		}
	}
	if target, e := nativeHomepageForumStoredTarget(local, page.context); e == nil && method == http.MethodGet {
		return target, nil
	}
	if _, owned := nativeHomepageModulePath(local); owned && method == http.MethodGet && s.ModuleTargets != nil {
		return s.ModuleTargets.ResolveNativeHomepageModuleTarget(ctx, local, page.context)
	}
	return "", errors.New("original Clan chrome navigation has no registered native Go control")
}

func nativeClanOriginalSourcePath(path string) (string, bool) {
	for _, kind := range []frontend.ClanPageKind{
		frontend.ClanIndex, frontend.ClanInfo, frontend.ClanMain, frontend.ClanList, frontend.ClanHome, frontend.ClanProfile, frontend.ClanRule, frontend.ClanApp, frontend.ClanCreate, frontend.ClanJoin, frontend.ClanSetup, frontend.ClanAdmins, frontend.ClanMembers, frontend.ClanRequests, frontend.ClanDeleteMember, frontend.ClanDissolve, frontend.ClanQuit, frontend.ClanArena, frontend.ClanArenaChat, frontend.ClanChat, frontend.ClanPrivateChat, frontend.ClanDeleteChat, frontend.ClanAttack, frontend.ClanBuyMembers, frontend.ClanBuyPower, frontend.ClanBuyAdminPower, frontend.ClanConfig,
	} {
		target := nativeClanPath(kind)
		if strings.EqualFold(path, target) || strings.EqualFold(path, strings.TrimSuffix(target, ".html")+".aspx") {
			return target, true
		}
	}
	return "", false
}
