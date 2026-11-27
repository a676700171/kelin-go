package httpapp

import (
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Source-only private fixtures. No typed frontend ABI/route or SQL is claimed.
// All tests in this successor package are NOTRUN.
type nativeEditorRoutesFixture struct {
	page                   NativeAdminUserEditorRoutePage
	trace                  []string
	info, model, saved     *auth.WAPSmallTypeModel
	rename                 repository.NativeAdminOwnerRenameInput
	renameResult           repository.NativeAdminOwnerRenameResult
	deletedSite, deletedID int64
	fail                   string
}

func (f *nativeEditorRoutesFixture) PrepareNativeAdminUserEditorRoute(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeAdminUserEditorRoutePage, error) {
	f.trace = append(f.trace, "page")
	return f.page, nil
}
func (f *nativeEditorRoutesFixture) RenameNativeAdminOwner(_ context.Context, input repository.NativeAdminOwnerRenameInput) (repository.NativeAdminOwnerRenameResult, error) {
	f.trace = append(f.trace, "rename")
	f.rename = input
	if f.fail == "rename" {
		return repository.NativeAdminOwnerRenameResult{Attempted: true, ConfirmedCommands: 1}, errors.New("second command failed")
	}
	return f.renameResult, nil
}
func (f *nativeEditorRoutesFixture) ListNativeAdminIdentityTypes(context.Context, int64) ([]*auth.WAPSmallTypeModel, error) {
	f.trace = append(f.trace, "list")
	if f.fail == "list" {
		return nil, errors.New("list reload failed")
	}
	return []*auth.WAPSmallTypeModel{f.model}, nil
}
func (f *nativeEditorRoutesFixture) NativeAdminIdentityInfo(context.Context, int64) (*auth.WAPSmallTypeModel, error) {
	f.trace = append(f.trace, "info")
	return f.info, nil
}
func (f *nativeEditorRoutesFixture) NativeAdminIdentityType(context.Context, int64) (*auth.WAPSmallTypeModel, error) {
	f.trace = append(f.trace, "model")
	return f.model, nil
}
func (f *nativeEditorRoutesFixture) AddNativeAdminIdentityType(_ context.Context, model *auth.WAPSmallTypeModel) (int32, error) {
	f.trace = append(f.trace, "add")
	copy := *model
	f.saved = &copy
	if f.fail == "add" {
		return 0, errors.New("post-commit scalar failed")
	}
	return 9, nil
}
func (f *nativeEditorRoutesFixture) UpdateNativeAdminIdentityType(_ context.Context, model *auth.WAPSmallTypeModel) error {
	f.trace = append(f.trace, "update")
	copy := *model
	f.saved = &copy
	return nil
}
func (f *nativeEditorRoutesFixture) DeleteNativeAdminIdentityType(_ context.Context, site, id int64) error {
	f.trace = append(f.trace, "delete")
	f.deletedSite, f.deletedID = site, id
	return nil
}

type nativeEditorRouteIdentityFixture struct {
	record auth.NativeMemberIdentityRecord
}

func (f nativeEditorRouteIdentityFixture) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	if site != f.record.SiteID || user != f.record.UserID {
		return nil, nil
	}
	r := f.record
	return &r, nil
}

func nativeEditorRoutesTestBusiness(t *testing.T, role string) (NativeAdminUserEditorRoutesBusiness, *nativeEditorRoutesFixture, *ASPNETSession) {
	t.Helper()
	password, err := legacy.MD5Text(legacy.TextFromString("route-pass"))
	if err != nil {
		t.Fatal(err)
	}
	sid, err := legacy.EncodeSIDPayload("1000_8_1000_unused_ABCD1234EFGH5678")
	if err != nil {
		t.Fatal(err)
	}
	verified, err := (auth.NativeMemberIdentityService{Store: nativeEditorRouteIdentityFixture{auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1000,
		Password: password, ManagerLevel: legacy.TextFromString(role), SIDTimeOut: legacy.TextFromString("ABCD1234EFGH5678")}}}).Verify(context.Background(), 1000, legacy.TextFromString(sid))
	if err != nil || verified.Member == nil {
		t.Fatal("actual verifier fixture failed", err)
	}
	f := &nativeEditorRoutesFixture{renameResult: repository.NativeAdminOwnerRenameResult{Attempted: true, Complete: true, ConfirmedCommands: 2, UserMatched: 1, CounterMatched: 1}}
	f.page = NativeAdminUserEditorRoutePage{Site: &auth.SiteInfo{UserID: 1000}, User: &auth.UserInfo{SiteID: 1000, UserID: 1000, ManagerLevel: role, Username: "OldName"},
		Identity: verified.Member, Access: NativeMemberLoginAllowed, SiteIDText: "1000", DeploymentVersion: "2", Filter: legacy.NativeMemberInputFilter{Manager01: true, Manager04: true}}
	f.model = &auth.WAPSmallTypeModel{ID: 9, SiteID: 1000, Maker: 1001, Rank: 3, SysType: legacy.TextFromString("card"), SubclassName: legacy.TextFromString("VIP#ff0000_5_7")}
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	store, err := NewASPNETSessionStore(time.Minute, func() time.Time { return now }, func() (string, error) { return strings.Repeat("b", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	service := NativeAdminUserEditorRoutesBusiness{Pages: f, Store: f, Gate: auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return now, nil }, CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.Text{}}}
	return service, f, session
}

func nativeEditorRoutesTestExecute(t *testing.T, service NativeAdminUserEditorRoutesBusiness, session *ASPNETSession, operation NativeAdminUserEditorOperation, method string, form, query url.Values, files []*multipart.FileHeader) (NativeAdminUserEditorRouteResult, error) {
	t.Helper()
	r := httptest.NewRequest(method, "http://example.test/bbs/smalltypelist.aspx?"+query.Encode(), strings.NewReader(form.Encode()))
	values, err := legacy.ParseRequestValues(query.Encode(), []byte(form.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return service.Execute(context.Background(), r, NativeAdminUserEditorRouteRequest{Operation: operation, Values: values, Files: files}, session)
}

func nativeEditorRoutesTestToken(t *testing.T, service NativeAdminUserEditorRoutesBusiness, session *ASPNETSession, operation NativeAdminUserEditorOperation) string {
	t.Helper()
	query := url.Values{"needpassword": {"route-pass"}}
	if operation == NativeAdminUserIdentityModify {
		query.Set("id", "9")
	}
	out, err := nativeEditorRoutesTestExecute(t, service, session, operation, http.MethodGet, nil, query, nil)
	if err != nil || len(out.CSRF) != 64 {
		t.Fatal("actual gate did not admit business form", err)
	}
	return out.CSRF
}

func TestNativeAdminEditorRoutesRenameIsSelfAndHasNoInventedNameValidation(t *testing.T) {
	service, f, session := nativeEditorRoutesTestBusiness(t, "00")
	token := nativeEditorRoutesTestToken(t, service, session, NativeAdminUserRenameSelf)
	f.trace = nil
	form := url.Values{"action": {"gomod"}, "par0": {""}, "csrf": {token}, "needpassword": {"route-pass"}}
	out, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserRenameSelf, http.MethodPost, form, nil, nil)
	if err != nil || out.INFO != "OK" || f.rename.UserID != 1000 || f.rename.SiteID != 1000 || f.rename.OldUsername != "OldName" || f.rename.NewUsername != "" ||
		!reflect.DeepEqual(f.trace, []string{"page", "rename"}) {
		t.Fatal("self rename became edited-target rename or guessed validation", err, f.rename, f.trace)
	}
}

func TestNativeAdminEditorRoutesSourceUsesActualNativePageResolution(t *testing.T) {
	pages, fixture, _, session := nativePageTestSource(t)
	pages.Requests.Deployment = &auth.NativeMemberSiteDeployment{Version: "2", SiteID: "1000"}
	r, values := nativePageRequest(t, "/bbs/smalltypelist.html", true, "")
	unlock := session.LockRequest()
	page, err := pages.PrepareNativeAdminUserEditorRoute(context.Background(), r, values, session)
	unlock()
	if err != nil || page.Identity == nil || page.Access != NativeMemberLoginAllowed || page.SiteIDText != "1000" || page.User == nil ||
		page.User.UserID != 1001 || fixture.profileReads != 1 || page.DeploymentVersion != "2" {
		t.Fatal("editor route source bypassed real native resolver/profile/identity", err, fixture.profileReads)
	}
}

func TestNativeAdminEditorRoutesSourcePreservesExplicitDeploymentVersion(t *testing.T) {
	pages, fixture, _, session := nativePageTestSource(t)
	deployment := &auth.NativeMemberSiteDeployment{Version: "3", SiteID: "1000"}
	pages.Requests.Deployment = deployment
	r, values := nativePageRequest(t, "/bbs/smalltypelist.html", true, "")
	unlock := session.LockRequest()
	page, err := pages.PrepareNativeAdminUserEditorRoute(context.Background(), r, values, session)
	unlock()
	if err != nil || page.Identity == nil || page.Access != NativeMemberLoginAllowed || page.SiteIDText != deployment.SiteID ||
		page.User == nil || page.User.UserID != 1001 || fixture.profileReads != 1 || page.DeploymentVersion != deployment.Version {
		t.Fatal("editor source substituted a default for the explicit deployment", err, page.DeploymentVersion, fixture.profileReads)
	}
}

func TestNativeAdminEditorRoutesPasswordDeploymentRoleCSRFAndGETWritesDenied(t *testing.T) {
	for _, scenario := range []string{"password", "deployment0", "deployment1", "deputy", "locked", "csrf", "get-write", "target-user"} {
		t.Run(scenario, func(t *testing.T) {
			service, f, session := nativeEditorRoutesTestBusiness(t, "00")
			token := nativeEditorRoutesTestToken(t, service, session, NativeAdminUserRenameSelf)
			f.trace = nil
			form := url.Values{"action": {"gomod"}, "par0": {"NewName"}, "csrf": {token}, "needpassword": {"route-pass"}}
			method, query := http.MethodPost, url.Values{}
			switch scenario {
			case "password":
				form.Set("needpassword", "bad")
			case "deployment0":
				f.page.DeploymentVersion = "0"
			case "deployment1":
				f.page.DeploymentVersion = "1"
			case "deputy":
				f.page.User.ManagerLevel = "01"
			case "locked":
				f.page.User.LockUser = 1
			case "csrf":
				form.Set("csrf", "bad")
			case "get-write":
				method, query, form = http.MethodGet, form, nil
			case "target-user":
				form.Set("UserID", "71")
			}
			out, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserRenameSelf, method, form, query, nil)
			if out.INFO != "" || slicesContainsString(f.trace, "rename") {
				t.Fatal("denied request renamed owner", scenario, err, f.trace)
			}
			if scenario == "password" {
				if err != nil || out.PasswordGate.Outcome != auth.NativeMemberPasswordRejected {
					t.Fatal("password outcome not available to future common-page ABI", err, out.PasswordGate)
				}
			} else if err == nil {
				t.Fatal("guard failure was hidden", scenario)
			}
		})
	}
}

func slicesContainsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestNativeAdminEditorRoutesLatestAddCompositeAndOriginalNumericFallback(t *testing.T) {
	service, f, session := nativeEditorRoutesTestBusiness(t, "01")
	token := nativeEditorRoutesTestToken(t, service, session, NativeAdminUserIdentityList)
	f.trace = nil
	form := url.Values{"action": {"goadd"}, "csrf": {token}, "needpassword": {"route-pass"}, "subjectname": {"VIP#_"}, "color": {"#f_f"},
		"ordernum": {"not-numeric"}, "addpercent": {"5_#"}, "addpercent_exp": {"7"}}
	out, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityList, http.MethodPost, form, nil, nil)
	if err != nil || out.INFO != "ADDOK" || !reflect.DeepEqual(f.trace, []string{"page", "add", "list", "info"}) || f.saved.Rank != 0 || f.saved.SiteID != 1000 || f.saved.Maker != 1000 ||
		f.saved.SubclassName.String() != "VIP\uff03\uff3f#\uff03f\uff3ff_5\uff3f\uff03_7" || f.saved.SysType.String() != "card" {
		t.Fatal("latest source composite/fallback/order lost", err, f.trace, f.saved)
	}
}

func TestNativeAdminEditorRoutesModifyPreservesNonNumericRankAndSiteGate(t *testing.T) {
	service, f, session := nativeEditorRoutesTestBusiness(t, "01")
	token := nativeEditorRoutesTestToken(t, service, session, NativeAdminUserIdentityModify)
	f.trace = nil
	form := url.Values{"id": {"9"}, "action": {"gomod"}, "csrf": {token}, "needpassword": {"route-pass"}, "subjectname": {"New"}, "color": {"00ff00"},
		"ordernum": {"bad"}, "addpercent": {"11"}, "addpercent_exp": {"12"}}
	out, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityModify, http.MethodPost, form, nil, nil)
	if err != nil || out.INFO != "MODOK" || !reflect.DeepEqual(f.trace, []string{"page", "model", "update"}) || f.saved.Rank != 3 || f.saved.Maker != 1001 ||
		f.saved.SubclassName.String() != "New#00ff00_11_12" || f.model.SubclassName.String() != "VIP#ff0000_5_7" {
		t.Fatal("modify changed rank/maker or original loaded model", err, f.trace, f.saved)
	}
	f.model.SiteID, f.trace = 2000, nil
	out, err = nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityModify, http.MethodPost, form, nil, nil)
	if err != nil || !out.Ended || !reflect.DeepEqual(f.trace, []string{"page", "model"}) {
		t.Fatal("original cross-site End gate bypassed", err, f.trace)
	}
}

func TestNativeAdminEditorRoutesInfoAddUpdateAndDeleteNoopProtocol(t *testing.T) {
	service, f, session := nativeEditorRoutesTestBusiness(t, "01")
	token := nativeEditorRoutesTestToken(t, service, session, NativeAdminUserIdentityList)
	form := url.Values{"action": {"goaddinfo"}, "csrf": {token}, "needpassword": {"route-pass"}, "content": {"[b]No access[/b]"}}
	f.trace = nil
	out, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityList, http.MethodPost, form, nil, nil)
	if err != nil || out.INFO != "ADDOK" || !reflect.DeepEqual(f.trace, []string{"page", "info", "add", "list", "info"}) || f.saved.SysType.String() != "card_info" || f.saved.Rank != 0 {
		t.Fatal("latest goaddinfo add path missing", err, f.trace, f.saved)
	}
	f.info = &auth.WAPSmallTypeModel{ID: 12, SiteID: 1000, Maker: 2001, Rank: 5, SysType: legacy.TextFromString("card_info"), SubclassName: legacy.TextFromString("before")}
	f.trace = nil
	out, err = nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityList, http.MethodPost, form, nil, nil)
	if err != nil || out.INFO != "ADDOK" || !reflect.DeepEqual(f.trace, []string{"page", "info", "update", "list", "info"}) || f.saved.ID != 12 || f.saved.Maker != 2001 || f.saved.Rank != 5 || f.info.SubclassName.String() != "before" {
		t.Fatal("goaddinfo did not preserve current model", err, f.trace)
	}
	token = nativeEditorRoutesTestToken(t, service, session, NativeAdminUserIdentityDelete)
	form = url.Values{"action": {"godel"}, "csrf": {token}, "needpassword": {"route-pass"}}
	f.trace = nil
	out, err = nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityDelete, http.MethodPost, form, url.Values{"id": {"bad"}}, nil)
	if err != nil || out.INFO != "OK" || f.deletedSite != 1000 || f.deletedID != 0 || !reflect.DeepEqual(f.trace, []string{"page", "delete"}) {
		t.Fatal("source Query id fallback/scoped delete lost", err, f.trace)
	}
	form.Set("action", "godelall")
	f.trace = nil
	out, err = nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityDelete, http.MethodPost, form, nil, nil)
	if err != nil || out.INFO != "OK" || !reflect.DeepEqual(f.trace, []string{"page"}) {
		t.Fatal("source no-op godelall became a mutation", err, f.trace)
	}
}

func TestNativeAdminEditorRoutesPendingUploadAndPostWriteFailureAreTruthful(t *testing.T) {
	service, f, session := nativeEditorRoutesTestBusiness(t, "01")
	token := nativeEditorRoutesTestToken(t, service, session, NativeAdminUserIdentityList)
	form := url.Values{"action": {"goadd"}, "csrf": {token}, "needpassword": {"route-pass"}, "subjectname": {"VIP"}}
	f.trace = nil
	_, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityList, http.MethodPost, form, nil, []*multipart.FileHeader{{Filename: "icon.png"}})
	if !errors.Is(err, ErrNativeAdminUserEditorRoutesUpload) || !reflect.DeepEqual(f.trace, []string{"page"}) {
		t.Fatal("unbound upload became fake successful text add", err, f.trace)
	}
	for _, failure := range []string{"add", "list"} {
		f.fail, f.trace = failure, nil
		_, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserIdentityList, http.MethodPost, form, nil, nil)
		var receipt *NativeAdminUserEditorRouteError
		if !errors.As(err, &receipt) || !receipt.RetryForbidden || !slicesContainsString(f.trace, "add") {
			t.Fatal("committed/uncertain add was exposed as retryable form", err, f.trace)
		}
	}
	service, f, session = nativeEditorRoutesTestBusiness(t, "00")
	token = nativeEditorRoutesTestToken(t, service, session, NativeAdminUserRenameSelf)
	f.fail = "rename"
	out, err := nativeEditorRoutesTestExecute(t, service, session, NativeAdminUserRenameSelf, http.MethodPost,
		url.Values{"action": {"gomod"}, "csrf": {token}, "needpassword": {"route-pass"}, "par0": {"New"}}, nil, nil)
	var receipt *NativeAdminUserEditorRouteError
	if !errors.As(err, &receipt) || !receipt.RetryForbidden || out.INFO != "" || out.Rename.ConfirmedCommands != 1 {
		t.Fatal("rename prefix became complete success", err, out.Rename)
	}
}
