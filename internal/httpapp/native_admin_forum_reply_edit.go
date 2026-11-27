package httpapp

import (
 "context"
 "crypto/subtle"
 "errors"
 "net/http"
 "net/url"
 "strconv"
 "strings"

 "github.com/gin-gonic/gin"
 "kelin-go/internal/legacy"
 "kelin-go/internal/repository"
)

const nativeAdminForumReplyEditRoute = "/bbs/admin_modifyUser.html"
const nativeAdminForumReplyEditCSRF = "NativeAdminForumReplyEdit:CSRF"
const nativeAdminForumReplyEditProof = "NativeAdminForumReplyEdit:Proof"

type NativeAdminForumReplyEditStore interface {
 Read(context.Context, repository.NativeAdminForumReplyEditScope) (*repository.NativeAdminForumReplyEditSnapshot, error)
 Save(context.Context, repository.NativeAdminForumReplyEditScope, *repository.NativeAdminForumReplyEditSnapshot, string, func(context.Context) error) (repository.NativeAdminForumReplyEditSaveResult, error)
}

type NativeAdminForumReplyEditPresentation struct {
 SiteID, ActorID int64
 BookID, ClassID, Content, Token, ReturnURL, LoadTime string
 Found bool
 Message, ScopeWarning string
 Saved bool
}

type NativeAdminForumReplyEditPresenter func(NativeAdminForumReplyEditPresentation) (string, error)

type NativeAdminForumReplyEditService struct {
 reads *NativeAdminReads
 store NativeAdminForumReplyEditStore
 present NativeAdminForumReplyEditPresenter
 registered bool
}

func NewNativeAdminForumReplyEditService(reads *NativeAdminReads, store NativeAdminForumReplyEditStore, present NativeAdminForumReplyEditPresenter) (*NativeAdminForumReplyEditService, error) {
 if reads == nil || nativeMemberLoginMissing(store) || present == nil { return nil, repository.ErrNativeAdminForumReplyEdit }
 if _, err := NewNativeAdminReads(reads.dependencies); err != nil { return nil, err }
 if direct, ok := store.(*repository.NativeAdminForumReplyEditRepository); ok {
  var pool repository.NativeAdminDirectPool
  switch accounts := reads.dependencies.Accounts.(type) {
  case repository.NativeAdminDirectAccountsRepository: pool = accounts.Pool
  case *repository.NativeAdminDirectAccountsRepository: if accounts == nil { return nil, repository.ErrNativeAdminForumReplyEdit }; pool = accounts.Pool
  default: return nil, repository.ErrNativeAdminForumReplyEdit
  }
  if !direct.UsesNativeAdminDirectPool(pool) { return nil, repository.ErrNativeAdminForumReplyEdit }
 }
 return &NativeAdminForumReplyEditService{reads: reads, store: store, present: present}, nil
}

func (s *NativeAdminForumReplyEditService) RegisterNativeRoutes(router *gin.Engine) error {
 if s == nil || router == nil || s.reads == nil || nativeMemberLoginMissing(s.store) || s.present == nil || s.registered { return repository.ErrNativeAdminForumReplyEdit }
 for _, route := range router.Routes() { if route.Path == nativeAdminForumReplyEditRoute { return repository.ErrNativeAdminForumReplyEdit } }
 handler := nativeAdminResponseHandler(s.Handle)
 router.GET(nativeAdminForumReplyEditRoute, handler)
 router.POST(nativeAdminForumReplyEditRoute, handler)
 s.registered = true
 return nil
}

type nativeAdminForumReplyEditIdentity struct {
 site, actor, actorSite, owner int64
 role, proof, password string
}

func (s *NativeAdminForumReplyEditService) identity(ctx context.Context, page *adminPageContext) (out nativeAdminForumReplyEditIdentity, ok bool, err error) {
 actor, owner, site, ok, err := s.reads.fresh(ctx, page)
 if err != nil || !ok { return out, false, err }
 if actor.ManagerLevel != "00" && actor.ManagerLevel != "01" && actor.ManagerLevel != "03" && actor.ManagerLevel != "04" { return out, false, nil }
 proof, _ := page.session.GetString(nativeAdminLoginProofKey)
 if proof == "" { return out, false, nil }
 return nativeAdminForumReplyEditIdentity{site, actor.UserID, actor.SiteID, owner.UserID, actor.ManagerLevel, proof, actor.Password}, true, nil
}

func nativeAdminForumReplyEditInputs(values legacy.RequestValues, method string) (book, class, action string, id int64, err error) {
 for _, field := range values.Query { if !strings.EqualFold(field.Name.String(), "bookid") && !strings.EqualFold(field.Name.String(), "classid") { return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit } }
 book, class = values.Query.Get("bookid").String(), values.Query.Get("classid").String()
 if book != "" { id, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(book)); if err != nil { return "", "", "", 0, err } }
 if class != "" { if _, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(class)); err != nil { return "", "", "", 0, err } }
 if method == http.MethodGet { if len(values.Form) != 0 { return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit }; return book, class, "", id, nil }
 if method != http.MethodPost { return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit }
 for _, field := range values.Form {
  switch strings.ToLower(field.Name.String()) {
  case "action", "csrf", "freetextbox1":
  case "bookid": if field.Value.String() != book { return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit }
  case "classid": if field.Value.String() != class { return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit }
  default: return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit
  }
 }
 action = values.Form.Get("action").String()
 if action != "save" && action != "return" || action == "save" && values.Form.Get("FreeTextBox1") == nil { return "", "", "", 0, repository.ErrNativeAdminForumReplyEdit }
 return book, class, action, id, nil
}

func nativeAdminForumReplyEditResultValid(result repository.NativeAdminForumReplyEditSaveResult, before *repository.NativeAdminForumReplyEditSnapshot, scope repository.NativeAdminForumReplyEditScope) bool {
 if !result.Attempted || !result.Confirmed || result.Matched != 1 || before == nil || result.Before == nil || result.After == nil || *result.Before != *before || scope.Blank { return false }
 device, _ := before.Column("devid")
 return result.ScopeWarning == (scope.Role != "00" && device.String != strconv.FormatInt(scope.SiteID, 10))
}

func (s *NativeAdminForumReplyEditService) Handle(ctx context.Context, request *http.Request) (Response, error) {
 if s == nil || ctx == nil || request == nil || request.URL == nil || request.URL.Path != nativeAdminForumReplyEditRoute || s.reads == nil || nativeMemberLoginMissing(s.store) || s.present == nil { return Response{}, repository.ErrNativeAdminForumReplyEdit }
 if err := ctx.Err(); err != nil { return Response{}, err }
 if response, ok := nativeAdminReadMethod(request); !ok { return response, nil }
 page, err := openNativeAdminPage(s.reads.dependencies.Sessions, request)
 if err != nil { return Response{}, err }
 defer page.session.LockRequest()()
 start := s.reads.dependencies.Now()
 identity, ok, err := s.identity(ctx, page)
 if err != nil { return Response{}, err }
 if !ok { return page.redirect("/admin/login.html"), nil }
 book, class, action, id, err := nativeAdminForumReplyEditInputs(page.values, request.Method)
 if err != nil { return nativeAdminReadPending(page, http.StatusBadRequest, "\u56de\u590d\u7f16\u8f91\u53c2\u6570\u65e0\u6548\u3002"), nil }
 // GetRequestValue applies the same latest ToHtm to both selected query values.
 // The query-owned IDs persist explicitly across native postback; no CLR page
 // field/ViewState lifecycle is reintroduced to carry them.
 filteredBook, err := nativeAdminForumReplyEditToHTML(legacy.TextFromString(book), s.reads.dependencies.Settings.GetAppString)
 if err != nil { return Response{}, err }
 filteredClass, err := nativeAdminForumReplyEditToHTML(legacy.TextFromString(class), s.reads.dependencies.Settings.GetAppString)
 if err != nil { return Response{}, err }
 book, class = filteredBook.String(), filteredClass.String()
 if book != "" { id, err = legacy.ParseCLRInt64ZhCN(filteredBook); if err != nil { return nativeAdminReadPending(page, http.StatusBadRequest, "\u56de\u590d\u884c\u6807\u8bc6\u65e0\u6548\u3002"), nil } } else { id = 0 }
 scope := repository.NativeAdminForumReplyEditScope{SiteID: identity.site, ActorID: identity.actor, ActorSiteID: identity.actorSite, OwnerID: identity.owner, ReplyID: id, Role: identity.role, Blank: book == ""}
 view := NativeAdminForumReplyEditPresentation{SiteID: identity.site, ActorID: identity.actor, BookID: book, ClassID: class, ReturnURL: "/bbs/guestlist.html?classid="+url.QueryEscape(class)}
 proof, _ := page.session.GetString(nativeAdminForumReplyEditProof)
 if proof != identity.proof { if !page.session.SetString(nativeAdminForumReplyEditCSRF, "") || !page.session.SetString(nativeAdminForumReplyEditProof, identity.proof) { return Response{}, repository.ErrNativeAdminForumReplyEdit } }
 view.Token, err = nativeAdminReadCSRF(page, nativeAdminForumReplyEditCSRF)
 if err != nil { return Response{}, err }
 revalidate := func(ctx context.Context) error {
  fresh, ok, err := s.identity(ctx, page)
  if err != nil { return err }
  if !ok || fresh != identity { nativeAdminClearLoginProof(page.session); return repository.ErrNativeAdminForumReplyEditConflict }
  return nil
 }
 respond := func(status int) (Response, error) {
  if err := revalidate(ctx); err != nil { return Response{}, err }
  elapsed, err := nativeAdminGlobalForumLoadTime(start, s.reads.dependencies.Now())
  if err != nil { return Response{}, err }
  view.LoadTime = elapsed
  body, err := s.present(view)
  if err != nil { return Response{}, err }
  response := page.htmlResponse(body)
  response.Status = status
  response.Header.Set("Cache-Control", "no-store")
  return response, nil
 }
 if request.Method == http.MethodPost {
  view.Content = page.values.Form.Get("FreeTextBox1").String()
  if subtle.ConstantTimeCompare([]byte(view.Token), []byte(page.values.Form.Get("csrf").String())) != 1 { view.Message = "\u8868\u5355\u5df2\u5931\u6548\u3002"; return respond(http.StatusForbidden) }
  if !page.session.SetString(nativeAdminForumReplyEditCSRF, "") { return Response{}, repository.ErrNativeAdminForumReplyEdit }
  view.Token, err = nativeAdminReadCSRF(page, nativeAdminForumReplyEditCSRF)
  if err != nil { return Response{}, err }
  if action == "return" { if err := revalidate(ctx); err != nil { return Response{}, err }; return page.redirect(view.ReturnURL), nil }
 }
 before, err := s.store.Read(ctx, scope)
 if err != nil { return Response{}, err }
 if before != nil {
  owned := *before
  before = &owned
  field, _ := before.Column("id")
  if !field.Valid || field.String != strconv.FormatInt(id, 10) || scope.Blank { return Response{}, repository.ErrNativeAdminForumReplyEdit }
  view.Found = true
  if request.Method == http.MethodGet { field, _ = before.Column("content"); view.Content = field.String }
 }
 if err := revalidate(ctx); err != nil { return Response{}, err }
 if request.Method == http.MethodGet { return respond(http.StatusOK) }
 if before == nil && !scope.Blank { view.Message = "\u83b7\u53d6\u4e0d\u5230\u884c\u6807\u8bc6\u4e3a"+book+"\u7684\u6570\u636e!"; return respond(http.StatusNotFound) }
 if before != nil { device, _ := before.Column("devid"); if scope.Role != "00" && device.String != strconv.FormatInt(scope.SiteID, 10) { view.ScopeWarning = "\u4f60\u6ca1\u6709\u6743\u9650\uff01" } }
 content, err := nativeAdminForumReplyEditToHTML(page.values.Form.Get("FreeTextBox1"), s.reads.dependencies.Settings.GetAppString)
 if err != nil { return Response{}, err }
 result, saveErr := s.store.Save(ctx, scope, before, content.String(), revalidate)
 if saveErr != nil {
  status := http.StatusServiceUnavailable
  var dateError interface { CLRType() string }
  if errors.As(saveErr, &dateError) && dateError.CLRType() == "System.Data.SqlTypes.SqlTypeException" { status = http.StatusBadRequest }
  if errors.Is(saveErr, repository.ErrNativeAdminForumReplyEditConflict) { status = http.StatusConflict }
  view.Message = "\u4fdd\u5b58\u5931\u8d25\uff0c\u672a\u786e\u8ba4\u5199\u5165\u6210\u529f\uff0c\u8bf7\u91cd\u65b0\u8bfb\u53d6\u3002"
  if status == http.StatusBadRequest { view.Message = "\u56de\u590d\u65e5\u671f\u8d85\u51fa\u539f SqlDateTime \u8303\u56f4\uff0c\u672a\u5199\u5165\u3002" }
  return respond(status)
 }
 if !nativeAdminForumReplyEditResultValid(result, before, scope) { return Response{}, repository.ErrNativeAdminForumReplyEdit }
 view.Saved, view.Message = true, "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01"
 return respond(http.StatusOK)
}

var _ NativeRouteRegistrar = (*NativeAdminForumReplyEditService)(nil)
var _ NativeAdminForumReplyEditStore = (*repository.NativeAdminForumReplyEditRepository)(nil)
