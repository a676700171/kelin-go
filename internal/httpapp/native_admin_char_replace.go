package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type NativeAdminCharReplaceStore interface {
	Ready() bool
	BatchLimit() int
	Read(context.Context,int64,int64)(repository.NativeCharReplaceRecord,error)
	List(context.Context,int64,int64,legacy.Text)(repository.NativeCharReplacePage,error)
	Add(context.Context,int64,int64,legacy.Text,legacy.Text)(repository.NativeCharReplaceMutation,error)
	Modify(context.Context,int64,int64,string,legacy.Text,legacy.Text)(repository.NativeCharReplaceMutation,error)
	Delete(context.Context,int64,int64,string)(repository.NativeCharReplaceMutation,error)
}

type NativeCharReplaceNavigation func(repository.NativeCharReplacePage)([]render.NativeCharReplaceLink,[]render.NativeCharReplaceLink,error)

func nativeCharReplaceDependenciesValid(d NativeAdminSiteDependencies)bool{
	present:=d.CharReplace!=nil||d.CharReplaceApplication!=nil||d.CharReplaceNavigation!=nil
	return !present||!nativeMemberLoginMissing(d.CharReplace)&&d.CharReplaceApplication!=nil&&d.CharReplaceNavigation!=nil&&d.CharReplace.Ready()&&d.CharReplace.BatchLimit()>0
}

func (s *NativeAdminSite) nativeCharReplaceBound()bool{
	return s!=nil&&nativeCharReplaceDependenciesValid(s.dependencies)&&!nativeMemberLoginMissing(s.dependencies.CharReplace)&&slices.Contains(s.registeredPaths,"/admin/charreplace/list.html")
}

type NativeCharReplaceRulesReader interface{
	ReplacementRules(context.Context,int64)([]*auth.WAPAdShowModel,error)
}

// Optional direct consumer adapter. Call sites remain a separate parent-owned
// binding task; this adapter reuses the original pure-Go engine and Application.
func RenderNativeCharReplaceContent(ctx context.Context,reader NativeCharReplaceRulesReader,application *auth.WAPApplicationState,siteID int64,content legacy.Text)(legacy.Text,error){
	if nativeMemberLoginMissing(reader)||application==nil||siteID<=0{return nil,repository.ErrNativeCharReplaceDependencies}
	wanted:=" systype='charReplace' and  siteid="+strconv.FormatInt(siteID,10)
	return auth.RenderWAPLayoutCharReplace(legacy.TextFromString(strconv.FormatInt(siteID,10)),content,auth.WAPLayoutCharReplaceSteps{
		GetApplication:func(key legacy.Text)(any,error){value,_,err:=application.Get(key);return value,err},
		SetApplication:func(key legacy.Text,list []*auth.WAPAdShowModel)error{return application.Set(key,list)},
		NewAdBLL:func()(auth.WAPLayoutCharReplaceListReader,error){return func(where legacy.Text)([]*auth.WAPAdShowModel,error){
			if where.String()!=wanted{return nil,repository.ErrNativeCharReplaceStorage};return reader.ReplacementRules(ctx,siteID)
		},nil},
	})
}

func nativeCharReplaceFormValues(values legacy.Values,name string) []legacy.Text {
	var result []legacy.Text
	for _,parameter:=range values{if parameter.Name!=nil&&strings.EqualFold(parameter.Name.String(),name){result=append(result,slices.Clone(parameter.Value))}}
	return result
}

// Only the bulk add endpoint accepts repeated oldchar/newchar. It does not relax
// the normal admin opener or permit duplicate action, identity, CSRF or revision.
func openNativeAdminCharReplacePage(sessions *ASPNETSessionStore,r *http.Request)(*adminPageContext,error){
	if sessions==nil||r==nil||r.URL==nil||(r.Method!=http.MethodGet&&r.Method!=http.MethodPost){return nil,errNativeAdminRequest}
	var body []byte
	if r.Method==http.MethodPost&&r.Body!=nil{
		var err error;body,err=io.ReadAll(io.LimitReader(r.Body,maxLegacyFormSize+1));if err!=nil||len(body)>maxLegacyFormSize{return nil,errNativeAdminRequest}
	}
	for index,input:=range []string{r.URL.RawQuery,string(body)}{
		values,err:=url.ParseQuery(input);if err!=nil{return nil,errNativeAdminRequest}
		keys:=make(map[string]bool,len(values))
		for key,items:=range values{
			folded:=strings.ToLower(key);bulk:=index==1&&r.URL.Path=="/admin/charreplace/add.html"&&(folded=="oldchar"||folded=="newchar")
			if !utf8.ValidString(key)||keys[folded]||len(items)==0||!bulk&&len(items)!=1{return nil,errNativeAdminRequest};keys[folded]=true
			for _,value:=range items{if !utf8.ValidString(value)||strings.ContainsRune(value,'\x00'){return nil,errNativeAdminRequest}}
		}
	}
	values,err:=legacy.ParseRequestValues(r.URL.RawQuery,body,"utf-8");if err!=nil{return nil,err}
	var cookieValue *string;count:=0
	for _,cookie:=range r.Cookies(){if cookie.Name==ASPNETSessionCookieName{count++;value:=cookie.Value;cookieValue=&value}}
	if count>1{return nil,errNativeAdminRequest}
	session,emit,err:=sessions.Open(cookieValue);if err!=nil{return nil,err}
	return &adminPageContext{values:values,session:session,emitSessionCookie:emit},nil
}

func (s *NativeAdminSite) charReplace(ctx context.Context,r *http.Request)(Response,error){
	return serveNativeAdminCharReplace(ctx,r,s.dependencies.CharReplace,s.factory,
		func(r *http.Request)(*adminPageContext,error){return openNativeAdminCharReplacePage(s.dependencies.Sessions,r)},
		s.dependencies.CharReplaceApplication,s.dependencies.CharReplaceNavigation)
}

func nativeCharReplaceKind(path string) string {
	switch path{case "/admin/charreplace/list.html":return "list";case "/admin/charreplace/add.html":return "add";case "/admin/charreplace/mod.html":return "mod";case "/admin/charreplace/del.html":return "del"};return ""
}

func nativeCharReplaceRecordValid(record repository.NativeCharReplaceRecord,siteID,id int64)bool{
	if record.Rule.SiteID!=siteID||record.Rule.ID!=id||id<=0||!nativeDefaultsControllerRevision(record.Revision){return false}
	for _,value:=range []legacy.Text{record.Rule.Old,record.Rule.New,record.Rule.ThreeTop,record.Rule.ThreeDown}{if !auth.NativeCharReplaceTextValid(value)||strings.ContainsRune(value.String(),'\x00'){return false}}
	return true
}

func nativeCharReplaceFailureStatus(err error) int {
	if errors.Is(err,repository.ErrNativeCharReplaceUnconfirmed){return http.StatusInternalServerError}
	if errors.Is(err,repository.ErrNativeCharReplaceConflict){return http.StatusConflict}
	if errors.Is(err,auth.ErrNativeCharReplaceRequired)||errors.Is(err,auth.ErrNativeCharReplaceInput){return http.StatusBadRequest}
	return http.StatusServiceUnavailable
}

func serveNativeAdminCharReplace(ctx context.Context,r *http.Request,store NativeAdminCharReplaceStore,factory nativeAdminOperationFactory,
	openPage func(*http.Request)(*adminPageContext,error),application *auth.WAPApplicationState,navigation NativeCharReplaceNavigation)(Response,error){
	if response,ok:=nativeAdminReadMethod(r);!ok{return response,nil}
	if openPage==nil||r.URL==nil{return Response{},auth.ErrNativeAdminOperationDependencies}
	kind:=nativeCharReplaceKind(r.URL.Path);if kind==""{return Response{Status:http.StatusNotFound},nil}
	page,err:=openPage(r);if err!=nil{return Response{Status:http.StatusBadRequest},nil};defer page.session.LockRequest()()
	siteID,userID,proof:=nativeAdminLoginIdentity(page.session);if !proof{return page.redirect("/admin/login.html"),nil}
	view:=render.AdminNativeCharReplacePage{Kind:kind,SiteID:strconv.FormatInt(siteID,10),ContextPage:1,Num:1}
	var cookies []string
	respond:=func(status int)Response{response:=page.htmlResponse(render.NativeAdminCharReplace(view));response.Status=status;response.Header.Set("Cache-Control","no-store");for _,cookie:=range cookies{response.Header.Add("Set-Cookie",cookie)};return response}
	fail:=func(status int,message string)(Response,error){view.Error=message;return respond(status),nil}
	for _,key:=range []string{"needpassword","csrf","CommandType"}{if page.values.Query.Get(key)!=nil{return fail(http.StatusBadRequest,"Sensitive fields must come from this form; no write attempted.")}}
	if r.Method==http.MethodPost&&page.values.Query.Get("action")!=nil{return fail(http.StatusBadRequest,"Action must come from this form; no write attempted.")}
	token,err:=nativeAdminReadCSRF(page,"NativeAdminCharReplace:CSRF:"+kind);if err!=nil{return Response{},err};view.Token=token
	action:=page.values.RawValue("action").String()
	if r.Method==http.MethodGet{
		if action!=""&&!(kind=="list"&&action=="class")&&!(kind!="list"&&action=="go"){return fail(http.StatusBadRequest,"Unsupported read action; no write attempted.")}
	}else{
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()),[]byte(token))!=1{return fail(http.StatusForbidden,"Form expired; no authorization or write attempted.")}
		writeAction:="gomod";if kind=="del"{writeAction="godel"}
		if action!="authorize"&&(kind=="list"||action!=writeAction){return fail(http.StatusBadRequest,"Unsupported form action; no write attempted.")}
		if action=="authorize"&&page.values.Form.Get("needpassword")==nil{return fail(http.StatusBadRequest,"Password form incomplete; no write attempted.")}
		if action!="authorize"&&(kind=="mod"||kind=="del")&&!nativeDefaultsControllerRevision(page.values.Form.Get("revision").String()){return fail(http.StatusBadRequest,"Revision is missing; no write attempted.")}
	}
	if nativeMemberLoginMissing(store)||factory==nil||application==nil||navigation==nil||!store.Ready()||store.BatchLimit()<=0{return fail(http.StatusServiceUnavailable,"Replacement dependencies or verified schema unavailable; no write attempted.")}
	services,err:=factory(ctx,siteID,userID,r)
	if err!=nil||services.SiteInfoRequestValue==nil||nativeMemberLoginMissing(services.Authorization){return fail(http.StatusServiceUnavailable,"Latest native authorization dependencies unavailable; no write attempted.")}
	if services.Identity==nil{return page.redirect("/admin/login.html"),nil}
	level,_:=page.session.GetString("Cache:ManagerLvl")
	if services.Identity.SiteID!=siteID||services.Identity.UserID!=userID||services.Identity.ManagerLevel.String()!=level{nativeAdminClearLoginProof(page.session);return page.redirect("/admin/login.html"),nil}
	if (level!="00"&&level!="01")||services.Identity.LockUser==1||services.Identity.ScopeDenied{return fail(http.StatusForbidden,"No verified current direct owner permission; no write attempted.")}
	filteredAction,err:=services.SiteInfoRequestValue(page.values,"action");if err!=nil||filteredAction==nil||filteredAction.String()!=action{return fail(http.StatusBadRequest,"Action changed under latest input rules; no write attempted.")}
	password:=legacy.Text{}
	if action=="authorize"{password,err=services.SiteInfoRequestValue(page.values,"needpassword");if err!=nil||password==nil{return fail(http.StatusBadRequest,"Password input unavailable; no write attempted.")}}
	authorized,err:=services.Authorization.Authorize(ctx,services.Identity,legacyIP(r),password);if err!=nil{return fail(http.StatusServiceUnavailable,"Authorization not confirmed; no write attempted.")};cookies=slices.Clone(authorized.SetCookies)
	switch authorized.Outcome{
	case auth.NativeAdminOperationLoginRequired:return page.redirect("/admin/login.html"),nil
	case auth.NativeAdminOperationForbidden:return fail(http.StatusForbidden,"No current owner permission; no write attempted.")
	case auth.NativeAdminOperationPasswordRequired,auth.NativeAdminOperationPasswordRejected:
		passwordView:=render.AdminNativeOperationPasswordPage{AvailableOnly:true,Title:"\u66ff\u6362\u5b57\u7b26\u7ba1\u7406",SiteID:view.SiteID,Action:r.URL.Path,Token:token}
		if authorized.Outcome==auth.NativeAdminOperationPasswordRejected{passwordView.Error="\u7ba1\u7406\u5bc6\u7801\u9519\u8bef\uff1b\u672a\u4fdd\u5b58\u3002"}
		response:=page.htmlResponse(render.NativeAdminOperationPassword(passwordView));response.Header.Set("Cache-Control","no-store");for _,cookie:=range cookies{response.Header.Add("Set-Cookie",cookie)};if authorized.Outcome==auth.NativeAdminOperationPasswordRejected{response.Status=http.StatusForbidden};return response,nil
	case auth.NativeAdminOperationGranted:if authorized.SiteID!=siteID||authorized.UserID!=userID{return fail(http.StatusForbidden,"Authorization identity inconsistent; no write attempted.")}
	default:return fail(http.StatusServiceUnavailable,"Authorization outcome unavailable; no write attempted.")
	}
	readNumber:=func(name string,fallback int64,int32Domain bool)(int64,error){value,readErr:=services.SiteInfoRequestValue(page.values,name);if readErr!=nil||value==nil{return 0,auth.ErrNativeCharReplaceInput};return repository.NativeCharReplaceParseNumber(value,fallback,int32Domain)}
	view.ContextPage,err=readNumber("page",1,false);if err!=nil{return fail(http.StatusBadRequest,"Invalid page value; no write attempted.")}
	if kind=="list"{
		if err:=repository.NativeCharReplaceInvalidate(application,siteID);err!=nil{return fail(http.StatusServiceUnavailable,"Shared replacement cache could not be cleared.")}
		key,err:=services.SiteInfoRequestValue(page.values,"key");if err!=nil||key==nil{return fail(http.StatusBadRequest,"Search input unavailable.")}
		if _,err=readNumber("getTotal",0,false);err!=nil{return fail(http.StatusBadRequest,"Invalid count value.")}
		view.List,err=store.List(ctx,siteID,view.ContextPage,key);if err!=nil{return fail(nativeCharReplaceFailureStatus(err),"Replacement list or original search/paging dependency unavailable.")}
		if view.List.Size!=30||len(view.List.Rows)>30{return fail(http.StatusServiceUnavailable,"Replacement list shape inconsistent.")}
		for _,record:=range view.List.Rows{if !nativeCharReplaceRecordValid(record,siteID,record.Rule.ID){return fail(http.StatusServiceUnavailable,"Replacement list scope inconsistent.")}}
		view.Top,view.Bottom,err=navigation(view.List);if err!=nil||!render.NativeCharReplaceNavigationValid(view.Top)||!render.NativeCharReplaceNavigationValid(view.Bottom){return fail(http.StatusServiceUnavailable,"Original paging links unavailable.")}
		view.Loaded=true;return respond(http.StatusOK),nil
	}
	if kind=="add"{
		num,err:=readNumber("num",1,true);if err!=nil{return fail(http.StatusBadRequest,"Invalid form count; no write attempted.")};view.Num=int32(num)
		if num>int64(store.BatchLimit()){return fail(http.StatusRequestEntityTooLarge,"Configured form resource limit exceeded; no rows were added.")}
		for i:=int64(1);i<=num;i++{view.BatchRows=append(view.BatchRows,int(i))};view.Loaded=true
		if r.Method!=http.MethodPost||action=="authorize"{return respond(http.StatusOK),nil}
		oldValues,newValues:=nativeCharReplaceFormValues(page.values.Form,"oldchar"),nativeCharReplaceFormValues(page.values.Form,"newchar")
		if len(oldValues)==0||len(oldValues)!=len(newValues)||len(oldValues)>store.BatchLimit(){view.Loaded=false;return fail(http.StatusBadRequest,"Bulk pair arrays incomplete or above the configured resource limit; no rows were added.")}
		for i,old:=range oldValues{
			entry:=render.NativeCharReplaceBulkResult{Index:i+1}
			_,planErr:=auth.NativeCharReplaceAddModel(siteID,userID,old,newValues[i])
			if errors.Is(planErr,auth.ErrNativeCharReplaceRequired){entry.Required=true;view.Results=append(view.Results,entry);continue}
			if planErr!=nil{view.Loaded=false;return fail(http.StatusBadRequest,"Bulk raw input invalid; earlier confirmed additions are not rolled back.")}
			result,writeErr:=store.Add(ctx,siteID,userID,old,newValues[i])
			if writeErr!=nil||!result.WriteAttempted||!result.Confirmed||result.Record==nil{view.Loaded=false;status:=nativeCharReplaceFailureStatus(writeErr);if result.WriteAttempted{status=http.StatusInternalServerError};return fail(status,"Bulk addition stopped; earlier confirmed rows may exist. Do not automatically resubmit.")}
			expected,_:=auth.NativeCharReplaceAddModel(siteID,userID,old,newValues[i]);expected.ID=result.Record.Rule.ID
			if !nativeCharReplaceRecordValid(*result.Record,siteID,expected.ID)||!auth.NativeCharReplaceRuleEqual(expected,result.Record.Rule){view.Loaded=false;return fail(http.StatusInternalServerError,"Bulk readback inconsistent; do not resubmit.")}
			entry.Saved=true;view.Results=append(view.Results,entry)
		}
		if err:=repository.NativeCharReplaceInvalidate(application,siteID);err!=nil{return fail(http.StatusServiceUnavailable,"Rows were processed, but shared cache invalidation failed; do not repeat additions.")}
		return respond(http.StatusOK),nil
	}
	id,err:=readNumber("id",0,false);if err!=nil||id<=0{return fail(http.StatusBadRequest,"Invalid rule id; no write attempted.")}
	view.Record,err=store.Read(ctx,siteID,id);if err!=nil||!nativeCharReplaceRecordValid(view.Record,siteID,id){return fail(http.StatusServiceUnavailable,"Rule missing or owner scope unavailable; no write attempted.")};view.Loaded=true
	if r.Method!=http.MethodPost||action=="authorize"{return respond(http.StatusOK),nil}
	if view.Record.Revision!=page.values.Form.Get("revision").String(){return fail(http.StatusConflict,"Rule revision changed; no write attempted.")}
	var result repository.NativeCharReplaceMutation
	if kind=="mod"{
		old,replacement:=page.values.Form.Get("oldchar"),page.values.Form.Get("newchar")
		expected,planErr:=auth.NativeCharReplaceModifyModel(view.Record.Rule,old,replacement)
		if errors.Is(planErr,auth.ErrNativeCharReplaceRequired){view.Required=true;return respond(http.StatusBadRequest),nil}
		if planErr!=nil{return fail(http.StatusBadRequest,"Raw rule form incomplete; no write attempted.")}
		result,err=store.Modify(ctx,siteID,id,view.Record.Revision,old,replacement)
		if err==nil&&result.Confirmed&&result.Record!=nil&&(!nativeCharReplaceRecordValid(*result.Record,siteID,id)||!auth.NativeCharReplaceRuleEqual(expected,result.Record.Rule)){err=repository.ErrNativeCharReplaceUnconfirmed}
	}else{result,err=store.Delete(ctx,siteID,id,view.Record.Revision)}
	if err!=nil||!result.WriteAttempted||!result.Confirmed||(kind=="mod"&&result.Record==nil)||(kind=="del"&&result.Record!=nil){
		status:=nativeCharReplaceFailureStatus(err);if result.WriteAttempted&&!result.Confirmed{status=http.StatusInternalServerError;view.Loaded=false}
		return fail(status,"Write outcome not confirmed or revision changed; read actual state before any retry.")
	}
	if kind=="mod"{view.Record,view.Saved=*result.Record,true}else{view.Deleted=true}
	if err:=repository.NativeCharReplaceInvalidate(application,siteID);err!=nil{return fail(http.StatusServiceUnavailable,"Database change confirmed, but shared cache invalidation failed; do not repeat the write.")}
	return respond(http.StatusOK),nil
}
