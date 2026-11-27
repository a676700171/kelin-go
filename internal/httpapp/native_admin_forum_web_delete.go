package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Concrete repository ownership prevents a fabricated writer or a display
// callback from claiming the command pool's deletion capability.
type NativeAdminForumWebDeleteAdapter struct {
	repository *repository.NativeAdminForumWebDeleteRepository
}

func NewNativeAdminForumWebDeleteAdapter(repo *repository.NativeAdminForumWebDeleteRepository, pool repository.NativeAdminDirectPool) (*NativeAdminForumWebDeleteAdapter, error) {
	if repo == nil || repo.NativeAdminForumWebDeletePool() != pool || pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	return &NativeAdminForumWebDeleteAdapter{repository: repo}, nil
}

func (a *NativeAdminForumWebDeleteAdapter) OpenNativeAdminForumWebDelete(ctx context.Context, request auth.NativeAdminForumWebDeleteRequest, authorizer auth.NativeAdminForumWebDeleteAuthorizer) (auth.NativeAdminForumWebDeleteLease, error) {
	if a == nil || a.repository == nil {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	return a.repository.OpenNativeAdminForumWebDelete(ctx, request, authorizer)
}

func (s *NativeAdminForumWebContentService) InstallNativeDelete(adapter *NativeAdminForumWebDeleteAdapter) error {
	if s == nil || s.registered || !s.reviewInstalled || s.deleteWriter != nil || adapter == nil || adapter.repository == nil || adapter.repository.NativeAdminForumWebDeletePool() != s.pool {
		return auth.ErrNativeAdminForumWebDelete
	}
	s.deleteWriter = adapter
	return nil
}

type nativeAdminForumWebDeleteAuthorizer struct {
	service *NativeAdminForumWebContentService
	page    *adminPageContext
	base    nativeAdminForumWebContentAdmission
	request auth.NativeAdminForumWebDeleteRequest
	method  string
}

func (a *nativeAdminForumWebDeleteAuthorizer) fresh(ctx context.Context) error {
	if a == nil || ctx == nil || a.service == nil || a.page == nil || a.method != http.MethodPost || a.request.Command != "del" || a.request.Global != a.base.global {
		return auth.ErrNativeAdminForumWebDelete
	}
	current, logged, allowed, err := a.service.admit(ctx, a.page, a.base.global)
	if err != nil || !logged || !allowed || current != a.base {
		return errors.Join(err, repository.ErrNativeAdminForumDeleteDenied)
	}
	return ctx.Err()
}

func (a *nativeAdminForumWebDeleteAuthorizer) AuthorizeNativeAdminForumWebDeleteBatch(ctx context.Context, request auth.NativeAdminForumWebDeleteRequest) (auth.NativeAdminForumWebDeleteAdmission, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumWebDeleteAdmission{}, err
	}
	if request != a.request {
		return auth.NativeAdminForumWebDeleteAdmission{}, auth.ErrNativeAdminForumWebDelete
	}
	out := auth.NativeAdminForumWebDeleteAdmission{Global: a.base.global, ScopeSiteID: a.base.site, ActorID: a.base.actor, ActorSiteID: a.base.actorSite, OwnerID: a.base.owner, Role: a.base.role, Index: -1}
	if !out.ScopeValid() {
		return auth.NativeAdminForumWebDeleteAdmission{}, auth.ErrNativeAdminForumWebDelete
	}
	return out, nil
}

func (a *nativeAdminForumWebDeleteAuthorizer) AuthorizeNativeAdminForumWebDeleteItem(ctx context.Context, index int, id int64) (auth.NativeAdminForumWebDeleteAdmission, error) {
	if a == nil {
		return auth.NativeAdminForumWebDeleteAdmission{}, auth.ErrNativeAdminForumWebDelete
	}
	out, err := a.AuthorizeNativeAdminForumWebDeleteBatch(ctx, a.request)
	if err != nil {
		return auth.NativeAdminForumWebDeleteAdmission{}, err
	}
	parts := strings.Split(a.request.Selection, ",")
	if index < 0 || index >= len(parts) || id <= 0 {
		return auth.NativeAdminForumWebDeleteAdmission{}, auth.ErrNativeAdminForumWebDelete
	}
	want, err := legacy.ParseInt64(parts[index])
	if err != nil || want != id {
		return auth.NativeAdminForumWebDeleteAdmission{}, errors.Join(err, auth.ErrNativeAdminForumWebDelete)
	}
	out.Index, out.PostID = index, id
	return out, nil
}

func (a *nativeAdminForumWebDeleteAuthorizer) RevalidateNativeAdminForumWebDelete(ctx context.Context, admission auth.NativeAdminForumWebDeleteAdmission) error {
	want, err := a.AuthorizeNativeAdminForumWebDeleteItem(ctx, admission.Index, admission.PostID)
	if err != nil || want != admission {
		return errors.Join(err, auth.ErrNativeAdminForumWebDelete)
	}
	return nil
}

type nativeAdminForumWebDeleteBinder struct {
	service *NativeAdminForumWebContentService
	request *http.Request
	page    *adminPageContext
	base    nativeAdminForumWebContentAdmission
	filter  repository.NativeAdminForumWebContentFilter
}

func (b *nativeAdminForumWebDeleteBinder) BindNativeAdminForumWebDelete(ctx context.Context) (auth.NativeAdminForumWebDeleteRefresh, error) {
	if b == nil || ctx == nil || b.service == nil || b.request == nil || b.page == nil {
		return auth.NativeAdminForumWebDeleteRefresh{}, auth.ErrNativeAdminForumWebDelete
	}
	filter := repository.CloneNativeAdminForumWebContentFilter(b.filter)
	filter.SearchEvent = false
	page, err := b.service.list(ctx, b.request, b.page, b.base, filter)
	if err != nil {
		return auth.NativeAdminForumWebDeleteRefresh{}, err
	}
	return auth.NativeAdminForumWebDeleteRefresh{Global: b.base.global, Total: page.List.Total, Page: page.List.Page, PageSize: page.List.PageSize, Pages: page.List.Pages, ReturnedRows: len(page.Rows)}, nil
}

func (s *NativeAdminForumWebContentService) deleteResponse(ctx context.Context, request *http.Request, page *adminPageContext, base nativeAdminForumWebContentAdmission, filter repository.NativeAdminForumWebContentFilter, controls NativeAdminForumWebContentControls, cookies Response) (Response, error) {
	if s == nil || s.deleteWriter == nil || request == nil || request.Method != http.MethodPost {
		return Response{}, auth.ErrNativeAdminForumWebDelete
	}
	if _, err := nativeAdminForumWebContentReturnURL(base.global, controls); err != nil {
		return Response{}, err
	}
	klIn, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	selection, err := legacy.NativeAdminForumRepliesToHtm(page.values.Form.Get("hidHangBiaoShis"), klIn.String())
	if err != nil {
		return Response{}, err
	}
	input := auth.NativeAdminForumWebDeleteRequest{Command: "del", Selection: selection.String(), Global: base.global}
	authorizer := &nativeAdminForumWebDeleteAuthorizer{service: s, page: page, base: base, request: input, method: request.Method}
	// Del uses CheckManagerLvl("04"), not the review-only role01/IsCheckSite gate.
	if err := authorizer.fresh(ctx); err != nil {
		return Response{}, err
	}
	binder := &nativeAdminForumWebDeleteBinder{service: s, request: request, page: page, base: base, filter: filter}
	service, err := auth.NewNativeAdminForumWebDelete(s.deleteWriter, binder, authorizer)
	if err != nil {
		return Response{}, err
	}
	result, applyErr := service.Apply(ctx, input)
	return nativeAdminForumWebDeleteRedirect(request, page, base, cookies, input, result, applyErr, controls)
}

func nativeAdminForumWebDeleteRedirect(request *http.Request, page *adminPageContext, base nativeAdminForumWebContentAdmission, cookies Response, input auth.NativeAdminForumWebDeleteRequest, result auth.NativeAdminForumWebDeleteResult, applyErr error, controls NativeAdminForumWebContentControls) (Response, error) {
	if request == nil || request.URL == nil || request.Method != http.MethodPost || page == nil || input.Global != base.global {
		return Response{}, auth.ErrNativeAdminForumWebDelete
	}
	returnURL, err := nativeAdminForumWebContentReturnURL(base.global, controls)
	if err != nil {
		return Response{}, err
	}
	// Both original DelRecords producers return empty text on success, even
	// for empty selection. Preserve catch text rather than inventing saved UI.
	message := ""
	if applyErr != nil {
		message = applyErr.Error()
	} else if !result.Complete {
		message = auth.ErrNativeAdminForumWebDelete.Error()
	}
	flash, err := json.Marshal(struct {
		Message      string
		DeleteResult auth.NativeAdminForumWebDeleteResult
	}{message, result})
	prefix := nativeAdminForumWebContentPrefix(base.global)
	if err != nil || !page.session.SetString(prefix+"Flash", string(flash)) || !page.session.SetString(prefix+"CommandCSRF", "") {
		return Response{}, errors.Join(err, auth.ErrNativeAdminForumWebDelete)
	}
	redirect := page.redirect(returnURL)
	redirect.Status = http.StatusSeeOther
	redirect.Header["Set-Cookie"] = append(redirect.Header["Set-Cookie"], cookies.Header.Values("Set-Cookie")...)
	return redirect, nil
}

var _ auth.NativeAdminForumWebDeleteWriter = (*NativeAdminForumWebDeleteAdapter)(nil)
var _ auth.NativeAdminForumWebDeleteAuthorizer = (*nativeAdminForumWebDeleteAuthorizer)(nil)
var _ auth.NativeAdminForumWebDeleteBinder = (*nativeAdminForumWebDeleteBinder)(nil)
