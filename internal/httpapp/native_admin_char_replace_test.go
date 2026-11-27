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

	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// This fixture verifies controller admission and effect order, NOT actual SQL
// qualification. Real command-pool admission belongs to the parent preflight.
type nativeCharReplaceControllerFixture struct{
	ready bool
	limit,failAddAt int
	trace []string
	rawOld,rawNew []string
	record repository.NativeCharReplaceRecord
	listKey string
	lastPage int64
}
func(f *nativeCharReplaceControllerFixture)Ready()bool{return f!=nil&&f.ready}
func(f *nativeCharReplaceControllerFixture)BatchLimit()int{return f.limit}
func(f *nativeCharReplaceControllerFixture)Read(_ context.Context,site,id int64)(repository.NativeCharReplaceRecord,error){
	if site!=7||id!=1{panic("untrusted rule read scope")};f.trace=append(f.trace,"read");return f.record,nil
}
func(f *nativeCharReplaceControllerFixture)List(_ context.Context,site,page int64,key legacy.Text)(repository.NativeCharReplacePage,error){
	if site!=7{panic("untrusted list scope")};f.trace=append(f.trace,"list");f.listKey,f.lastPage=key.String(),page
	return repository.NativeCharReplacePage{Rows:[]repository.NativeCharReplaceRecord{f.record},Total:1,Page:1,Size:30,Key:key},nil
}
func(f *nativeCharReplaceControllerFixture)Add(_ context.Context,site,user int64,old,replacement legacy.Text)(repository.NativeCharReplaceMutation,error){
	if site!=7||user!=9{panic("untrusted add scope")};f.trace=append(f.trace,"add");f.rawOld=append(f.rawOld,old.String());f.rawNew=append(f.rawNew,replacement.String())
	if f.failAddAt>0&&len(f.rawOld)==f.failAddAt{return repository.NativeCharReplaceMutation{WriteAttempted:true},repository.ErrNativeCharReplaceUnconfirmed}
	model,err:=auth.NativeCharReplaceAddModel(site,user,old,replacement);if err!=nil{return repository.NativeCharReplaceMutation{},err};model.ID=int64(len(f.rawOld))+10
	record:=repository.NativeCharReplaceRecord{Rule:model,Revision:strings.Repeat("b",64)}
	return repository.NativeCharReplaceMutation{WriteAttempted:true,Confirmed:true,Record:&record},nil
}
func(f *nativeCharReplaceControllerFixture)Modify(_ context.Context,site,id int64,revision string,old,replacement legacy.Text)(repository.NativeCharReplaceMutation,error){
	if site!=7||id!=1||revision!=f.record.Revision{panic("untrusted modify scope")};f.trace=append(f.trace,"modify")
	model,err:=auth.NativeCharReplaceModifyModel(f.record.Rule,old,replacement);if err!=nil{return repository.NativeCharReplaceMutation{},err};f.record=repository.NativeCharReplaceRecord{Rule:model,Revision:strings.Repeat("b",64)}
	return repository.NativeCharReplaceMutation{WriteAttempted:true,Confirmed:true,Record:&f.record},nil
}
func(f *nativeCharReplaceControllerFixture)Delete(_ context.Context,site,id int64,revision string)(repository.NativeCharReplaceMutation,error){
	if site!=7||id!=1||revision!=f.record.Revision{panic("untrusted delete scope")};f.trace=append(f.trace,"delete");return repository.NativeCharReplaceMutation{WriteAttempted:true,Confirmed:true},nil
}

func nativeCharReplaceControllerRequest(kind,method,query string,form url.Values)*http.Request{
	r:=httptest.NewRequest(method,"http://fixture.test/admin/charreplace/"+kind+".html"+query,strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.AddCookie(&http.Cookie{Name:ASPNETSessionCookieName,Value:"bbbbbbbbbbbbbbbbbbbbbbbb"});return r
}

func newNativeCharReplaceControllerFixture(t *testing.T,completed bool)(*ASPNETSessionStore,*ASPNETSession,*nativeCharReplaceControllerFixture,nativeAdminOperationFactory,*auth.WAPApplicationState){
	t.Helper();sessions,session,_,base:=newNativeSiteInfoControllerFixture(t,completed)
	unlock:=session.LockRequest();for _,kind:=range []string{"list","add","mod","del"}{if !session.SetString("NativeAdminCharReplace:CSRF:"+kind,"replace-token"){t.Fatal("token initialization")}};unlock()
	model,_:=auth.NativeCharReplaceAddModel(7,9,legacy.TextFromString("a"),legacy.TextFromString("b"));model.ID=1;model.MakerID=99
	f:=&nativeCharReplaceControllerFixture{ready:true,limit:10,record:repository.NativeCharReplaceRecord{Rule:model,Revision:strings.Repeat("a",64)}}
	factory:=func(ctx context.Context,site,user int64,r *http.Request)(nativeAdminOperationServices,error){
		f.trace=append(f.trace,"factory");services,err:=base(ctx,site,user,r)
		services.SiteInfoRequestValue=func(values legacy.RequestValues,name string)(legacy.Text,error){
			if name=="oldchar"||name=="newchar"{panic("raw character input was normalized")}
			return legacy.NativeMemberRequestValue(values,name,legacy.NativeMemberInputFilter{Manager04:true,Manager01:true})
		};return services,err
	}
	return sessions,session,f,factory,&auth.WAPApplicationState{}
}

func runNativeCharReplaceController(r *http.Request,sessions *ASPNETSessionStore,store NativeAdminCharReplaceStore,factory nativeAdminOperationFactory,application *auth.WAPApplicationState)(Response,error){
	return serveNativeAdminCharReplace(context.Background(),r,store,factory,func(r *http.Request)(*adminPageContext,error){return openNativeAdminCharReplacePage(sessions,r)},application,
		func(page repository.NativeCharReplacePage)([]render.NativeCharReplaceLink,[]render.NativeCharReplaceLink,error){return nil,nil,nil})
}

func TestNativeCharReplaceControllerBulkRawBlankAndEmptyReplacement(t *testing.T){
	sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,true)
	cacheKey,_:=auth.NativeCharReplaceCacheKey(7);if err:=application.Set(cacheKey,[]*auth.WAPAdShowModel{{SecondShowTop:legacy.TextFromString("old")}});err!=nil{t.Fatal(err)}
	form:=url.Values{"action":{"gomod"},"csrf":{"replace-token"},"oldchar":{" \r\n"," '<>&$0\r\n&amp; "},"newchar":{"ignored",""},"siteid":{"999"},"userid":{"888"}}
	response,err:=runNativeCharReplaceController(nativeCharReplaceControllerRequest("add",http.MethodPost,"",form),sessions,f,factory,application)
	value,_,cacheErr:=application.Get(cacheKey)
	if err!=nil||response.Status!=http.StatusOK||cacheErr!=nil||value!=nil||!reflect.DeepEqual(f.trace,[]string{"factory","add"})||!reflect.DeepEqual(f.rawOld,[]string{" '<>&$0\r\n&amp; "})||!reflect.DeepEqual(f.rawNew,[]string{""})||!strings.Contains(string(response.Body),"NO.1 Failure")||!strings.Contains(string(response.Body),"NO.2 Success!"){t.Fatal(response.Status,err,f.trace,f.rawOld,f.rawNew,string(response.Body),cacheErr)}
}

func TestNativeCharReplaceControllerPartialBulkStopsNoRetry(t *testing.T){
	sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,true);f.failAddAt=2
	form:=url.Values{"action":{"gomod"},"csrf":{"replace-token"},"oldchar":{"a","b","c"},"newchar":{"x","y","z"}}
	response,err:=runNativeCharReplaceController(nativeCharReplaceControllerRequest("add",http.MethodPost,"",form),sessions,f,factory,application)
	if err!=nil||response.Status!=http.StatusInternalServerError||len(f.rawOld)!=2||!strings.Contains(string(response.Body),"NO.1 Success!")||strings.Contains(string(response.Body),`name="gt"`){t.Fatal(response.Status,err,f.trace,string(response.Body))}
}

func TestNativeCharReplaceControllerAdmissionStopsBeforeFactory(t *testing.T){
	for _,scenario:=range []string{"proof","csrf","query-password","query-csrf","query-action","duplicate-action","pair-length","method","mime"}{t.Run(scenario,func(t *testing.T){
		sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,scenario!="proof")
		form:=url.Values{"action":{"gomod"},"csrf":{"replace-token"},"oldchar":{"a"},"newchar":{"b"}};query:="";method:=http.MethodPost;want:=http.StatusBadRequest
		switch scenario{case "proof":want=http.StatusFound;case "csrf":form.Set("csrf","bad");want=http.StatusForbidden;case "query-password":query="?needpassword=x";case "query-csrf":query="?csrf=x";case "query-action":query="?action=gomod";case "duplicate-action":form.Add("Action","gomod");case "pair-length":form.Add("oldchar","b");case "method":method=http.MethodPut;want=http.StatusMethodNotAllowed;case "mime":want=http.StatusUnsupportedMediaType}
		r:=nativeCharReplaceControllerRequest("add",method,query,form);if scenario=="mime"{r.Header.Set("Content-Type","application/json")}
		response,err:=runNativeCharReplaceController(r,sessions,f,factory,application)
		if err!=nil||response.Status!=want||len(f.rawOld)!=0{t.Fatal(response.Status,want,err,f.trace)}
		if scenario!="pair-length"&&len(f.trace)!=0{t.Fatal("early admission reached factory",f.trace)}
	})}
}

func TestNativeCharReplaceOpenerAllowsOnlyBulkRepeatedPairs(t *testing.T){
	for _,kind:=range []string{"list","add","mod","del"}{t.Run(kind,func(t *testing.T){
		sessions,_,_,_,_:=newNativeCharReplaceControllerFixture(t,true)
		form:=url.Values{"oldchar":{"a","b"},"newchar":{"c","d"}}
		page,err:=openNativeAdminCharReplacePage(sessions,nativeCharReplaceControllerRequest(kind,http.MethodPost,"",form))
		if kind=="add"{if err!=nil||page==nil||len(nativeCharReplaceFormValues(page.values.Form,"oldchar"))!=2{t.Fatal(err)}}else if err==nil{t.Fatal("duplicate accepted outside bulk add")}
	})}
}

func TestNativeCharReplaceControllerFreshScopeAndChangedAction(t *testing.T){
	for _,scenario:=range []string{"denied","lock","wrong-site","changed-action","missing-filter","03"}{t.Run(scenario,func(t *testing.T){
		sessions,session,f,base,application:=newNativeCharReplaceControllerFixture(t,true)
		if scenario=="03"{unlock:=session.LockRequest();generation,err:=nativeAdminBeginLoginAttempt(session);if err!=nil{t.Fatal(err)};session.SetString("Cache:ManagerLvl","03");if err:=nativeAdminPublishLoginProof(session,generation,7,9,"03","fixture-native-sid");err!=nil{t.Fatal(err)};unlock()}
		factory:=func(ctx context.Context,site,user int64,r *http.Request)(nativeAdminOperationServices,error){services,err:=base(ctx,site,user,r)
			switch scenario{case "denied":services.Identity.ScopeDenied=true;case "lock":services.Identity.LockUser=1;case "wrong-site":services.Identity.SiteID=8;case "missing-filter":services.SiteInfoRequestValue=nil;case "03":services.Identity.ManagerLevel=legacy.TextFromString("03");case "changed-action":services.SiteInfoRequestValue=func(legacy.RequestValues,string)(legacy.Text,error){return legacy.TextFromString("changed"),nil}}
			return services,err}
		response,err:=runNativeCharReplaceController(nativeCharReplaceControllerRequest("list",http.MethodGet,"",nil),sessions,f,factory,application)
		if err!=nil||response.Status==http.StatusOK||!reflect.DeepEqual(f.trace,[]string{"factory"}){t.Fatal(response.Status,err,f.trace)}
	})}
}

func TestNativeCharReplaceControllerModifyMakerZeroAndStaleRevision(t *testing.T){
	for _,stale:=range []bool{false,true}{t.Run(map[bool]string{false:"fresh",true:"stale"}[stale],func(t *testing.T){
		sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,true)
		form:=url.Values{"action":{"gomod"},"csrf":{"replace-token"},"id":{"1"},"revision":{f.record.Revision},"oldchar":{" '<>&$0"},"newchar":{""}}
		if stale{form.Set("revision",strings.Repeat("c",64))}
		response,err:=runNativeCharReplaceController(nativeCharReplaceControllerRequest("mod",http.MethodPost,"",form),sessions,f,factory,application)
		want:=http.StatusOK;trace:=[]string{"factory","read","modify"};if stale{want=http.StatusConflict;trace=[]string{"factory","read"}}
		if err!=nil||response.Status!=want||!reflect.DeepEqual(f.trace,trace)||!stale&&(f.record.Rule.MakerID!=0||f.record.Rule.Old.String()!=" '<>&$0"||f.record.Rule.New.String()!=""){t.Fatal(response.Status,err,f.trace,f.record)}
	})}
}

func TestNativeCharReplaceControllerListInvalidatesAndUsesLatestScalar(t *testing.T){
	sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,true)
	key,_:=auth.NativeCharReplaceCacheKey(7);application.Set(key,"cached")
	response,err:=runNativeCharReplaceController(nativeCharReplaceControllerRequest("list",http.MethodGet,"?action=class&key=%20a%20&page=2&getTotal=123&siteid=999",nil),sessions,f,factory,application)
	value,_,_:=application.Get(key)
	if err!=nil||response.Status!=http.StatusOK||value!=nil||f.listKey!=" a "||f.lastPage!=2||!reflect.DeepEqual(f.trace,[]string{"factory","list"}){t.Fatal(response.Status,err,f.trace,f.listKey,f.lastPage)}
}

type nativeCharReplaceReaderFixture struct{rules []*auth.WAPAdShowModel;sites []int64;err error}
func(f *nativeCharReplaceReaderFixture)ReplacementRules(_ context.Context,site int64)([]*auth.WAPAdShowModel,error){f.sites=append(f.sites,site);return f.rules,f.err}

func TestNativeCharReplaceDirectAdapterSharedCacheReloadAndProviderOrder(t *testing.T){
	application:=&auth.WAPApplicationState{}
	reader:=&nativeCharReplaceReaderFixture{rules:[]*auth.WAPAdShowModel{{SecondShowTop:legacy.TextFromString("a"),SecondShowDown:legacy.TextFromString("b")},{SecondShowTop:legacy.TextFromString("b"),SecondShowDown:legacy.TextFromString("c")}}}
	for i:=0;i<2;i++{got,err:=RenderNativeCharReplaceContent(context.Background(),reader,application,7,legacy.TextFromString("a"));if err!=nil||got.String()!="c"{t.Fatal(got,err)}}
	if !reflect.DeepEqual(reader.sites,[]int64{7}){t.Fatal("cache hit read repository",reader.sites)}
	if err:=repository.NativeCharReplaceInvalidate(application,7);err!=nil{t.Fatal(err)}
	reader.rules=[]*auth.WAPAdShowModel{{SecondShowTop:legacy.TextFromString("a"),SecondShowDown:legacy.TextFromString("")}}
	got,err:=RenderNativeCharReplaceContent(context.Background(),reader,application,7,legacy.TextFromString("a"));if err!=nil||got.String()!=""||!reflect.DeepEqual(reader.sites,[]int64{7,7}){t.Fatal(got,err,reader.sites)}
	reader.err=errors.New("read unavailable");if _,err:=RenderNativeCharReplaceContent(context.Background(),reader,application,8,legacy.TextFromString("a"));!errors.Is(err,reader.err){t.Fatal("cross-site reused wrong cache",err)}
}

func TestNativeCharReplaceRegistrationPartialTypedNilAndUnavailable(t *testing.T){
	store:=&nativeCharReplaceControllerFixture{ready:true,limit:1};navigation:=NativeCharReplaceNavigation(func(repository.NativeCharReplacePage)([]render.NativeCharReplaceLink,[]render.NativeCharReplaceLink,error){return nil,nil,nil})
	var typedNil *nativeCharReplaceControllerFixture
	for _,d:=range []NativeAdminSiteDependencies{{CharReplace:store},{CharReplaceApplication:&auth.WAPApplicationState{}},{CharReplaceNavigation:navigation},{CharReplace:typedNil,CharReplaceApplication:&auth.WAPApplicationState{},CharReplaceNavigation:navigation},{CharReplace:&nativeCharReplaceControllerFixture{ready:false,limit:1},CharReplaceApplication:&auth.WAPApplicationState{},CharReplaceNavigation:navigation}}{if nativeCharReplaceDependenciesValid(d){t.Fatal("partial or unready dependency accepted")}}
	d:=NativeAdminSiteDependencies{CharReplace:store,CharReplaceApplication:&auth.WAPApplicationState{},CharReplaceNavigation:navigation};s:=&NativeAdminSite{dependencies:d}
	if !nativeCharReplaceDependenciesValid(d)||s.nativeCharReplaceBound(){t.Fatal("unregistered function advertised")};s.registeredPaths=[]string{"/admin/charreplace/list.html"};if !s.nativeCharReplaceBound(){t.Fatal("registered function hidden")}
}

func TestNativeCharReplaceControllerDeleteGETIsReadPOSTConfirms(t *testing.T){
	for _,method:=range []string{http.MethodGet,http.MethodPost}{t.Run(method,func(t *testing.T){
		sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,true)
		form:=url.Values{"action":{"godel"},"csrf":{"replace-token"},"id":{"1"},"revision":{f.record.Revision}};query:="?action=go&id=1";if method==http.MethodPost{query=""}else{form=nil}
		response,err:=runNativeCharReplaceController(nativeCharReplaceControllerRequest("del",method,query,form),sessions,f,factory,application)
		trace:=[]string{"factory","read"};if method==http.MethodPost{trace=append(trace,"delete")}
		if err!=nil||response.Status!=http.StatusOK||!reflect.DeepEqual(f.trace,trace){t.Fatal(response.Status,err,f.trace)}
	})}
}

func TestNativeCharReplaceRegistrarAllNativePathsAndDuplicatePreflight(t *testing.T){
	sessions,_,f,factory,application:=newNativeCharReplaceControllerFixture(t,true)
	navigation:=NativeCharReplaceNavigation(func(repository.NativeCharReplacePage)([]render.NativeCharReplaceLink,[]render.NativeCharReplaceLink,error){return nil,nil,nil})
	s:=&NativeAdminSite{dependencies:NativeAdminSiteDependencies{Sessions:sessions,CharReplace:f,CharReplaceApplication:application,CharReplaceNavigation:navigation},factory:factory}
	router:=gin.New();if err:=s.RegisterNativeRoutes(router);err!=nil{t.Fatal(err)}
	paths:=map[string]bool{};for _,route:=range router.Routes(){paths[route.Path]=true;if strings.Contains(route.Path,".aspx"){t.Fatal("ASPX alias registered",route.Path)}}
	for _,kind:=range []string{"list","add","mod","del"}{if !paths["/admin/charreplace/"+kind+".html"]{t.Fatal("native CRUD route absent",kind)}}
	before:=len(router.Routes());if err:=s.RegisterNativeRoutes(router);err==nil||len(router.Routes())!=before{t.Fatal("duplicate registrar partially mutated router",err)}
}
