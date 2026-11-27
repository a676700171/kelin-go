package httpapp

import (
	"context"
	"errors"
	stdhtml "html"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// A source descriptor preserves an original visible navigation target. It is
// deliberately distinct from an assertion that a handler is installed.
type NativeOriginalNavigationDescriptorSource interface {
	OriginalNativeDescriptor(method, target string, page frontend.PageContext) bool
}

type NativeAdminLayoutClassProvider struct {
	Class        *NativeAdminWAPClassService
	Presentation *NativeGamesPagePresentation
	Modules      NativeHomepageModuleTargetSource
}

type nativeAdminLayoutFrameKey struct{}
type nativeAdminLayoutFrame struct {
	provider    *NativeAdminLayoutClassProvider
	page        nativeMemberResolvedPage
	raw         string
	content     *frontend.HomepageContent
	descriptors map[string]bool
	converted   atomic.Bool
}

var _ frontend.AdminLayoutClassPageService = (*NativeAdminLayoutClassProvider)(nil)

func NewNativeAdminLayoutClassProvider(classes *NativeAdminWAPClassService, presentation *NativeGamesPagePresentation, modules NativeHomepageModuleTargetSource) (*NativeAdminLayoutClassProvider, error) {
	if classes == nil {
		return nil, ErrNativeAdminWAPClass
	}
	if _, err := NewNativeAdminWAPClassService(classes.Pages, classes.Sessions, classes.Store, classes.Gate); err != nil {
		return nil, err
	}
	if presentation == nil || presentation.pages.Application != classes.Pages.Application || presentation.formatting.WML == nil || presentation.formatting.StepBuilder == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	return &NativeAdminLayoutClassProvider{Class: classes, Presentation: presentation, Modules: modules}, nil
}

func (p *NativeAdminLayoutClassProvider) ResolveAdminLayoutClassPage(ctx context.Context, request *http.Request, kind frontend.AdminLayoutClassPageKind) (out frontend.AdminLayoutClassPageResult, err error) {
	if p == nil || p.Class == nil || p.Presentation == nil || request == nil || request.URL == nil {
		return out, ErrNativeAdminWAPClass
	}
	path := map[frontend.AdminLayoutClassPageKind]string{frontend.AdminLayoutClassLayout: NativeAdminWAPLayoutPath, frontend.AdminLayoutClassAdd: NativeAdminWAPClassAddPath, frontend.AdminLayoutClassModify: NativeAdminWAPClassModifyPath}[kind]
	if path == "" || request.URL.Path != path {
		return out, ErrNativeAdminWAPClass
	}
	rawResult, err := p.Class.resolveWAPClassPage(ctx, request, func(result *NativeAdminWAPClassPageResult) error {
		out.Status, out.SetCookies = result.Status, append([]string(nil), result.SetCookies...)
		if result.RedirectURL != "" {
			out.RedirectURL = result.RedirectURL
			return nil
		}
		if result.Gate != nil {
			gate := frontend.CloneAdminLayoutClassGateView(*result.Gate)
			out.Gate = &gate
			return nil
		}
		if result.TerminalText != "" {
			out.ModuleUnavailable = &frontend.AdminLayoutClassModuleUnavailable{TypeID: result.View.Fields.TypeID, Confirmed: true}
			return nil
		}
		// No private model leaks across the frontend's explicit zero-view denial.
		if result.Status == http.StatusForbidden || result.Status == http.StatusUnauthorized {
			return nil
		}
		if result.View.PasswordRequired {
			return ErrNativeAdminWAPClass
		}
		if result.resolved == nil || result.resolved.user == nil {
			return ErrNativeAdminWAPClass
		}
		page := *result.resolved
		view := nativeAdminLayoutNormalView(page, kind, result.View.Layout)
		// Latest pinned GetVS is a reached empty leaf, not guessed switch links.
		view.VersionSwitchConfirmed = kind == frontend.AdminLayoutClassLayout || view.SourceVersion == "1"
		if kind == frontend.AdminLayoutClassLayout {
			if err := p.layoutPage(ctx, request, result, &view); err != nil {
				return err
			}
			if result.RedirectURL != "" {
				out.Status, out.RedirectURL = result.Status, result.RedirectURL
				return nil
			}
		} else {
			if err := p.editorPage(result, &view); err != nil {
				return err
			}
		}
		out.View = view
		return nil
	})
	// MIME rejection occurs before a session/body snapshot exists. The native
	// frontend only accepts its explicit zero-view denial terminal here; never
	// manufacture a page/gate or silently enter the ordinary 200 renderer.
	if err == nil && rawResult.Status == http.StatusUnsupportedMediaType {
		return frontend.AdminLayoutClassPageResult{Status: http.StatusForbidden}, nil
	}
	return out, err
}

func nativeAdminLayoutNormalView(page nativeMemberResolvedPage, kind frontend.AdminLayoutClassPageKind, layout *frontend.NativePageLayout) frontend.AdminLayoutClassPageView {
	view := frontend.AdminLayoutClassPageView{PageContext: frontend.ClonePageContext(page.context), Kind: kind,
		SiteID: page.context.SiteID, ClassID: page.context.ClassID, UserID: strconv.FormatInt(page.user.UserID, 10), SID: page.context.SID,
		SourceVersion: page.display.Ver.String(), Lang: page.context.Lang, Random: page.sourceNonce,
		AdmissionConfirmed: true, DisplayConfirmed: true}
	if layout != nil {
		cloned := *layout
		view.CustomLayout = &cloned
	}
	return view
}

func nativeAdminLayoutLink(path, site, class string, pairs ...string) frontend.AdminLayoutClassLink {
	q := url.Values{"siteid": {site}}
	if class != "" {
		q.Set("classid", class)
	}
	for i := 0; i < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	return frontend.AdminLayoutClassLink{URL: path + "?" + q.Encode()}
}

func nativeAdminLayoutErrorContent(value string) *frontend.HomepageContent {
	if value == "" {
		return nil
	}
	content := &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}
	var body strings.Builder
	for i, text := range strings.Split(value, "<br/>") {
		if i != 0 {
			body.WriteString("<br>")
		}
		key := "error" + strconv.Itoa(i)
		content.Values[key] = stdhtml.UnescapeString(text)
		body.WriteString("{{.Values." + key + "}}")
	}
	content.Template = body.String()
	return content
}

func (p *NativeAdminLayoutClassProvider) editorPage(result *NativeAdminWAPClassPageResult, view *frontend.AdminLayoutClassPageView) error {
	view.Error = nativeAdminLayoutErrorContent(result.View.Error)
	class, field := result.View.Class, result.View.Fields
	values := frontend.AdminLayoutClassFields{ClassName: field.Name, TypeID: field.TypeID, IsModel: field.IsModel, AdminUsername: field.AdminUsername, Rank: field.Rank,
		NeedMoney: field.NeedMoney, SubMoney: field.SubMoney, AllowUser: field.AllowUser, Password: field.Password, IsHidden: field.IsHidden}
	if view.Kind == frontend.AdminLayoutClassModify {
		values = frontend.AdminLayoutClassFields{ClassName: class.Name, TypeID: strconv.FormatInt(class.TypeID, 10), IsModel: strconv.FormatInt(class.IsModel, 10), AdminUsername: class.Admin, Rank: strconv.FormatInt(class.Rank, 10),
			NeedMoney: class.NeedMoney, SubMoney: class.SubMoney, AllowUser: class.AllowUser, Password: class.Password, IsHidden: strconv.FormatInt(class.IsHidden, 10)}
	}
	common := frontend.AdminLayoutClassEditorCommon{AdminLayoutClassOutcome: frontend.AdminLayoutClassOutcome{Info: result.View.Info, SuccessConfirmed: result.View.Info == "OK"},
		Fields: values, ValuesConfirmed: true, CategoriesConfirmed: result.View.Info != "OK", FormOperationConfirmed: result.View.Info != "OK"}
	if result.View.Info != "OK" {
		for _, module := range result.View.Modules {
			id := strconv.FormatInt(module.TypeID, 10)
			allowed, err := NativeAdminWAPClassModuleAllowed(result.View.ModuleAllowlist, id, p.Class.Pages.Matching.IndexOf)
			if err != nil {
				return err
			}
			if allowed {
				common.Categories = append(common.Categories, frontend.AdminLayoutClassCategory{TypeID: id, TypeName: module.Name})
			}
		}
		back := result.View.ActionURL + "?siteid=" + view.SiteID + "&classid=" + view.ClassID
		common.MemberIdentity = nativeAdminLayoutLink("/bbs/smalltypelist.html", view.SiteID, "", "backurl", back)
	}
	parent := view.ClassID
	if view.Kind == frontend.AdminLayoutClassModify {
		parent = strconv.FormatInt(class.ParentID, 10)
	}
	common.Return = nativeAdminLayoutLink(NativeAdminWAPLayoutPath, view.SiteID, parent)
	if view.Kind == frontend.AdminLayoutClassAdd {
		view.Add = &frontend.AdminLayoutClassAddView{AdminLayoutClassEditorCommon: common, ParentClassName: result.View.ParentName, SiteRowRemark: field.RowRemark}
	} else {
		view.Modify = &frontend.AdminLayoutClassModifyView{AdminLayoutClassEditorCommon: common, SelectedClassID: strconv.FormatInt(class.ClassID, 10), ParentID: parent,
			CompactIsHidden: field.IsHidden, Delete: nativeAdminLayoutLink("/admin/addclasswap_del.html", view.SiteID, strconv.FormatInt(class.ClassID, 10))}
	}
	return nil
}

func (p *NativeAdminLayoutClassProvider) layoutPage(ctx context.Context, request *http.Request, result *NativeAdminWAPClassPageResult, view *frontend.AdminLayoutClassPageView) error {
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.SiteID))
	if err != nil {
		return err
	}
	class, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.ClassID))
	if err != nil {
		return err
	}
	page := *result.resolved
	get := func(key string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(result.requestValues, key, page.filter)
	}
	// The actual Go class/site selectors and this child reader are uncached
	// direct SQL. Fresh-read evidence replaces obsolete .NET dictionary clears;
	// no ClearDataTemp/ClearDataClass call or empty cache is fabricated.
	action, err := get("action")
	if err != nil {
		return err
	}
	switch action.String() {
	case "updpostion":
		position, err := get("siteposition")
		if err != nil {
			return err
		}
		write, err := p.Class.Store.UpdateWAPLayoutPosition(ctx, site, class, position)
		result.RetryForbidden = write.RetryForbidden
		if err != nil {
			return err
		}
		if !write.Completed {
			return ErrNativeAdminWAPClass
		}
		result.Status, result.RedirectURL = http.StatusFound, nativeAdminLayoutLink(NativeAdminWAPLayoutPath, view.SiteID, view.ClassID).URL
		return nil
	case "isclose":
		values, err := get("values")
		if err != nil {
			return err
		}
		write, err := p.Class.Store.ToggleWAPLayoutList(ctx, site, class, values.String())
		result.RetryForbidden = write.RetryForbidden
		if err != nil {
			return err
		}
		if !write.Completed {
			return ErrNativeAdminWAPClass
		}
		result.Status, result.RedirectURL = http.StatusFound, nativeAdminLayoutLink(NativeAdminWAPLayoutPath, view.SiteID, view.ClassID).URL
		return nil
	}
	children, err := p.Class.Store.ReadWAPLayoutChildren(ctx, site, class)
	if err != nil {
		return err
	}
	model := result.View.Class
	stringPtr := func(value string) *string { return &value }
	layout := &frontend.AdminLayoutClassLayoutView{SelectedConfirmed: true, ChildrenConfirmed: true,
		CacheFreshReadConfirmed: true, WholeConversionConfirmed: true,
		Selected: frontend.AdminLayoutClassSelected{ClassID: view.ClassID, ParentID: strconv.FormatInt(model.ParentID, 10), ClassName: model.Name, Position: model.Position,
			SiteList: int(model.SiteList), SiteImage: stringPtr(model.SiteImg), Introduce: stringPtr(model.Introduce), SiteDownTip: stringPtr(model.DownTip)}}
	link := func(path string, pairs ...string) frontend.AdminLayoutClassLink {
		return nativeAdminLayoutLink(path, view.SiteID, view.ClassID, pairs...)
	}
	layout.Management = nativeAdminLayoutLink("/admin/basesitemodifywml.html", view.SiteID, "")
	layout.CSS, layout.Browse = link("/wapstyle/style_list01.html", "sid", view.SID), link("/wapindex.html")
	if view.SourceVersion == "1" {
		layout.PositionLeft, layout.PositionCenter, layout.PositionRight = link(NativeAdminWAPLayoutPath, "action", "updpostion", "siteposition", "left"), link(NativeAdminWAPLayoutPath, "action", "updpostion", "siteposition", "center"), link(NativeAdminWAPLayoutPath, "action", "updpostion", "siteposition", "right")
	}
	layout.AddClass, layout.Cache = link(NativeAdminWAPClassAddPath), link("/admin/applicationadmin.html", "action", "remove")
	layout.GlobalTop, layout.Logo, layout.ShowHide, layout.MyFile = link("/admin/addtopwapall.html"), link("/admin/addpicwap.html"), link(NativeAdminWAPLayoutPath, "action", "isclose", "values", strconv.FormatInt(model.SiteList, 10)), link("/admin/myfile_towap.html")
	if model.SiteList == 1 {
		back := NativeAdminWAPLayoutPath + "?siteid=" + view.SiteID + "&classid=" + view.ClassID
		layout.Skin, layout.Language, layout.MobileAgent = nativeAdminLayoutLink("/wapstyle/skin.html", view.SiteID, "", "backurl", back), nativeAdminLayoutLink("/wapstyle/lang.html", view.SiteID, "", "backurl", back), nativeAdminLayoutLink("/wapstyle/mobileua.html", view.SiteID, "", "backurl", back)
	}
	layout.Top, layout.Bottom, layout.GlobalBottom = link("/admin/addtopwap.html"), link("/admin/adddownwap.html"), link("/admin/adddownwapall.html")
	if model.SiteImg != "UploadFiles/no.gif" && model.SiteImg != "NetImages/no.gif" {
		layout.LogoURL = "/" + strings.TrimPrefix(model.SiteImg, "/")
	}
	if children != nil {
		layout.Children = make([]frontend.AdminLayoutClassChild, 0, len(children))
	}
	for _, child := range children {
		id := strconv.FormatInt(child.ClassID, 10)
		layout.Children = append(layout.Children, frontend.AdminLayoutClassChild{ClassID: id, TypePath: child.TypePath, ClassName: child.Name, SiteRowRemark: stringPtr(child.RowRemark),
			Insert: nativeAdminLayoutLink("/admin/addrowinfowap.html", view.SiteID, id), Modify: nativeAdminLayoutLink(NativeAdminWAPClassModifyPath, view.SiteID, id), Layout: nativeAdminLayoutLink(NativeAdminWAPLayoutPath, view.SiteID, id, "path", child.TypePath)})
	}
	if class != 0 {
		layout.Parent, layout.Root = nativeAdminLayoutLink(NativeAdminWAPLayoutPath, view.SiteID, layout.Selected.ParentID), nativeAdminLayoutLink(NativeAdminWAPLayoutPath, view.SiteID, "0")
	}
	view.Layout = layout
	frame := &nativeAdminLayoutFrame{provider: p, page: nativeMemberResolvedPage{context: frontend.ClonePageContext(page.context)}, descriptors: map[string]bool{}}
	collectNativeAdminLayoutDescriptors(reflect.ValueOf(*layout), frame.descriptors)
	for _, path := range []string{"/waplogin.html", "/wapreg.html"} {
		key, err := nativeAdminLayoutDescriptorKey(nativeAdminLayoutLink(path, view.SiteID, "").URL)
		if err == nil {
			frame.descriptors[key] = true
		}
	}
	// Prepare the original full ToWML under the real resolver's request lease.
	// The frontend shares this exact pure raw builder with its final renderer;
	// the later ABI converter has no request/SQL/HTTP or formatting callbacks.
	frame.raw, err = frontend.AdminLayoutClassWholeBodySource(*view)
	if err != nil {
		return err
	}
	frame.content, err = p.Presentation.convertWithNavigation(ctx, request, result.requestValues, page, model, frame.raw, p.Modules, nil, frame)
	if err != nil || frame.content == nil {
		return errors.Join(ErrNativeMemberRulesFormatting, err)
	}
	frame.content = frontend.CloneHomepageContent(frame.content)
	// Request-local state, not a global SID map or second authorization cache.
	*request = *request.WithContext(context.WithValue(request.Context(), nativeAdminLayoutFrameKey{}, frame))
	return nil
}

func nativeAdminLayoutDescriptorKey(target string) (string, error) {
	if _, err := frontend.NativePageURL(target); err != nil {
		return "", err
	}
	u, err := url.Parse(target)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" {
		return "", ErrNativeAdminWAPClass
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	return u.Path + "?" + q.Encode(), nil
}

func collectNativeAdminLayoutDescriptors(value reflect.Value, out map[string]bool) {
	if !value.IsValid() {
		return
	}
	if value.Type() == reflect.TypeOf(frontend.AdminLayoutClassLink{}) {
		link := value.Interface().(frontend.AdminLayoutClassLink)
		if key, err := nativeAdminLayoutDescriptorKey(link.URL); err == nil {
			out[key] = true
		}
		return
	}
	switch value.Kind() {
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			collectNativeAdminLayoutDescriptors(value.Field(i), out)
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			collectNativeAdminLayoutDescriptors(value.Index(i), out)
		}
	}
}

func (frame *nativeAdminLayoutFrame) OriginalNativeDescriptor(method, target string, page frontend.PageContext) bool {
	if frame == nil || method != http.MethodGet || !reflect.DeepEqual(page, frame.page.context) {
		return false
	}
	key, err := nativeAdminLayoutDescriptorKey(target)
	return err == nil && frame.descriptors[key]
}

func (p *NativeAdminLayoutClassProvider) ConvertAdminLayoutBody(ctx context.Context, page frontend.PageContext, wholeRawNativeBody string) (*frontend.HomepageContent, error) {
	if p == nil || ctx == nil {
		return nil, ErrNativeAdminWAPClass
	}
	frame, ok := ctx.Value(nativeAdminLayoutFrameKey{}).(*nativeAdminLayoutFrame)
	if !ok || frame.provider != p || !reflect.DeepEqual(page, frame.page.context) || wholeRawNativeBody != frame.raw || !frame.converted.CompareAndSwap(false, true) {
		return nil, errors.Join(ErrNativeMemberRulesFormatting, ErrNativeAdminWAPClass)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if frame.content == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	return frontend.CloneHomepageContent(frame.content), nil
}
