package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeIdentityDefinitionsService struct {
	Pages        NativeMemberPages
	Sessions     *ASPNETSessionStore
	Store        NativeAdminUserEditorRouteStore
	Gate         auth.NativeMemberPasswordGate
	Upload       auth.NativeIdentityIconUploadSteps
	SpoolOptions *WAPAlbumUploadSpoolOptions
	Navigation   NativeIdentityDefinitionsNavigation
	ShowImg      func(string) (string, *frontend.BookViewImage, error)
	Observe      func(NativeAdminUserEditorRouteResult, error)
}

var _ frontend.IdentityDefinitionsPageService = NativeIdentityDefinitionsService{}
var _ frontend.IdentityDefinitionsSubmitService = NativeIdentityDefinitionsService{}

type NativeIdentityDefinitionsPageError struct {
	Cause          error
	Common         NativeMemberCommonResult
	Upload         auth.NativeIdentityIconUploadResult
	RetryForbidden bool
}

func (e *NativeIdentityDefinitionsPageError) Error() string {
	return "native identity definitions page continuation failed"
}
func (e *NativeIdentityDefinitionsPageError) Unwrap() error { return e.Cause }

type nativeIdentityDefinitionsFrame struct {
	page        nativeMemberResolvedPage
	back        string
	values      legacy.RequestValues
	files       []auth.NativeAlbumUploadFile
	spool       *wapAlbumUploadSpool
	desktopRead *nativeIdentityDefinitionsDesktopRead
}

type nativeIdentityDefinitionsSource struct {
	service NativeIdentityDefinitionsService
	frame   *nativeIdentityDefinitionsFrame
}

func (s nativeIdentityDefinitionsSource) PrepareNativeAdminUserEditorRoute(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeAdminUserEditorRoutePage, error) {
	resolverValues := values
	if s.frame.desktopRead != nil {
		resolverValues = s.frame.desktopRead.resolverValues
	}
	page, err := s.service.Pages.resolve(ctx, r, resolverValues, session, NativeMemberLayoutView)
	if err != nil {
		return NativeAdminUserEditorRoutePage{}, err
	}
	s.frame.page = page
	back, err := s.service.Navigation.back(ctx, page, values)
	if err != nil {
		return NativeAdminUserEditorRoutePage{}, err
	}
	s.frame.back = back
	if nativeIdentityDefinitionsDesktopReadMatches(s.frame.desktopRead, page) != nil {
		page.access = NativeMemberLoginDenied
		if page.message == "" {
			page.message = "\u4f1a\u5458\u4f1a\u8bdd\u65e0\u6548\uff0c\u8bf7\u91cd\u65b0\u767b\u5f55\u3002"
		}
		s.frame.page = page
	}
	out := NativeAdminUserEditorRoutePage{Site: page.envelope.Site, User: page.user, Access: page.access, Filter: page.filter,
		SiteIDText: page.context.SiteID, ClassIDText: page.context.ClassID, DeploymentVersion: page.envelope.Deployment.Version, SetCookies: slices.Clone(page.cookies)}
	if page.access == NativeMemberLoginAllowed {
		out.Identity = page.envelope.Identity.Member
	}
	return out, nil
}

func nativeIdentityDefinitionsPage(path string) (frontend.IdentityDefinitionsPage, NativeAdminUserEditorOperation, error) {
	switch path {
	case frontend.IdentityDefinitionsPath:
		return frontend.IdentityDefinitionsListPage, NativeAdminUserIdentityList, nil
	case frontend.IdentityDefinitionsModifyPath:
		return frontend.IdentityDefinitionsModifyPage, NativeAdminUserIdentityModify, nil
	case frontend.IdentityDefinitionsDeletePath:
		return frontend.IdentityDefinitionsDeletePage, NativeAdminUserIdentityDelete, nil
	case frontend.IdentityDefinitionsColorPath:
		return frontend.IdentityDefinitionsColorPage, "", nil
	}
	return "", "", ErrNativeIdentityDefinitions
}

func (s NativeIdentityDefinitionsService) parse(r *http.Request, f *nativeIdentityDefinitionsFrame) error {
	var body []byte
	var err error
	if r.Method == http.MethodPost && r.Body != nil {
		contentType := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.HasPrefix(contentType, "multipart/form-data") {
			if s.SpoolOptions == nil {
				return ErrNativeIdentityDefinitions
			}
			f.spool, err = newWAPAlbumUploadSpool(nativeAlbumOriginalSpoolOptions(*s.SpoolOptions))
			if err != nil {
				return err
			}
			form, files, err := readWAPAlbumUploadMultipartBody(r.Body, r.ContentLength, "utf-8", r.Header.Get("Content-Type"), f.spool)
			if err != nil {
				return err
			}
			f.values, err = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
			if err != nil {
				return err
			}
			f.values.Form = form
			for _, file := range files {
				f.files = append(f.files, auth.NativeAlbumUploadFile{Name: slices.Clone(file.FileName), Length: file.length(), Reader: file.reader})
			}
			return nil
		}
		if contentType != "" && !strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
			return ErrNativeIdentityDefinitions
		}
		if r.ContentLength > nativeAlbumOriginalRequestBytes {
			return ErrNativeIdentityDefinitions
		}
		body, err = io.ReadAll(io.LimitReader(r.Body, nativeAlbumOriginalRequestBytes+1))
		if err != nil {
			return err
		}
		if int64(len(body)) > nativeAlbumOriginalRequestBytes {
			return ErrNativeIdentityDefinitions
		}
	}
	f.values, err = legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	return err
}

func (s NativeIdentityDefinitionsService) LoadIdentityDefinitionsPage(ctx context.Context, r *http.Request) (frontend.IdentityDefinitionsResult, error) {
	if r == nil || r.Method != http.MethodGet {
		return frontend.IdentityDefinitionsResult{}, ErrNativeIdentityDefinitions
	}
	return s.run(ctx, r)
}

func (s NativeIdentityDefinitionsService) SubmitIdentityDefinitionsPage(ctx context.Context, r *http.Request) (frontend.IdentityDefinitionsResult, error) {
	if r == nil || r.Method != http.MethodPost {
		return frontend.IdentityDefinitionsResult{}, ErrNativeIdentityDefinitions
	}
	return s.run(ctx, r)
}

func (s NativeIdentityDefinitionsService) run(ctx context.Context, r *http.Request) (result frontend.IdentityDefinitionsResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || s.Sessions == nil || nativeMemberLoginMissing(s.Store) || s.ShowImg == nil || s.Upload.Store == nil {
		return result, ErrNativeIdentityDefinitions
	}
	page, operation, err := nativeIdentityDefinitionsPage(r.URL.Path)
	if err != nil || page == frontend.IdentityDefinitionsColorPage && r.Method != http.MethodGet {
		return result, ErrNativeIdentityDefinitions
	}
	f := &nativeIdentityDefinitionsFrame{}
	var business NativeAdminUserEditorRouteResult
	defer func() {
		if f.spool != nil {
			err = errors.Join(err, f.spool.close())
		}
		if err != nil && (business.WriteStarted || f.page.effects.RetryForbidden) {
			err = &NativeIdentityDefinitionsPageError{Cause: err, Common: f.page.effects, Upload: business.IconUpload, RetryForbidden: true}
		}
	}()
	if err = s.parse(r, f); err != nil {
		return result, err
	}
	if err = nativeIdentityDefinitionsDesktopReadInput(r, f); err != nil {
		return result, err
	}
	if err = nativeAdminUserEditorRouteScalarInput(f.values); err != nil {
		return result, err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return result, err
	}
	if page == frontend.IdentityDefinitionsColorPage {
		unlock := session.LockRequest()
		f.page, err = s.Pages.resolve(ctx, r, f.values, session, NativeMemberLayoutView)
		if err == nil {
			f.back, err = s.Navigation.back(ctx, f.page, f.values)
		}
		unlock()
		business.SetCookies = slices.Clone(f.page.cookies)
	} else {
		service := NativeAdminUserEditorRoutesBusiness{Pages: nativeIdentityDefinitionsSource{service: s, frame: f}, Store: s.Store, Gate: s.Gate, IconUpload: &s.Upload}
		business, err = service.Execute(ctx, r, NativeAdminUserEditorRouteRequest{Operation: operation, Values: f.values, IconFiles: f.files}, session)
		if s.Observe != nil {
			s.Observe(business, err)
		}
	}
	if err != nil && !errors.Is(err, ErrNativeAdminUserEditorRoutesDenied) {
		return result, nativeMemberPageEffectsFailure("identity definitions", err, f.page.effects)
	}
	if business.Ended {
		result.Status, result.Ended = http.StatusOK, true
	} else {
		result, err = s.project(ctx, r, page, f, business, err)
		if err != nil {
			return frontend.IdentityDefinitionsResult{}, nativeMemberPageEffectsFailure("identity definitions display", err, f.page.effects)
		}
	}
	result.SetCookies = slices.Clone(business.SetCookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return frontend.IdentityDefinitionsResult{}, e
		}
		result.SetCookies = append(result.SetCookies, header)
	}
	if err = nativeMemberLoginCookies(result.SetCookies); err != nil {
		return frontend.IdentityDefinitionsResult{}, err
	}
	if !result.Ended {
		err = frontend.ValidateIdentityDefinitionsView(result.View)
	}
	return result, err
}

func nativeIdentityDefinitionsHidden(page frontend.PageContext, action, back, csrf, id string) []frontend.NativeHiddenField {
	fields := []frontend.NativeHiddenField{{Name: "action", Value: action}, {Name: "siteid", Value: page.SiteID}, {Name: "classid", Value: page.ClassID}}
	if id != "" {
		fields = append(fields, frontend.NativeHiddenField{Name: "id", Value: id})
	}
	return append(fields, frontend.NativeHiddenField{Name: "backurl", Value: back}, frontend.NativeHiddenField{Name: "csrf", Value: csrf})
}

func (s NativeIdentityDefinitionsService) link(ctx context.Context, page frontend.PageContext, key, label, path string, query url.Values) (frontend.BookListLink, error) {
	target, err := s.Navigation.target(ctx, nativeIdentityDefinitionsURL(path, page, query), page)
	return frontend.BookListLink{Key: key, Label: label, URL: target}, err
}

func (s NativeIdentityDefinitionsService) project(ctx context.Context, r *http.Request, page frontend.IdentityDefinitionsPage, f *nativeIdentityDefinitionsFrame, b NativeAdminUserEditorRouteResult, cause error) (result frontend.IdentityDefinitionsResult, err error) {
	view := frontend.IdentityDefinitionsView{PageContext: frontend.ClonePageContext(f.page.context), Page: page, Outcome: frontend.IdentityDefinitionsReady, INFO: b.INFO, CustomLayout: f.page.layout}
	result.Status = http.StatusOK
	upPath, upQuery := s.Navigation.AdminReturnPath, url.Values{"classid": {"0"}}
	if page == frontend.IdentityDefinitionsModifyPage {
		upPath = frontend.IdentityDefinitionsPath
	}
	if page == frontend.IdentityDefinitionsDeletePage {
		upPath = frontend.IdentityDefinitionsPath
		upQuery = url.Values{
			"backurl": {f.back}, "page": {f.values.Query.Get("page").String()}, "favtypeid": {f.values.Query.Get("favtypeid").String()}}
	}
	up, err := s.link(ctx, view.PageContext, "up", "\u8fd4\u56de\u4e0a\u7ea7", upPath, upQuery)
	if err != nil {
		return result, err
	}
	home, err := s.link(ctx, view.PageContext, "home", "\u8fd4\u56de\u9996\u9875", frontend.HomepagePath, url.Values{"classid": {"0"}})
	if err != nil {
		return result, err
	}
	view.ReturnLinks = []frontend.BookListLink{up, home}
	view.SourceLink = frontend.BookListLink{Key: "source", Label: "[\u8fd4\u56de\u6e90\u6765\u9875]", URL: f.back}
	if page == frontend.IdentityDefinitionsDeletePage {
		view.ReturnLinks = []frontend.BookListLink{up}
		view.SourceLink = frontend.BookListLink{}
	}
	if cause != nil || f.page.access == NativeMemberLoginDenied {
		view.Outcome, view.Message = frontend.IdentityDefinitionsDenied, f.page.message
		if view.Message == "" {
			view.Message = "\u6ca1\u6709\u8db3\u591f\u7684\u7ba1\u7406\u6743\u9650\u3002"
		}
		view.INFO, view.CustomLayout = "", nil
		result.Status, result.View = http.StatusForbidden, view
		return result, nil
	}
	if page == frontend.IdentityDefinitionsColorPage {
		view.ReturnLinks = []frontend.BookListLink{{Key: "up", Label: "\u8fd4\u56de\u4e0a\u7ea7", URL: f.back}}
		view.SourceLink = frontend.BookListLink{}
		result.View = view
		return result, nil
	}
	if b.PasswordGate.Outcome == auth.NativeMemberPasswordRequired || b.PasswordGate.Outcome == auth.NativeMemberPasswordRejected {
		view.Outcome = frontend.IdentityDefinitionsPasswordRequired
		if b.PasswordGate.Outcome == auth.NativeMemberPasswordRejected {
			view.Outcome = frontend.IdentityDefinitionsPasswordRejected
		}
		action := ""
		id := ""
		if page == frontend.IdentityDefinitionsModifyPage {
			action = "mod"
			id = f.values.Query.Get("id").String()
			if id == "" {
				id = f.values.Form.Get("id").String()
			}
		}
		if page == frontend.IdentityDefinitionsDeletePage {
			action = "del"
		}
		fields := nativeIdentityDefinitionsHidden(view.PageContext, action, f.back, b.CSRF, id)
		actionURL := r.URL.Path
		if page == frontend.IdentityDefinitionsDeletePage {
			actionURL = nativeIdentityDeleteActionURL(f.values)
		}
		view.PasswordPrompt = &frontend.IdentityDefinitionsPasswordPrompt{ActionURL: actionURL, HiddenFields: fields, ClientIP: f.page.ip,
			ShowDisableHint: s.Gate.PasswordPromptDisabled.String() != "1"}
		view.INFO, view.CustomLayout = "", nil
		result.View = view
		return result, nil
	}
	if b.PasswordGate.Outcome != auth.NativeMemberPasswordGranted && b.PasswordGate.Outcome != auth.NativeMemberPasswordBypassed {
		return result, ErrNativeIdentityDefinitions
	}
	if page == frontend.IdentityDefinitionsDeletePage {
		if b.INFO != "OK" {
			view.Confirmation = &frontend.IdentityDefinitionsDeleteForm{ActionURL: nativeIdentityDeleteActionURL(f.values),
				QueryID: f.values.Query.Get("id").String(), Page: f.values.Query.Get("page").String(), FavTypeID: f.values.Query.Get("favtypeid").String(),
				HiddenFields: nativeIdentityDefinitionsHidden(view.PageContext, "godel", f.back, b.CSRF, "")}
		}
		result.View = view
		return result, nil
	}
	if page == frontend.IdentityDefinitionsModifyPage && b.INFO == "MODOK" {
		result.View = view
		return result, nil
	}
	action := "goadd"
	id := ""
	if page == frontend.IdentityDefinitionsModifyPage {
		action = "gomod"
		id = b.Fields["id"]
	}
	color, err := s.link(ctx, view.PageContext, "color", "\u67e5\u770b\u989c\u8272\u4ee3\u7801", frontend.IdentityDefinitionsColorPath, url.Values{"backurl": {nativeIdentityDefinitionsURL(frontend.IdentityDefinitionsPath, view.PageContext, nil)}})
	if err != nil {
		return result, err
	}
	view.Form = &frontend.IdentityDefinitionsForm{ActionURL: r.URL.Path, HiddenFields: nativeIdentityDefinitionsHidden(view.PageContext, action, f.back, b.CSRF, id),
		SubjectName: b.Fields["subjectname"], Color: b.Fields["color"], AddPercent: b.Fields["addpercent"], AddPercentExp: b.Fields["addpercent_exp"], OrderNum: b.Fields["ordernum"],
		Upload: &frontend.IdentityDefinitionsUpload{}, ColorLink: color}
	if page == frontend.IdentityDefinitionsListPage {
		preview, err := s.link(ctx, view.PageContext, "preview", "\u67e5\u770b\u6548\u679c", NativeGroupInfoPath, url.Values{"backurl": {nativeIdentityDefinitionsURL(r.URL.Path, view.PageContext, nil)}})
		if err != nil {
			return result, err
		}
		view.List = &frontend.IdentityDefinitionsList{NoDefinitions: b.Types == nil, Preview: preview, InfoForm: &frontend.IdentityDefinitionsInfoForm{
			ActionURL: frontend.IdentityDefinitionsPath, HiddenFields: nativeIdentityDefinitionsHidden(view.PageContext, "goaddinfo", f.back, b.CSRF, ""), Content: b.Content}}
		for _, row := range b.Types {
			if row == nil {
				return result, ErrNativeIdentityDefinitions
			}
			definition, err := s.definition(ctx, view.PageContext, f.back, row)
			if err != nil {
				return result, err
			}
			view.List.Rows = append(view.List.Rows, definition)
		}
	}
	result.View = view
	return result, nil
}

func nativeIdentityDeleteActionURL(values legacy.RequestValues) string {
	query := url.Values{"id": {values.Query.Get("id").String()}}
	for _, name := range []string{"page", "favtypeid"} {
		if value := values.Query.Get(name).String(); value != "" {
			query.Set(name, value)
		}
	}
	return frontend.IdentityDefinitionsDeletePath + "?" + query.Encode()
}

func (s NativeIdentityDefinitionsService) definition(ctx context.Context, page frontend.PageContext, back string, row *auth.WAPSmallTypeModel) (out frontend.IdentityDefinitionRow, err error) {
	out.ID, out.Rank = strconv.FormatInt(row.ID, 10), strconv.FormatInt(row.Rank, 10)
	parts := strings.Split(row.SubclassName.String()+"__", "_")
	nameColor := strings.Split(parts[0]+"#", "#")
	out.Color, out.AddPercent, out.AddPercentExp = nameColor[1], parts[1], parts[2]
	out.Name, out.Image, err = s.ShowImg(row.SubclassName.String())
	if err != nil {
		return out, err
	}
	query := url.Values{"id": {out.ID}, "classid": {"0"}, "backurl": {back}, "action": {"mod"}}
	out.Modify, err = s.link(ctx, page, "modify", "\u4fee", frontend.IdentityDefinitionsModifyPath, query)
	if err != nil {
		return out, err
	}
	query.Set("action", "del")
	out.Delete, err = s.link(ctx, page, "delete", "\u5220", frontend.IdentityDefinitionsDeletePath, query)
	if err != nil {
		return out, err
	}
	out.Permission, err = s.link(ctx, page, "permission", "\u67e5\u770b\u6743\u9650", frontend.GroupViewPermissionPath, url.Values{"toid": {out.ID}})
	return out, err
}
