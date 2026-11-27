package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeSiteInfoControllerFixture struct {
	site repository.NativeAdminSiteInfo
	trace []string
	readErr, saveErr error
	state repository.NativeAdminSiteInfoSaveState
	badReadback bool
	outcome auth.NativeAdminOperationOutcome
}

func (f *nativeSiteInfoControllerFixture) Read(_ context.Context, siteID int64) (repository.NativeAdminSiteInfo, error) {
	if siteID != 7 { panic("untrusted site info read scope") }
	f.trace = append(f.trace, "read")
	return f.site, f.readErr
}

func (f *nativeSiteInfoControllerFixture) Save(_ context.Context, siteID int64, revision string, input auth.NativeAdminSiteInfoInput) (repository.NativeAdminSiteInfoSaveResult, error) {
	if siteID != 7 || revision != f.site.Revision { panic("untrusted site info save scope") }
	f.trace = append(f.trace, "save")
	fields, err := repository.NativeAdminSiteInfoExpectedFields(siteID, input)
	if err != nil { return repository.NativeAdminSiteInfoSaveResult{}, err }
	site := f.site
	site.Fields = fields
	if f.state == repository.NativeAdminSiteInfoSaved { site.Revision = strings.Repeat("b", 64) }
	if f.badReadback { site.Fields[9] = "wrong welcome message" }
	return repository.NativeAdminSiteInfoSaveResult{State: f.state, Site: site,
		WriteAttempted: f.state == repository.NativeAdminSiteInfoSaved || f.state == repository.NativeAdminSiteInfoUnconfirmed}, f.saveErr
}

func (f *nativeSiteInfoControllerFixture) Authorize(_ context.Context, identity *auth.NativeAdminOperationIdentity, _ string, _ legacy.Text) (auth.NativeAdminOperationResult, error) {
	f.trace = append(f.trace, "authorize")
	if identity.ScopeDenied || identity.LockUser == 1 { return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil }
	return auth.NativeAdminOperationResult{Outcome: f.outcome, SiteID: 7, UserID: 9}, nil
}

func newNativeSiteInfoControllerFixture(t *testing.T, completed bool) (*ASPNETSessionStore, *ASPNETSession, *nativeSiteInfoControllerFixture, nativeAdminOperationFactory) {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil { t.Fatal(err) }
	cookie := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := store.Open(&cookie)
	if err != nil { t.Fatal(err) }
	unlock := session.LockRequest()
	defer unlock()
	if !setAdminSession(session, &auth.UserModel{SiteID: 7, UserID: 9, ManagerLevel: "01"}) ||
		!session.SetString("Cache:SID", "fixture-native-sid") || !session.SetAdminMenu(nil) ||
		!session.SetString("NativeAdminSiteInfo:CSRF", "info-token") { t.Fatal("fixture Session initialization") }
	if completed {
		generation, err := nativeAdminBeginLoginAttempt(session)
		if err != nil { t.Fatal(err) }
		if err := nativeAdminPublishLoginProof(session, generation, 7, 9, "01", "fixture-native-sid"); err != nil { t.Fatal(err) }
	}
	fake := &nativeSiteInfoControllerFixture{state: repository.NativeAdminSiteInfoSaved, outcome: auth.NativeAdminOperationGranted,
		site: repository.NativeAdminSiteInfo{SiteID: 7, OwnerID: 7, Revision: strings.Repeat("a",64),
			Fields: [12]string{"title", "coin", "10", "1000", "1024", "jpg", "filter", "UA", "IP", "welcome", "100", "1"},
			Space: "50", UsedSpace: "20", EndTime: "无限期", Types: []repository.NativeAdminSiteInfoType{{ID:1,Name:"category"}}}}
	factory := func(_ context.Context, siteID, userID int64, _ *http.Request) (nativeAdminOperationServices, error) {
		if siteID != 7 || userID != 9 { panic("untrusted factory scope") }
		fake.trace = append(fake.trace, "factory")
		return nativeAdminOperationServices{Identity: &auth.NativeAdminOperationIdentity{SiteID:7,UserID:9,ManagerLevel:legacy.TextFromString("01")},
			Authorization: fake, Normalize: func(value legacy.Text)(legacy.Text,error){return (legacy.InputFilter{Manager:true}).WAP(value)},
			SiteInfoRequestValue: func(values legacy.RequestValues, name string)(legacy.Text,error){
				return legacy.NativeMemberRequestValue(values,name,legacy.NativeMemberInputFilter{Manager04:true,Manager01:true})
			}}, nil
	}
	return store, session, fake, factory
}

func nativeSiteInfoControllerRequest(method, query string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, "http://fixture.test/admin/siteinfo.html"+query, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name:ASPNETSessionCookieName,Value:"bbbbbbbbbbbbbbbbbbbbbbbb"})
	r.RemoteAddr = "192.0.2.1:4321"
	return r
}

func nativeSiteInfoControllerForm(fake *nativeSiteInfoControllerFixture) url.Values {
	form := url.Values{"action":{"gomod"},"csrf":{"info-token"},"revision":{fake.site.Revision}}
	for i, name := range auth.NativeAdminSiteInfoFieldNames() { form.Set(name, fake.site.Fields[i]) }
	return form
}

func TestNativeAdminSiteInfoControllerCompletedProofAndAdmission(t *testing.T) {
	store, _, fake, factory := newNativeSiteInfoControllerFixture(t, false)
	response, err := serveNativeAdminSiteInfoPage(context.Background(), nativeSiteInfoControllerRequest(http.MethodGet,"",nil), fake,factory,
		func(r *http.Request)(*adminPageContext,error){return openNativeAdminPage(store,r)})
	if err != nil || response.Status != 302 || len(fake.trace) != 0 { t.Fatal("cache-only identity reached storage",response.Status,err,fake.trace) }
	for _, failure := range []string{"csrf","revision","missing-field","action-query","duplicate","mime"} {
		t.Run(failure,func(t *testing.T){
			store, _, fake, factory := newNativeSiteInfoControllerFixture(t,true)
			form := nativeSiteInfoControllerForm(fake)
			query := ""
			switch failure {
			case "csrf": form.Set("csrf","wrong")
			case "revision": form.Set("revision","invalid")
			case "missing-field": form.Del("MailServerPassWord")
			case "action-query": query="?action=gomod"
			case "duplicate": form.Add("sitename","second")
			}
			r:=nativeSiteInfoControllerRequest(http.MethodPost,query,form)
			if failure=="mime" { r.Header.Set("Content-Type","application/json") }
			response, err:=serveNativeAdminSiteInfoPage(context.Background(),r,fake,factory,func(r *http.Request)(*adminPageContext,error){return openNativeAdminPage(store,r)})
			if err!=nil || response.Status<400 || len(fake.trace)!=0 { t.Fatal("invalid input reached effect",response.Status,err,fake.trace) }
		})
	}
}

func TestNativeAdminSiteInfoControllerFreshRoleAndPasswordBeforeRead(t *testing.T) {
	store,session,fake,factory:=newNativeSiteInfoControllerFixture(t,true)
	wrongRole:=func(ctx context.Context,siteID,userID int64,r *http.Request)(nativeAdminOperationServices,error){
		services,err:=factory(ctx,siteID,userID,r);services.Identity.ManagerLevel=legacy.TextFromString("04");return services,err
	}
	response,err:=serveNativeAdminSiteInfoPage(context.Background(),nativeSiteInfoControllerRequest(http.MethodGet,"",nil),fake,wrongRole,func(r *http.Request)(*adminPageContext,error){return openNativeAdminPage(store,r)})
	_,_,proof:=nativeAdminLoginIdentity(session)
	if err!=nil || response.Status!=302 || proof || !reflect.DeepEqual(fake.trace,[]string{"factory"}) { t.Fatal("role drift kept authority",response.Status,err,fake.trace) }
	store,_,fake,factory=newNativeSiteInfoControllerFixture(t,true)
	fake.outcome=auth.NativeAdminOperationPasswordRequired
	response,err=serveNativeAdminSiteInfoPage(context.Background(),nativeSiteInfoControllerRequest(http.MethodGet,"",nil),fake,factory,func(r *http.Request)(*adminPageContext,error){return openNativeAdminPage(store,r)})
	if err!=nil || response.Status!=200 || !strings.Contains(string(response.Body),`name="needpassword"`) || !reflect.DeepEqual(fake.trace,[]string{"factory","authorize"}) { t.Fatal("password gate did not precede storage",response.Status,err,fake.trace) }
}

func TestNativeAdminSiteInfoControllerSaveScopesAndReadback(t *testing.T) {
	for _, state:=range []repository.NativeAdminSiteInfoSaveState{repository.NativeAdminSiteInfoSaved,repository.NativeAdminSiteInfoUnchanged,repository.NativeAdminSiteInfoConflict,repository.NativeAdminSiteInfoUnconfirmed} {
		t.Run(string(state),func(t *testing.T){
			store,_,fake,factory:=newNativeSiteInfoControllerFixture(t,true)
			fake.state=state
			form:=nativeSiteInfoControllerForm(fake)
			if state==repository.NativeAdminSiteInfoSaved {form.Set("sitename","changed title")}
			form.Set("siteid","2000")
			response,err:=serveNativeAdminSiteInfoPage(context.Background(),nativeSiteInfoControllerRequest(http.MethodPost,"?siteid=3000",form),fake,factory,func(r *http.Request)(*adminPageContext,error){return openNativeAdminPage(store,r)})
			if err!=nil || !reflect.DeepEqual(fake.trace,[]string{"factory","authorize","read","save"}) {t.Fatal("direct save sequence",err,fake.trace)}
			expected:=http.StatusOK
			if state==repository.NativeAdminSiteInfoConflict {expected=http.StatusConflict}
			if state==repository.NativeAdminSiteInfoUnconfirmed {expected=http.StatusInternalServerError}
			if response.Status!=expected {t.Fatal("state was relabeled",response.Status,state)}
			if expected==200 && (!strings.Contains(string(response.Body),"更新成功！") || strings.Contains(string(response.Body),"<form")){t.Fatal("confirmed original result branch")}
		})
	}
}

func TestNativeAdminSiteInfoControllerBadReadAndFalseSaveNeverSuccess(t *testing.T) {
	for _, failure:=range []string{"read","readback","required","revision","owner","stored-newline","stored-encoded-newline"} {
		t.Run(failure,func(t *testing.T){
			store,_,fake,factory:=newNativeSiteInfoControllerFixture(t,true)
			form:=nativeSiteInfoControllerForm(fake)
			switch failure {
			case "read":fake.readErr=errors.New("read failed")
			case "readback":fake.badReadback=true
			case "required":form.Set("sitemoneyname"," ")
			case "revision":form.Set("revision",strings.Repeat("c",64))
			case "owner":fake.site.OwnerID=8
			case "stored-newline":fake.site.Fields[0]="title\nline"
			case "stored-encoded-newline":fake.site.Fields[0]="title&#10;line"
			}
			response,err:=serveNativeAdminSiteInfoPage(context.Background(),nativeSiteInfoControllerRequest(http.MethodPost,"",form),fake,factory,func(r *http.Request)(*adminPageContext,error){return openNativeAdminPage(store,r)})
			if err!=nil || response.Status<400 || strings.Contains(string(response.Body),"更新成功！") {t.Fatal("failure became success",response.Status,err)}
			wantSave:=failure=="readback"
			hasSave:=false
			for _, item:=range fake.trace {hasSave=hasSave||item=="save"}
			if hasSave!=wantSave {t.Fatal("save before admission or retried",fake.trace)}
		})
	}
}

func TestNativeAdminSiteInfoOptionalProviderRegistrationAndDuplicatePreflight(t *testing.T) {
	site,router,_,_,_:=nativeAdminSiteTestFixture(t)
	for _,route:=range router.Routes() {if route.Path=="/admin/siteinfo.html" {t.Fatal("nil optional provider registered a route")}}
	_,_,fake,_:=newNativeSiteInfoControllerFixture(t,true)
	d:=site.dependencies
	d.SiteInfo=fake
	withInfo,err:=NewNativeAdminSite(d)
	if err!=nil {t.Fatal(err)}
	registered:=gin.New()
	if err:=withInfo.RegisterNativeRoutes(registered);err!=nil {t.Fatal(err)}
	found:=false
	for _,route:=range registered.Routes() {
		found=found||route.Path=="/admin/siteinfo.html"
		if strings.Contains(strings.ToLower(route.Path),".aspx") {t.Fatal("original ASPX alias registered")}
	}
	if !found || len(fake.trace)!=0 {t.Fatal("provider route missing or registration reached storage")}
	response:=nativeAdminSiteTestServe(registered,nativeAdminSiteTestRequest(http.MethodPut,"/admin/siteinfo.html","",nil))
	if response.Code!=http.StatusMethodNotAllowed || response.Header().Get("Allow")!="GET, POST" || len(fake.trace)!=0 {t.Fatal("site-info method gate reached effects",response.Code)}
	for _,level:=range []string{"00","01","03","04"} {
		allowed:=false
		for _,route:=range withInfo.nativeAdminShellAvailablePaths(level) {allowed=allowed||route=="/admin/siteinfo.html"}
		if allowed!=(level=="00"||level=="01") {t.Fatal("presentation capability broadened roles",level)}
	}
	duplicate:=gin.New()
	duplicate.GET("/admin/siteinfo.html",func(*gin.Context){})
	pins:=nativeAdminSiteTestRoutePins(duplicate)
	if err:=withInfo.RegisterNativeRoutes(duplicate);err==nil || !reflect.DeepEqual(pins,nativeAdminSiteTestRoutePins(duplicate)) {t.Fatal("site-info duplicate left partial route registration",err)}
	var typedNil *nativeSiteInfoControllerFixture
	d.SiteInfo=typedNil
	if _,err:=NewNativeAdminSite(d);!errors.Is(err,ErrNativeAdminSiteDependencies) {t.Fatal("typed nil provider admitted",err)}
}
