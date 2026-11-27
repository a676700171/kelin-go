package httpapp

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const NativeAdminWAPClassAddPath = "/admin/addclasswap.html"
const NativeAdminWAPClassModifyPath = "/admin/modifyclasswap.html"
const NativeAdminWAPLayoutPath = "/admin/wapindexeditwap.html"
const NativeAdminWAPSettingsPath = "/admin/basesitemodifywml.html"

var ErrNativeAdminWAPClass = errors.New("native WAP class owner is unbound")

type NativeAdminWAPClassFields struct {
	Name, TypeID, AdminUsername, IsModel, IsHidden            string
	Password, RowRemark, NeedMoney, SubMoney, AllowUser, Rank string
}

// Only original display data cross this frontend seam. UserInfo, credentials,
// request authorization and the SQL pool remain inside the backend owner.
type NativeAdminWAPClassPageView struct {
	Context                                     frontend.PageContext
	Layout                                      *frontend.NativePageLayout
	SourceVersion, Info, Error, ModuleAllowlist string
	ActionURL, ParentName                       string
	Class                                       auth.ClassInfo
	Fields                                      NativeAdminWAPClassFields
	Modules                                     []repository.NativeAdminWAPClassModule
	PasswordRequired, PasswordRejected          bool
	DateDefaultCompensated                      bool
}

type NativeAdminWAPClassPageResult struct {
	Status                    int
	RedirectURL, TerminalText string
	SetCookies                []string
	Gate                      *frontend.AdminLayoutClassGateView
	View                      NativeAdminWAPClassPageView
	Add                       repository.NativeAdminClassAddResult
	Modify                    repository.NativeAdminWAPClassModifyResult
	RetryForbidden            bool
	resolved                  *nativeMemberResolvedPage
	requestValues             legacy.RequestValues
}

type NativeAdminWAPClassService struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	Store    repository.NativeAdminClassRepository
	Gate     auth.NativeMemberPasswordGate
}

func NewNativeAdminWAPClassService(pages NativeMemberPages, sessions *ASPNETSessionStore, store repository.NativeAdminClassRepository, gate auth.NativeMemberPasswordGate) (*NativeAdminWAPClassService, error) {
	profiles, pOK := pages.Profiles.(repository.Users)
	classes, cOK := pages.Classes.(repository.Users)
	sites, sOK := pages.Requests.Sites.(repository.Users)
	if sessions == nil || pages.Settings == nil || pages.Matching.IndexOf == nil || gate.Now == nil ||
		!pOK || !cOK || !sOK || store.Pool.ReadDB == nil || store.Pool.CommandDB == nil || store.Pool.Timeout <= 0 ||
		profiles.DB != store.Pool.ReadDB || classes.DB != store.Pool.ReadDB || sites.DB != store.Pool.ReadDB ||
		profiles.Timeout != store.Pool.Timeout || classes.Timeout != store.Pool.Timeout || sites.Timeout != store.Pool.Timeout ||
		pages.Prelude == nil || pages.Application == nil {
		return nil, ErrNativeAdminWAPClass
	}
	common, ok := pages.Prelude.Store.(NativeMemberCommonEffectsAdapter)
	if !ok || common.Repository.DB != store.Pool.CommandDB || common.Repository.Binding != store.Pool.Binding {
		return nil, ErrNativeAdminWAPClass
	}
	return &NativeAdminWAPClassService{Pages: pages, Sessions: sessions, Store: store, Gate: gate}, nil
}

// This is the actual case-sensitive current-culture IndexOf boundary, not an
// ordinal/trimmed module membership approximation. Empty allowlist permits all.
func NativeAdminWAPClassModuleAllowed(allowlist, typeID string, indexOf auth.WAPCultureIndexOf) (bool, error) {
	if allowlist == "" {
		return true, nil
	}
	if indexOf == nil {
		return false, ErrNativeAdminWAPClass
	}
	i, err := indexOf(legacy.TextFromString(allowlist), legacy.TextFromString(","+typeID+","))
	return i >= 0, err
}

// PageWap's class0 projection is explicitly sourced from the selected SiteInfo;
// it is never a fabricated database row or an inferred menu root.
func nativeAdminWAPClassModel(page nativeMemberResolvedPage) (auth.ClassInfo, error) {
	if page.class != nil {
		return *page.class, nil
	}
	if page.context.ClassID != "0" || page.envelope.Site == nil {
		return auth.ClassInfo{}, ErrNativeAdminWAPClass
	}
	site := page.envelope.Site
	return auth.ClassInfo{Position: site.SitePosition, SiteImg: site.SiteImg, Introduce: site.SiteUpTip,
		DownTip: site.SiteDownTip, RowRemark: site.SiteRowRemark, SiteList: site.SiteListFlag}, nil
}

func (s NativeAdminWAPClassService) ResolveWAPClassPage(ctx context.Context, r *http.Request) (out NativeAdminWAPClassPageResult, err error) {
	return s.resolveWAPClassPage(ctx, r, nil)
}

// Continuation stays under the same request Session lease as the actual gate.
func (s NativeAdminWAPClassService) resolveWAPClassPage(ctx context.Context, r *http.Request, continuation func(*NativeAdminWAPClassPageResult) error) (out NativeAdminWAPClassPageResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != NativeAdminWAPClassAddPath && r.URL.Path != NativeAdminWAPClassModifyPath && r.URL.Path != NativeAdminWAPLayoutPath && r.URL.Path != NativeAdminWAPSettingsPath ||
		r.Method != http.MethodGet && r.Method != http.MethodPost {
		return out, ErrNativeAdminWAPClass
	}
	if _, err := NewNativeAdminWAPClassService(s.Pages, s.Sessions, s.Store, s.Gate); err != nil {
		return out, err
	}
	if r.Method == http.MethodPost {
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "application/x-www-form-urlencoded" {
			out.Status = http.StatusUnsupportedMediaType
			return out, nil
		}
	}
	request, err := openNativeAdminPage(s.Sessions, r)
	if err != nil {
		return out, err
	}
	defer request.session.LockRequest()()
	defer func() {
		if err == nil && continuation != nil {
			err = continuation(&out)
		}
	}()
	page, err := s.Pages.resolve(ctx, r, request.values, request.session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	out.resolved, out.requestValues = &page, request.values
	defer func() {
		out.SetCookies = append(slices.Clone(page.cookies), out.SetCookies...)
		out.SetCookies = append(out.SetCookies, request.htmlResponse("").Header.Values("Set-Cookie")...)
	}()
	out.Status = http.StatusOK
	out.View = NativeAdminWAPClassPageView{Context: page.context, Layout: page.layout, SourceVersion: page.display.Ver.String(), ActionURL: r.URL.Path}
	if page.access == NativeMemberLoginDenied {
		out.Status = http.StatusForbidden
		out.Gate, err = nativeAdminWAPGateView(page, request.values, r.URL.Path, frontend.AdminLayoutClassAccessDenied, page.message, false)
		out.View = NativeAdminWAPClassPageView{}
		return out, err
	}
	get := func(key string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(request.values, key, page.filter)
	}
	// Original action is read before IsCheckUserManager, not after allowlist.
	var action legacy.Text
	if r.URL.Path != NativeAdminWAPLayoutPath && r.URL.Path != NativeAdminWAPSettingsPath {
		action, err = get("action")
		if err != nil {
			return out, err
		}
	}
	if page.envelope.Identity.Member == nil || page.user == nil || page.user.UserID == 0 {
		back, e := nativeAdminWAPOriginalReturn(page, request.values, r.URL.Path)
		if e != nil {
			return out, e
		}
		query := url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "backurl": {back.URL}}
		out.Status, out.RedirectURL = http.StatusFound, "/waplogin.html?"+query.Encode()
		out.View = NativeAdminWAPClassPageView{}
		return out, nil
	}
	password, err := get("needpassword")
	if err != nil {
		return out, err
	}
	identity := &auth.NativeAdminOperationIdentity{SiteID: page.envelope.Site.SiteID, UserID: page.user.UserID,
		ManagerLevel: legacy.TextFromString(page.user.ManagerLevel), Password: legacy.TextFromString(page.user.Password), ClassAdmins: legacy.Text{},
		LockUser: page.user.LockUser, ScopeDenied: page.user.SiteID != page.envelope.Site.SiteID && page.user.ManagerLevel != "00"}
	// The latest pinned PageWap IsCheckUserManager calls the existing GET<userid>
	// cookie gate; it does NOT call the older fcount/ADMPASS implementation.
	authorization, err := (nativeAdminCookieOperation{Gate: s.Gate, Request: r, IndexOf: s.Pages.Matching.IndexOf}).Authorize(ctx, identity, page.ip, password)
	if err != nil {
		return out, err
	}
	out.SetCookies = append(out.SetCookies, authorization.SetCookies...)
	if authorization.Outcome != auth.NativeAdminOperationGranted {
		switch authorization.Outcome {
		case auth.NativeAdminOperationPasswordRequired, auth.NativeAdminOperationPasswordRejected:
			state, message := frontend.AdminLayoutClassPasswordRequired, "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a<br/>"
			if authorization.Outcome == auth.NativeAdminOperationPasswordRejected {
				state, message = frontend.AdminLayoutClassPasswordRejected, "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>"
			}
			out.Gate, err = nativeAdminWAPGateView(page, request.values, r.URL.Path, state, message, false)
			out.View = NativeAdminWAPClassPageView{}
			return out, err
		case auth.NativeAdminOperationForbidden:
			out.Status = http.StatusForbidden
			message, e := auth.GetWAPLang(legacy.TextFromString("\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!"), page.display.Lang)
			if e != nil {
				return out, e
			}
			out.Gate, err = nativeAdminWAPGateView(page, request.values, r.URL.Path, frontend.AdminLayoutClassAccessDenied, message.String(), true)
			out.View = NativeAdminWAPClassPageView{}
			return out, err
		default:
			return out, ErrNativeAdminWAPClass
		}
	}
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.SiteID))
	if err != nil || site != authorization.SiteID {
		return out, errors.Join(ErrNativeAdminWAPClass, err)
	}
	// The original mobile settings page is navigation after the same manager
	// gate, not a class module read or a submitted class modification.
	if r.URL.Path == NativeAdminWAPSettingsPath {
		return out, nil
	}
	out.View.Class, err = nativeAdminWAPClassModel(page)
	if err != nil {
		return out, err
	}
	out.View.ParentName = out.View.Class.Name
	if r.URL.Path == NativeAdminWAPLayoutPath {
		return out, nil
	}
	if r.URL.Path == NativeAdminWAPClassAddPath && page.context.ClassID == "0" {
		out.View.ParentName, out.View.Class.Name = "\u680f\u76ee\u9996\u9875", "\u680f\u76ee\u9996\u9875"
	}
	out.View.ModuleAllowlist, err = s.Store.ReadWAPModuleAllowlist(ctx, site)
	if err != nil {
		return out, err
	}
	if r.URL.Path == NativeAdminWAPClassAddPath {
		out.View.Fields.IsModel, out.View.Fields.IsHidden = "10", "0"
	}
	if action.String() == "gomod" {
		fields := map[string]legacy.Text{}
		for _, key := range []string{"classname", "typeid", "adminusername", "ismodel", "ishidden", "password", "siterowremark", "needMoney", "subMoney", "allowUser", "rank"} {
			fields[key], err = get(key)
			if err != nil {
				break
			}
		}
		if err == nil {
			out.View.Fields = nativeAdminWAPClassFields(fields)
			allowed, allowErr := NativeAdminWAPClassModuleAllowed(out.View.ModuleAllowlist, fields["typeid"].String(), s.Pages.Matching.IndexOf)
			err = allowErr
			if err == nil && !allowed {
				out.TerminalText = "\u529f\u80fd\u6a21\u5757ID:" + fields["typeid"].String() + " \u53d6\u4e0d\u5230\u3002"
				return out, nil
			}
			if err == nil && nativeAdminWAPClassRequiredEmpty(fields) {
				out.View.Info = "NULL"
			} else if err == nil {
				if r.URL.Path == NativeAdminWAPClassModifyPath {
					var input repository.NativeAdminWAPClassModifyInput
					input, err = nativeAdminWAPClassModifyInput(&out.View.Class, fields, site)
					if err == nil {
						out.Modify, err = s.Store.ModifyWAPClass(ctx, input)
						out.RetryForbidden = out.Modify.RetryForbidden
						if err == nil && out.Modify.Completed {
							out.View.Info = "OK"
						}
					}
				} else {
					fields["classid"] = legacy.TextFromString(page.context.ClassID)
					var input repository.AddClassInput
					input, err = prepareClassInsert(fields, strconv.FormatInt(site, 10))
					if err == nil {
						// Named migration compensation: original WAP omits creatdate,
						// while the captured MySQL default is NULL. This qualified
						// writer explicitly uses the database clock, never Go Now.
						out.Add, err = s.Store.AddClass(ctx, input)
						out.View.DateDefaultCompensated = out.Add.InsertStarted
						out.RetryForbidden = out.Add.RetryForbidden
						if err == nil && out.Add.InsertCommitted && out.Add.ClassID != 0 {
							out.View.Info = "OK"
						}
					}
				}
			}
		}
		if err != nil {
			formatted, e := auth.BasePageErrorToString(legacy.TextFromString(err.Error()), func(key legacy.Text) (legacy.Text, error) { return s.Pages.setting(key.String()) })
			if e != nil {
				return out, errors.Join(err, e)
			}
			out.View.Error = formatted.String()
			err = nil
		}
	}
	// This query is outside the original operation catch, and success skips it.
	if out.View.Info != "OK" {
		out.View.Modules, err = s.Store.ReadWAPModules(ctx)
	}
	return out, err
}

func nativeAdminWAPClassFields(fields map[string]legacy.Text) NativeAdminWAPClassFields {
	return NativeAdminWAPClassFields{Name: fields["classname"].String(), TypeID: fields["typeid"].String(), AdminUsername: fields["adminusername"].String(),
		IsModel: fields["ismodel"].String(), IsHidden: fields["ishidden"].String(), Password: fields["password"].String(), RowRemark: fields["siterowremark"].String(),
		NeedMoney: fields["needMoney"].String(), SubMoney: fields["subMoney"].String(), AllowUser: fields["allowUser"].String(), Rank: fields["rank"].String()}
}

func nativeAdminWAPClassRequiredEmpty(fields map[string]legacy.Text) bool {
	for _, key := range []string{"classname", "typeid", "ismodel", "ishidden"} {
		if len(fields[key].Trim()) == 0 {
			return true
		}
	}
	return false
}

func nativeAdminWAPClassModifyInput(class *auth.ClassInfo, fields map[string]legacy.Text, site int64) (repository.NativeAdminWAPClassModifyInput, error) {
	var out repository.NativeAdminWAPClassModifyInput
	if class == nil {
		return out, legacy.ErrCLRNullString
	}
	var number int64
	var err error
	// Preserve the original partial classVo mutation when a later Parse fails;
	// the error form displays that model, not an all-or-nothing parsed copy.
	class.Name = fields["classname"].String()
	number, err = legacy.ParseCLRInt64ZhCN(fields["typeid"])
	if err != nil {
		return out, err
	}
	class.TypeID = number
	class.Admin = fields["adminusername"].String()
	number, err = legacy.ParseCLRInt64ZhCN(fields["ismodel"])
	if err != nil {
		return out, err
	}
	class.IsModel = number
	number, err = legacy.ParseCLRInt64ZhCN(fields["ishidden"])
	if err != nil {
		return out, err
	}
	class.IsHidden = number
	class.Password, class.NeedMoney, class.SubMoney, class.AllowUser = fields["password"].String(), fields["needMoney"].String(), fields["subMoney"].String(), fields["allowUser"].String()
	number, err = legacy.ParseCLRInt64ZhCN(fields["rank"])
	if err != nil {
		return out, err
	}
	class.Rank = number
	return repository.NativeAdminWAPClassModifyInput{SiteID: site, ClassID: class.ClassID, Name: class.Name, TypeID: class.TypeID,
		AdminUsername: class.Admin, IsModel: class.IsModel, IsHidden: class.IsHidden, Password: class.Password,
		NeedMoney: class.NeedMoney, SubMoney: class.SubMoney, AllowUser: class.AllowUser, Rank: class.Rank}, nil
}
