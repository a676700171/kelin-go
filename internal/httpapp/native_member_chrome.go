package httpapp

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeMemberLayoutModelReader interface {
	GetNativePageLayoutModels(context.Context, int64) ([]*auth.WAPReferencePageModel, error)
}

type NativeMemberChromeRequest struct {
	Site    *auth.SiteInfo
	Class   *auth.ClassInfo
	Page    frontend.PageContext
	Path    string
	Version string
}

type NativeMemberChromePlan struct {
	Header                *frontend.NativeHeaderPresentation
	Footer                *frontend.NativeFooterPresentation
	Breadcrumbs           []frontend.NativeBreadcrumbItem
	TopSource, DownSource string
	TopSHA256, DownSHA256 string
	PageModelsRead        int
	ClanOriginal          *NativeClanOriginalChrome
}

type NativeMemberChromeReader interface {
	ReadNativeMemberChrome(context.Context, NativeMemberChromeRequest) (NativeMemberChromePlan, error)
}

// Chrome has a separate source from CSS: selected page models override site
// slots 10/11, then scoped getwml blocks resolve those slots into display data.
type NativeMemberChromeSource struct {
	Models   NativeMemberLayoutModelReader
	WML      NativeHomepageWMLReader
	Classes  NativeMemberClassReader
	Settings *legacy.AppSettings
	Matching auth.WAPCultureSteps
}

func (s NativeMemberChromeSource) ReadNativeMemberChrome(ctx context.Context, req NativeMemberChromeRequest) (NativeMemberChromePlan, error) {
	var plan NativeMemberChromePlan
	selectedSite, siteErr := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(req.Page.SiteID))
	if ctx == nil || req.Site == nil || s.Models == nil || s.Settings == nil ||
		siteErr != nil || req.Site.SiteID <= 0 || selectedSite != req.Site.SiteID || !strings.HasPrefix(req.Path, "/") {
		return plan, ErrNativeMemberPageSource
	}
	classID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(req.Page.ClassID))
	if err != nil || classID < 0 || req.Class != nil && (req.Class.ClassID != classID || req.Class.UserID != req.Site.SiteID) {
		return plan, ErrNativeMemberPageSource
	}
	models, err := s.Models.GetNativePageLayoutModels(ctx, req.Site.SiteID)
	if err != nil {
		return plan, err
	}
	plan.PageModelsRead = len(models)
	x := legacy.TextFromString
	mode := &auth.WAPReferencePageModeState{SiteID: x(req.Page.SiteID), ClassID: x(req.Page.ClassID), Top: x(""), Down: x(""), Center: x("")}
	parent := int64(-1)
	if req.Class != nil {
		parent = req.Class.ParentID
	}
	function := strings.Split(strings.TrimPrefix(req.Path, "/"), "/")[0]
	function = strings.TrimSuffix(function, ".html")
	if function == "" {
		function = "wapindex"
	}
	if err := auth.GetWAPReferenceTopDownCenter(mode, x(function), mode.ClassID, x(strconv.FormatInt(parent, 10)), x(req.Version), auth.WAPReferencePageModeSteps{
		Models: func(legacy.Text) ([]*auth.WAPReferencePageModel, error) { return models, nil },
		// Native routes are owned by Go. Suppress only the obsolete Server.Transfer
		// branch; the original version/class/function/rank selection remains intact.
		RequestValue: func(legacy.Text) (legacy.Text, error) { return x("1"), nil },
		Culture:      s.Matching,
		Ancestors: func(site legacy.Text, count int32, class, parent legacy.Text) (legacy.Text, error) {
			return s.ancestors(ctx, site, count, parent)
		},
		Include: func(source, ver, site legacy.Text, _ int64, _ *auth.WAPWMLContext) (legacy.Text, error) {
			if strings.Contains(strings.ToLower(source.String()), "[/include]") || strings.Contains(source.String(), "<%") {
				return nil, ErrNativeMemberPagePending
			}
			text := strings.ReplaceAll(source.String(), "[alltop]", legacy.WAPSiteDefault(x(req.Site.Version), 10).String())
			text = strings.ReplaceAll(text, "[alldown]", legacy.WAPSiteDefault(x(req.Site.Version), 11).String())
			return x(text), nil
		},
	}); err != nil {
		return NativeMemberChromePlan{}, err
	}
	versionTop, versionDown := legacy.WAPSiteDefault(x(req.Site.Version), 10), legacy.WAPSiteDefault(x(req.Site.Version), 11)
	if len(mode.Top) != 0 {
		versionTop = mode.Top
	}
	if len(mode.Down) != 0 {
		versionDown = mode.Down
	}
	globals := map[string]legacy.Text{}
	global := func(name string) (string, error) {
		value, err := s.Settings.GetAppString(x(name))
		if err != nil {
			return "", err
		}
		globals[name] = slices.Clone(value)
		return value.Trim().String(), nil
	}
	top, err := global("KL_PAGE_TOP")
	if err != nil {
		return NativeMemberChromePlan{}, err
	}
	down, err := global("KL_PAGE_DOWN")
	if err != nil {
		return NativeMemberChromePlan{}, err
	}
	if strings.HasPrefix(req.Path, "/clan/") {
		plan.ClanOriginal = &NativeClanOriginalChrome{ModeTop: slices.Clone(mode.Top), ModeDown: slices.Clone(mode.Down), ConfigTop: slices.Clone(globals["KL_PAGE_TOP"]), ConfigDown: slices.Clone(globals["KL_PAGE_DOWN"])}
	}
	top += x(strings.ReplaceAll(versionTop.String(), "\uff5c", "|")).Trim().String()
	down = x(strings.ReplaceAll(versionDown.String(), "\uff5c", "|")).Trim().String() + down
	if req.Site.SiteVIP == "0" {
		otherTop, e1 := global("KL_PAGE_NOTVIP_TOP")
		otherDown, e2 := global("KL_PAGE_NOTVIP_DOWN")
		if e1 != nil || e2 != nil {
			return NativeMemberChromePlan{}, fmt.Errorf("native non-VIP chrome source: %w", errors.Join(e1, e2))
		}
		top += otherTop
		down += otherDown
	}
	page := nativeMemberResolvedPage{envelope: NativeMemberRequestEnvelope{Site: req.Site}, display: auth.NativeMemberDisplay{Ver: x(req.Version)}}
	expander := NativeHomepageService{WML: s.WML}
	plan.TopSource, err = expander.expandWML(ctx, page, top, map[int64]bool{}, 0)
	if err != nil {
		return NativeMemberChromePlan{}, err
	}
	plan.DownSource, err = expander.expandWML(ctx, page, down, map[int64]bool{}, 0)
	if err != nil {
		return NativeMemberChromePlan{}, err
	}
	if strings.TrimSpace(plan.TopSource) != "" || strings.TrimSpace(plan.DownSource) != "" {
		plan.Header, err = nativeMemberHeaderPresentation(plan.TopSource, plan.DownSource, req.Page.SiteID)
		if err != nil {
			return NativeMemberChromePlan{}, err
		}
		plan.Footer, err = nativeMemberFooterPresentation(plan.DownSource, req.Page.SiteID, NativePublicDisplayModeURL)
		if err != nil {
			return NativeMemberChromePlan{}, err
		}
		if strings.Contains(plan.TopSource, "[nv]") || strings.Contains(plan.DownSource, "[nv]") {
			plan.Breadcrumbs, err = s.breadcrumbs(ctx, req)
			if err != nil {
				return NativeMemberChromePlan{}, err
			}
		}
	}
	plan.TopSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(plan.TopSource)))
	plan.DownSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(plan.DownSource)))
	return plan, nil
}

func (s NativeMemberChromeSource) breadcrumbs(ctx context.Context, req NativeMemberChromeRequest) ([]frontend.NativeBreadcrumbItem, error) {
	if req.Class == nil || req.Class.ClassID == 0 {
		return nil, nil
	}
	if req.Version == "0" {
		return nil, ErrNativeMemberPagePending
	}
	row := req.Class
	seen := make(map[int64]bool)
	var crumbs []frontend.NativeBreadcrumbItem
	// Original GetNavigation includes the current class and at most four parents.
	for i := 0; i < 5 && row != nil; i++ {
		if row.UserID != req.Site.SiteID || row.ClassID <= 0 || seen[row.ClassID] || strings.TrimSpace(row.Name) == "" {
			return nil, ErrNativeMemberPageSource
		}
		seen[row.ClassID] = true
		q := url.Values{"siteid": {req.Page.SiteID}, "classid": {strconv.FormatInt(row.ClassID, 10)}}
		if req.Class.TypePath != "" {
			q.Set("path", req.Class.TypePath)
		}
		crumbs = append(crumbs, frontend.NativeBreadcrumbItem{Label: row.Name, URL: frontend.HomepagePath + "?" + q.Encode()})
		if row.ParentID == 0 || i == 4 {
			break
		}
		if s.Classes == nil {
			return nil, ErrNativeMemberPagePending
		}
		var err error
		parentID := row.ParentID
		row, err = s.Classes.GetClassInfo(ctx, req.Site.SiteID, parentID)
		if err != nil {
			return nil, err
		}
		if row != nil && row.ClassID != parentID {
			return nil, ErrNativeMemberPageSource
		}
	}
	slices.Reverse(crumbs)
	home := "\u9996\u9875"
	if req.Page.Lang == "2" {
		home = "Index"
	}
	crumbs = append([]frontend.NativeBreadcrumbItem{{Label: home, URL: frontend.HomepagePath + "?" + url.Values{"siteid": {req.Page.SiteID}, "classid": {"0"}}.Encode()}}, crumbs...)
	if err := frontend.ValidateNativeBreadcrumbs(crumbs, req.Page.SiteID); err != nil {
		return nil, err
	}
	return crumbs, nil
}

func (s NativeMemberChromeSource) ancestors(ctx context.Context, site legacy.Text, count int32, parent legacy.Text) (legacy.Text, error) {
	if count == 1 {
		return append(append(legacy.Text{}, parent...), ';'), nil
	}
	if s.Classes == nil || count > 128 {
		return nil, ErrNativeMemberPagePending
	}
	siteID, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return nil, err
	}
	current, err := legacy.ParseCLRInt64ZhCN(parent)
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	for i := int32(0); i < count-1; i++ {
		row, err := s.Classes.GetClassInfo(ctx, siteID, current)
		if err != nil {
			return nil, err
		}
		if row == nil {
			break
		}
		if row.UserID != siteID || row.ClassID != current {
			return nil, ErrNativeMemberPageSource
		}
		current = row.ParentID
		out.WriteString(strconv.FormatInt(current, 10) + ";")
		if current == 0 {
			break
		}
	}
	return legacy.TextFromString(out.String()), nil
}
