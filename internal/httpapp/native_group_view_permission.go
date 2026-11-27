package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeGroupViewPermissionStore interface {
	GroupViewPageSteps(context.Context, legacy.Text) (auth.WAPToGroupViewPageSteps, error)
}

type NativeGroupViewPermissionService struct {
	Pages      NativeMemberPages
	Sessions   *ASPNETSessionStore
	Store      NativeGroupViewPermissionStore
	Navigation NativeIdentityDefinitionsNavigation
	ShowImg    func(string) (*frontend.MyFileDisplayContent, error)
	ClassName  func(legacy.Text) (*frontend.MyFileDisplayContent, error)
	TextTail   func() *frontend.MemberProfileViewTextTail
}

var _ frontend.GroupViewPermissionPageService = NativeGroupViewPermissionService{}
var _ NativeGroupViewPermissionStore = repository.NativeGroupViewPermissionRepository{}

func (s NativeGroupViewPermissionService) constructorSetting(key legacy.Text) (legacy.Text, error) {
	return s.Pages.Settings.GetAppString(key)
}

func (s NativeGroupViewPermissionService) LoadGroupViewPermissionPage(ctx context.Context, r *http.Request) (frontend.GroupViewPermissionResult, error) {
	if r == nil || r.Method != http.MethodGet {
		return frontend.GroupViewPermissionResult{}, ErrNativeIdentityDefinitions
	}
	return s.run(ctx, r)
}

func (s NativeGroupViewPermissionService) SubmitGroupViewPermissionPage(ctx context.Context, r *http.Request) (frontend.GroupViewPermissionResult, error) {
	if r == nil || r.Method != http.MethodPost {
		return frontend.GroupViewPermissionResult{}, ErrNativeIdentityDefinitions
	}
	return s.run(ctx, r)
}

func nativeGroupViewValues(r *http.Request) (legacy.RequestValues, error) {
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		if value := strings.ToLower(r.Header.Get("Content-Type")); value != "" && !strings.HasPrefix(value, "application/x-www-form-urlencoded") {
			return legacy.RequestValues{}, ErrNativeIdentityDefinitions
		}
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, nativeAlbumOriginalRequestBytes+1))
		if err != nil {
			return legacy.RequestValues{}, err
		}
		if int64(len(body)) > nativeAlbumOriginalRequestBytes {
			return legacy.RequestValues{}, ErrNativeIdentityDefinitions
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return values, err
	}
	// Keep original query/form precedence and comma-joined duplicate search
	// values. Credentials cannot be echoed by the modern current-URL form.
	for _, group := range []legacy.Values{values.Query, values.Form} {
		for _, field := range group {
			switch strings.ToLower(field.Name.String()) {
			case "sid", "userid", "managerlvl", "needpassword", "password", "token", "session", "sessionid":
				return values, ErrNativeAdminUserEditorRoutesDenied
			}
		}
	}
	return values, nil
}

func (s NativeGroupViewPermissionService) run(ctx context.Context, r *http.Request) (out frontend.GroupViewPermissionResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != frontend.GroupViewPermissionPath || s.Sessions == nil || nativeMemberLoginMissing(s.Store) || s.ShowImg == nil || s.ClassName == nil || s.TextTail == nil {
		return out, ErrNativeIdentityDefinitions
	}
	values, err := nativeGroupViewValues(r)
	if err != nil {
		return out, err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return out, err
	}
	defer session.LockRequest()()
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	defer func() {
		if err != nil {
			err = nativeMemberPageEffectsFailure("group view permission", err, page.effects)
		}
	}()
	out.SetCookies = slices.Clone(page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return out, e
		}
		out.SetCookies = append(out.SetCookies, header)
	}
	if err = nativeMemberLoginCookies(out.SetCookies); err != nil {
		return out, err
	}
	view := frontend.GroupViewPermissionView{PageContext: frontend.ClonePageContext(page.context), SourceVersion: page.display.Ver.String(), OriginalDisplayConfirmed: true}
	if view.SourceVersion != "1" && view.SourceVersion != "2" && view.SourceVersion != "3" {
		return out, ErrNativeIdentityDefinitions
	}
	if page.access == NativeMemberLoginDenied {
		view.Outcome, view.Message = frontend.GroupViewPermissionDenied, page.message
		out.Status, out.View = http.StatusForbidden, view
		return out, frontend.ValidateGroupViewPermissionView(view)
	}
	csrf := ""
	if view.SourceVersion != "1" {
		csrf, err = nativeAdminUserEditorRouteToken(session, NativeAdminUserEditorOperation("GROUP_VIEW_SEARCH"))
		if err != nil {
			return out, err
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(values.Form.Get("csrf").String()), []byte(csrf)) != 1 {
			return out, ErrNativeAdminUserEditorRoutesDenied
		}
	}
	state, err := auth.NewWAPToGroupViewState(s.constructorSetting)
	if err != nil {
		return out, err
	}
	x := legacy.TextFromString
	state.SiteID, state.ClassID, state.SID = x(page.context.SiteID), x(page.context.ClassID), x("")
	state.Ver, state.Lang, state.HTTPStart = page.display.Ver, page.display.Lang, x("/")
	state.Site, state.User = page.envelope.Site, page.user
	if page.class != nil {
		state.Class = auth.WAPClassModelFromInfo(page.class)
	}
	steps, err := s.Store.GroupViewPageSteps(ctx, state.InstanceName)
	if err != nil {
		return out, err
	}
	steps.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, key.String(), page.filter)
	}
	steps.SiteNumber = func(owner any, name string) (int64, error) {
		site, ok := owner.(*auth.SiteInfo)
		if !ok || site == nil || name != "MaxPerPage_Default" {
			return 0, ErrNativeIdentityDefinitions
		}
		return site.MaxPerPageDefault, nil
	}
	steps.ConvertInt32 = func(value int64) (int32, error) {
		if value < math.MinInt32 || value > math.MaxInt32 {
			return 0, &nativeGroupViewInt32Overflow{}
		}
		return int32(value), nil
	}
	steps.LinkTOP = func(ver, lang legacy.Text, total, size, current int64, _ legacy.Text) (legacy.Text, error) {
		return auth.WAPGetPageLinkShowTOP(ver, lang, total, size, current, nativeGroupViewPagerURL(state, page.context))
	}
	steps.Link = func(ver, lang legacy.Text, total, size, current int64, _ legacy.Text) (legacy.Text, error) {
		return auth.WAPGetPageLink(ver, lang, total, size, current, nativeGroupViewPagerURL(state, page.context))
	}
	steps.ExceptionText = nativeGroupViewExceptionText
	steps.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
		return auth.ErrorToWAPString(value, s.Pages.Settings.GetAppString)
	}
	if err = auth.LoadWAPToGroupViewPage(state, steps); err != nil {
		return out, err
	}
	list := &frontend.GroupViewPermissionList{CurrentToID: state.ToID.String(), CurrentToIDNameRaw: state.ToIDName.String(), DefinitionsNull: state.SmallTypes == nil, RowsNull: state.List == nil}
	if list.CurrentToID != "0" {
		list.CurrentIdentity, err = s.ShowImg(state.ToIDName.String())
		if err != nil {
			return out, err
		}
	}
	if state.SmallTypes != nil {
		list.Definitions = []frontend.GroupViewPermissionDefinition{}
		for _, model := range state.SmallTypes.Rows {
			if model == nil {
				return out, legacy.ErrCLRNullString
			}
			list.Definitions = append(list.Definitions, frontend.GroupViewPermissionDefinition{ID: strconv.FormatInt(model.ID, 10), RawName: model.SubclassName.String()})
		}
	}
	if state.List != nil {
		list.Rows = []frontend.GroupViewPermissionRow{}
		for _, model := range state.List.Rows {
			if model == nil {
				return out, legacy.ErrCLRNullString
			}
			state.Index += state.KK
			row := frontend.GroupViewPermissionRow{IndexText: strconv.FormatInt(state.Index, 10), ClassID: strconv.FormatInt(model.ClassID, 10)}
			row.Name, err = s.ClassName(model.Name)
			if err != nil {
				return out, err
			}
			row.URL, err = s.Navigation.target(ctx, frontend.HomepagePath+"?"+url.Values{"siteid": {page.context.SiteID}, "classid": {row.ClassID}}.Encode(), page.context)
			if err != nil {
				return out, err
			}
			list.Rows = append(list.Rows, row)
		}
	}
	list.LinkTOP, err = nativeGroupViewPagerContent(state.LinkTOP, state, page.context, false)
	if err != nil {
		return out, err
	}
	list.LinkURL, err = nativeGroupViewPagerContent(state.LinkURL, state, page.context, true)
	if err != nil {
		return out, err
	}
	list.UpURL, err = s.Navigation.target(ctx, NativeGroupInfoPath+"?"+url.Values{"siteid": {page.context.SiteID}}.Encode(), page.context)
	if err != nil {
		return out, err
	}
	list.HomeURL, err = s.Navigation.target(ctx, frontend.HomepagePath+"?"+url.Values{"siteid": {page.context.SiteID}, "classid": {"0"}}.Encode(), page.context)
	if err != nil {
		return out, err
	}
	list.Search = frontend.GroupViewPermissionSearch{Method: http.MethodGet, ActionURL: frontend.GroupViewPermissionPath, HiddenFields: []frontend.NativeHiddenField{{Name: "action", Value: "class"}, {Name: "siteid", Value: page.context.SiteID}, {Name: "classid", Value: page.context.ClassID}}}
	if view.SourceVersion != "1" {
		// classid=0 keeps the actual constructor's original empty class model;
		// NativeMemberPages intentionally does not perform a root class query.
		if state.Class == nil {
			return out, legacy.ErrCLRNullString
		}
		list.Subtitle, err = s.ClassName(state.Class.Name)
		if err != nil {
			return out, err
		}
		list.Search.Method, list.Search.ActionURL = http.MethodPost, r.URL.RequestURI()
		list.Search.HiddenFields[0].Value = "search"
		list.Search.HiddenFields = append(list.Search.HiddenFields, frontend.NativeHiddenField{Name: "csrf", Value: csrf})
		view.CustomLayout = page.layout
	} else {
		// Reuse the already selected latest GetVS source leaf, not the older
		// GetWAPVS algorithm that emits credential-bearing language/admin URLs.
		tail := s.TextTail()
		if tail == nil || len(tail.Parts) != 0 {
			return out, ErrNativeIdentityDefinitions
		}
		list.VersionSwitchConfirmed = true
	}
	if view.CustomLayout == nil && len(state.ERROR) != 0 {
		view.Error, err = nativeGroupViewErrorContent(state.ERROR)
		if err != nil {
			return out, err
		}
	}
	view.Outcome, view.List = frontend.GroupViewPermissionReady, list
	out.Status, out.View = http.StatusOK, view
	return out, frontend.ValidateGroupViewPermissionView(view)
}

func nativeGroupViewPagerURL(state *auth.WAPToGroupViewState, page frontend.PageContext) legacy.Text {
	return legacy.TextFromString(frontend.GroupViewPermissionPath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "toid": {state.ToID.String()}, "getTotal": {strconv.FormatInt(state.Total, 10)}}.Encode())
}

// Only qualified CLR-equivalent parse/conversion/arithmetic failures enter
// the source ERROR formatter. Unknown storage/configuration errors propagate.
func nativeGroupViewExceptionText(err error) (legacy.Text, error) {
	typeName, message := "", ""
	var int32Overflow *nativeGroupViewInt32Overflow
	switch {
	case errors.As(err, &int32Overflow):
		typeName, message = "System.OverflowException", "\u503c\u5bf9\u4e8e Int32 \u592a\u5927\u6216\u592a\u5c0f\u3002"
	case errors.Is(err, legacy.ErrCLRFormat):
		typeName, message = "System.FormatException", "\u8f93\u5165\u5b57\u7b26\u4e32\u7684\u683c\u5f0f\u4e0d\u6b63\u786e\u3002"
	case errors.Is(err, legacy.ErrCLROverflow):
		typeName, message = "System.OverflowException", "\u503c\u5bf9\u4e8e Int64 \u592a\u5927\u6216\u592a\u5c0f\u3002"
	case errors.Is(err, legacy.ErrCLRNullString):
		typeName, message = "System.NullReferenceException", "\u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002"
	default:
		var arithmetic *auth.WAPPaginationArithmeticError
		if errors.As(err, &arithmetic) && arithmetic.Kind == "System.DivideByZeroException" {
			typeName, message = arithmetic.Kind, "\u5c1d\u8bd5\u9664\u4ee5\u96f6\u3002"
		}
	}
	if typeName == "" {
		return nil, errors.Join(auth.ErrWAPToGroupViewPending, err)
	}
	// Native conversion diagnostics retain the real type/message; no invented
	// CLR stack, SQL error, password or private filesystem path is synthesized.
	return legacy.TextFromString(typeName + ": " + message), nil
}

type nativeGroupViewInt32Overflow struct{}

func (*nativeGroupViewInt32Overflow) Error() string {
	return "original group view site MaxPerPage_Default Int32 conversion overflow"
}
func (*nativeGroupViewInt32Overflow) Unwrap() error { return legacy.ErrCLROverflow }
