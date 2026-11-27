package httpapp

import (
	"context"
	"errors"
	"mime"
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

var ErrNativeAdminClassDelete = errors.New("native original class deletion owner is unbound")

const NativeAdminClassDeletePath = "/admin/addclasswap_del.html"

type NativeAdminClassDeleteService struct{ Common *NativeAdminWAPClassService }

var _ frontend.AdminClassDeletePageService = (*NativeAdminClassDeleteService)(nil)

func NewNativeAdminClassDeleteService(common *NativeAdminWAPClassService) (*NativeAdminClassDeleteService, error) {
	if common == nil {
		return nil, ErrNativeAdminClassDelete
	}
	if _, err := NewNativeAdminWAPClassService(common.Pages, common.Sessions, common.Store, common.Gate); err != nil {
		return nil, err
	}
	templates, ok := common.Pages.Templates.(repository.Users)
	if !ok || templates.DB != common.Store.Pool.ReadDB || templates.Timeout != common.Store.Pool.Timeout {
		return nil, ErrNativeAdminClassDelete
	}
	return &NativeAdminClassDeleteService{Common: common}, nil
}

func (s *NativeAdminClassDeleteService) ResolveAdminClassDeletePage(ctx context.Context, r *http.Request) (out frontend.AdminClassDeletePageResult, err error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil || r.URL.Path != NativeAdminClassDeletePath || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return out, ErrNativeAdminClassDelete
	}
	if _, err := NewNativeAdminClassDeleteService(s.Common); err != nil {
		return out, err
	}
	if r.Method == http.MethodPost {
		kind, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || kind != "application/x-www-form-urlencoded" {
			out.Status = http.StatusUnsupportedMediaType
			return out, nil
		}
	}
	request, err := openNativeAdminPage(s.Common.Sessions, r)
	if err != nil {
		return out, err
	}
	defer request.session.LockRequest()()
	// The original normal deletion ASPX only calls showTop/showDown, not
	// ShowWEB_view. A reached password prompt separately reads that view below.
	page, err := s.Common.Pages.resolve(ctx, r, request.values, request.session, NativeMemberLayoutNoView)
	if err != nil {
		return out, err
	}
	defer func() {
		out.SetCookies = append(slices.Clone(page.cookies), out.SetCookies...)
		out.SetCookies = append(out.SetCookies, request.htmlResponse("").Header.Values("Set-Cookie")...)
	}()
	out.Status = http.StatusOK
	if page.access == NativeMemberLoginDenied {
		out.Status = http.StatusForbidden
		out.Gate, err = s.gate(ctx, page, request.values, frontend.AdminClassDeleteAccessDenied, page.message, false)
		return out, err
	}
	get := func(key string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(request.values, key, page.filter)
	}
	// Latest Page_Load: action then id, then the three-argument CheckManagerLvl.
	// lpage is a never-assigned field and remains "", even with incoming lpage.
	action, err := get("action")
	if err != nil {
		return out, err
	}
	id, err := get("id")
	if err != nil {
		return out, err
	}
	if page.envelope.Identity.Member == nil || page.user == nil || page.user.UserID == 0 {
		back, e := nativeAdminClassDeleteOriginalReturn(page, request.values)
		if e != nil {
			return out, e
		}
		q := url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "backurl": {back.URL}}
		out.Status, out.RedirectURL = http.StatusFound, "/waplogin.html?"+q.Encode()
		return out, nil
	}
	var password legacy.Text
	if page.user.ManagerLevel == "00" || page.user.ManagerLevel == "01" {
		password, err = get("needpassword")
		if err != nil {
			return out, err
		}
	}
	admission, err := nativeAdminClassDeleteCheckManager01(s.Common.Gate, r, page, password)
	if err != nil {
		return out, err
	}
	out.SetCookies = append(out.SetCookies, admission.SetCookies...)
	if admission.Outcome != auth.NativeAdminOperationGranted {
		state, message := frontend.AdminClassDeletePasswordRequired, "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a<br/>"
		switch admission.Outcome {
		case auth.NativeAdminOperationPasswordRequired:
		case auth.NativeAdminOperationPasswordRejected:
			state, message = frontend.AdminClassDeletePasswordRejected, "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>"
		case auth.NativeAdminOperationForbidden:
			state, out.Status = frontend.AdminClassDeleteAccessDenied, http.StatusForbidden
			translated, e := auth.GetWAPLang(legacy.TextFromString("\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!"), page.display.Lang)
			if e != nil {
				return out, e
			}
			message = translated.String()
		default:
			return out, ErrNativeAdminClassDelete
		}
		out.Gate, err = s.gate(ctx, page, request.values, state, message, state == frontend.AdminClassDeleteAccessDenied)
		return out, err
	}
	model, err := nativeAdminWAPClassModel(page)
	if err != nil {
		return out, err
	}
	input, err := nativeAdminClassDeleteInput(page, model)
	if err != nil || input.SiteID != admission.SiteID {
		return out, errors.Join(ErrNativeAdminClassDelete, err)
	}
	view := nativeAdminClassDeleteView(page, model, id.String())
	if view.SelectedClassID != view.ClassID {
		return out, ErrNativeAdminClassDelete
	}
	view.Action = action.String()
	if action.String() == "godel" {
		deleted, e := s.Common.Store.DeleteWAPClass(ctx, input)
		view, err = nativeAdminClassDeleteOutcome(view, deleted, e)
		if err != nil {
			return out, err
		}
	}
	// Preserve the selected pre-delete model. No reload, child recursion,
	// content cleanup, module list, class cache clear or extra redirect is added.
	out.View = view
	return out, nil
}

func nativeAdminClassDeleteOutcome(view frontend.AdminClassDeletePageView, deleted repository.NativeAdminWAPClassDeleteResult, failure error) (frontend.AdminClassDeletePageView, error) {
	// A submitted action is not execution evidence. Admission/metadata failures
	// before the repository's actual Exec prefix cannot acquire an attempt flag.
	if !deleted.Started || view.Action != "godel" || deleted.Completed && failure != nil {
		return frontend.AdminClassDeletePageView{}, errors.Join(ErrNativeAdminClassDelete, failure)
	}
	view.DeletionAttemptConfirmed = true
	if failure != nil {
		view.Error = nativeAdminLayoutErrorContent(failure.Error())
		return view, nil
	}
	if !deleted.Completed {
		return frontend.AdminClassDeletePageView{}, ErrNativeAdminClassDelete
	}
	// The original ignores affected rows; completed execution, including zero
	// rows/unreadable sql.Result, is the sole success evidence.
	view.Info, view.DeletionConfirmed = "OK", true
	view.Confirm = frontend.AdminClassDeleteLink{}
	return view, nil
}

func nativeAdminClassDeleteInput(page nativeMemberResolvedPage, model auth.ClassInfo) (repository.NativeAdminWAPClassDeleteInput, error) {
	if page.envelope.Site == nil || page.envelope.Site.SiteID <= 0 || model.ClassID < 0 {
		return repository.NativeAdminWAPClassDeleteInput{}, ErrNativeAdminClassDelete
	}
	return repository.NativeAdminWAPClassDeleteInput{SiteID: page.envelope.Site.SiteID, ClassID: model.ClassID}, nil
}

func nativeAdminClassDeleteView(page nativeMemberResolvedPage, model auth.ClassInfo, id string) frontend.AdminClassDeletePageView {
	userID := "0"
	if page.user != nil {
		userID = strconv.FormatInt(page.user.UserID, 10)
	}
	view := frontend.AdminClassDeletePageView{PageContext: frontend.ClonePageContext(page.context), SourceVersion: page.display.Ver.String(), AdmissionConfirmed: true, DisplayConfirmed: true, SelectedConfirmed: true,
		SiteID: page.context.SiteID, ClassID: page.context.ClassID, UserID: userID, SID: page.context.SID, Lang: page.context.Lang,
		SelectedClassID: strconv.FormatInt(model.ClassID, 10), ClassName: model.Name, ParentClassID: strconv.FormatInt(model.ParentID, 10), ID: id, LPage: ""}
	q := url.Values{"action": {"godel"}, "id": {id}, "siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "lpage": {""}}
	view.Confirm.URL = NativeAdminClassDeletePath + "?" + q.Encode()
	q = url.Values{"siteid": {page.context.SiteID}, "classid": {view.ParentClassID}, "lpage": {""}, "id": {id}}
	view.Return.URL = NativeAdminWAPLayoutPath + "?" + q.Encode()
	return view
}

// This is specifically the latest three-argument CheckManagerLvl("01","",back):
// IsLogin -> fixed empty classadmins -> exact 00/01 -> needPassWordToAdmin.
// It is not its bool overload or an inferred IsCheckUserManager wrapper.
func nativeAdminClassDeleteCheckManager01(gate auth.NativeMemberPasswordGate, r *http.Request, page nativeMemberResolvedPage, submitted legacy.Text) (auth.NativeAdminOperationResult, error) {
	if page.user == nil || page.user.UserID == 0 {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationLoginRequired}, nil
	}
	if page.user.ManagerLevel != "00" && page.user.ManagerLevel != "01" {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil
	}
	if r == nil || page.envelope.Site == nil {
		return auth.NativeAdminOperationResult{}, ErrNativeAdminClassDelete
	}
	userText := strconv.FormatInt(page.user.UserID, 10)
	in := auth.NativeMemberPasswordGateInput{Identity: &auth.NativeMemberPasswordIdentity{UserID: page.user.UserID, UserIDText: legacy.TextFromString(userText),
		Password: legacy.TextFromString(page.user.Password), ManagerLevel: legacy.TextFromString(page.user.ManagerLevel)}, Submitted: submitted}
	if cookie, e := r.Cookie("GET" + userText); e == nil {
		in.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
	} else if !errors.Is(e, http.ErrNoCookie) {
		return auth.NativeAdminOperationResult{}, e
	}
	decision, err := gate.Evaluate(in)
	if err != nil {
		return auth.NativeAdminOperationResult{}, err
	}
	out := auth.NativeAdminOperationResult{}
	switch decision.Outcome {
	case auth.NativeMemberPasswordLoginRequired:
		out.Outcome = auth.NativeAdminOperationLoginRequired
	case auth.NativeMemberPasswordRequired:
		out.Outcome = auth.NativeAdminOperationPasswordRequired
	case auth.NativeMemberPasswordRejected:
		out.Outcome = auth.NativeAdminOperationPasswordRejected
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		out.Outcome, out.SiteID, out.UserID = auth.NativeAdminOperationGranted, page.envelope.Site.SiteID, page.user.UserID
	default:
		return out, auth.ErrNativeAdminOperationUnconfirmed
	}
	if write := decision.CookieWrite; write != nil {
		cookie := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if err := nativeMemberLoginCookies([]string{cookie}); err != nil {
			return out, err
		}
		out.SetCookies = []string{cookie}
	}
	return out, nil
}

func nativeAdminClassDeleteGateFields(page nativeMemberResolvedPage, values legacy.RequestValues) ([]frontend.NativeHiddenField, error) {
	// Keep the shared actual snapshot/credential validation. Only the newly
	// proven deletion ASPX target is additionally migrated before that guard.
	copyValues := legacy.RequestValues{}
	for i, collection := range []legacy.Values{values.Query, values.Form} {
		cloned := make(legacy.Values, 0, len(collection))
		for _, parameter := range collection {
			p := legacy.Parameter{Name: slices.Clone(parameter.Name), Value: slices.Clone(parameter.Value)}
			if p.Name != nil && strings.EqualFold(p.Name.String(), "backurl") {
				value, err := nativeAdminClassDeleteNativeBackURL(p.Value.String(), page.context.SiteID, 0)
				if err != nil {
					return nil, err
				}
				p.Value = legacy.TextFromString(value)
			}
			cloned = append(cloned, p)
		}
		if i == 0 {
			copyValues.Query = cloned
		} else {
			copyValues.Form = cloned
		}
	}
	return nativeAdminWAPGateFields(page, copyValues)
}

func nativeAdminClassDeleteNativeBackURL(raw, site string, depth int) (string, error) {
	if depth > 4 {
		return "", ErrNativeAdminClassDelete
	}
	u, err := url.Parse(strings.ReplaceAll(raw, "&amp;", "&"))
	if err != nil {
		return "", err
	}
	if strings.EqualFold(strings.TrimPrefix(u.Path, "/"), "hjw/addclasswap_del.aspx") {
		u.Path = NativeAdminClassDeletePath
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	if back := q["backurl"]; len(back) > 0 {
		if len(back) != 1 {
			return "", ErrNativeAdminClassDelete
		}
		value, e := nativeAdminClassDeleteNativeBackURL(back[0], site, depth+1)
		if e != nil {
			return "", e
		}
		q.Set("backurl", value)
	}
	u.RawQuery = q.Encode()
	return nativeAdminWAPGateBackURL(u.String(), site, depth)
}

func nativeAdminClassDeleteOriginalReturn(page nativeMemberResolvedPage, values legacy.RequestValues) (frontend.AdminClassDeleteLink, error) {
	fields, err := nativeAdminClassDeleteGateFields(page, values)
	if err != nil {
		return frontend.AdminClassDeleteLink{}, err
	}
	q := url.Values{}
	for _, field := range fields {
		if field.Name != "sid" && !strings.EqualFold(field.Name, "csrf") {
			q.Set(field.Name, field.Value)
		}
	}
	return frontend.AdminClassDeleteLink{URL: NativeAdminClassDeletePath + "?" + q.Encode()}, nil
}

func (s *NativeAdminClassDeleteService) gate(ctx context.Context, page nativeMemberResolvedPage, values legacy.RequestValues, state frontend.AdminClassDeleteGateState, message string, originalReturn bool) (*frontend.AdminClassDeleteGateView, error) {
	if message == "" {
		return nil, ErrNativeAdminClassDelete
	}
	out := &frontend.AdminClassDeleteGateView{PageContext: frontend.ClonePageContext(page.context), SourceVersion: page.display.Ver.String(), State: state, Confirmed: true,
		Home: frontend.AdminClassDeleteLink{URL: nativeAdminLayoutLink("/wapindex.html", page.context.SiteID, "").URL}}
	if state == frontend.AdminClassDeleteAccessDenied {
		out.Message = nativeAdminWAPGateMessage(frontend.AdminLayoutClassAccessDenied, message)
		if originalReturn {
			back, err := nativeAdminClassDeleteOriginalReturn(page, values)
			if err != nil {
				return nil, err
			}
			out.Return = back
		}
		return out, nil // latest ShowWEB_list is empty, no view template lookup
	}
	if state != frontend.AdminClassDeletePasswordRequired && state != frontend.AdminClassDeletePasswordRejected {
		return nil, ErrNativeAdminClassDelete
	}
	fields, err := nativeAdminClassDeleteGateFields(page, values)
	if err != nil {
		return nil, err
	}
	openWeb, err := s.Common.Pages.setting("KL_Open_Web")
	if err != nil {
		return nil, err
	}
	class, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.ClassID))
	if err != nil {
		return nil, err
	}
	if page.envelope.Site == nil {
		return nil, ErrNativeAdminClassDelete
	}
	layout, err := (NativeMemberLayoutSource{OpenWeb: openWeb.String(), Templates: s.Common.Pages.Templates}).Read(ctx, page.envelope.Site.SiteID, class, page.display.Ver.String(), NativeMemberLayoutView)
	if err != nil {
		return nil, err
	}
	if layout != nil {
		cloned := *layout
		out.CustomLayout = &cloned
	}
	messageState := frontend.AdminLayoutClassPasswordRequired
	if state == frontend.AdminClassDeletePasswordRejected {
		messageState = frontend.AdminLayoutClassPasswordRejected
	}
	out.Message = nativeAdminWAPGateMessage(messageState, message)
	out.Password = &frontend.MemberPasswordPrompt{FormActionURL: NativeAdminClassDeletePath, HiddenFields: fields, ClientIP: page.ip,
		ShowDisableHint: page.user != nil && (page.user.ManagerLevel == "00" || page.user.ManagerLevel == "01")}
	return out, nil
}
