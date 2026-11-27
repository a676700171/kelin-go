package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type forumDeleteHTTPWriter struct {
	authority auth.NativeAdminForumDeleteAuthorizer
	ids       []int64
	closes    int
}

func (w *forumDeleteHTTPWriter) OpenNativeAdminForumDelete(ctx context.Context, r auth.NativeAdminForumDeleteRequest) (auth.NativeAdminForumDeleteLease, error) {
	if _, err := w.authority.AuthorizeNativeAdminForumDeleteBatch(ctx, r); err != nil {
		return nil, err
	}
	return w, nil
}
func (w *forumDeleteHTTPWriter) Apply(ctx context.Context, index int, id int64) (auth.NativeAdminForumDeleteEntry, error) {
	a, err := w.authority.AuthorizeNativeAdminForumDeleteItem(ctx, index, id)
	if err != nil {
		return auth.NativeAdminForumDeleteEntry{}, err
	}
	if err := w.authority.RevalidateNativeAdminForumDelete(ctx, a); err != nil {
		return auth.NativeAdminForumDeleteEntry{}, err
	}
	w.ids = append(w.ids, id)
	return auth.NativeAdminForumDeleteEntry{Index: index, PostID: id, Stage: "complete", Files: auth.NativeAdminForumDeleteFilesReceipt{Confirmed: true}, DatabaseAttempted: true, Confirmed: true, Posts: 1}, nil
}
func (w *forumDeleteHTTPWriter) Close() error { w.closes++; return nil }
func TestNativeAdminForumDeleteHTTPUsesRealLocked00OwnerBinderAndConsumesToken(t *testing.T) {
	lists := 0
	var seen NativeAdminGlobalForumPresentation
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		lists++
		return globalForumBinderPage(f), nil
	}), func(p NativeAdminGlobalForumPresentation) (string, error) { seen = p; return "fixture-only", nil })
	bind, err := s.DeleteBinderFactory()
	if err != nil {
		t.Fatal(err)
	}
	writer := &forumDeleteHTTPWriter{}
	service := &NativeAdminForumDeleteService{reads: reads, bind: bind, command: func(a auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteWriter, error) {
		writer.authority = a
		return writer, nil
	}}
	if err := s.InstallNativeAdminForumDelete(service); err != nil {
		t.Fatal(err)
	}
	first, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
	if err != nil || first.Status != 200 || seen.DeleteToken == "" || lists != 1 {
		t.Fatal(first, err, seen.DeleteToken, lists)
	}
	token := seen.DeleteToken
	form := url.Values{"CommandType": {"Del"}, "hidHangBiaoShis": {"71,8,71"}, "csrf": {token}}
	response, err := s.Handle(context.Background(), globalForumPageTestPOST(session, form, true))
	if err != nil || response.Status != http.StatusSeeOther || !reflect.DeepEqual(writer.ids, []int64{71, 8, 71}) || writer.closes != 1 || lists != 2 {
		t.Fatal(response, err, writer.ids, lists)
	}
	csrf, _ := session.GetString(nativeAdminForumDeleteCSRF)
	reservation, _ := session.GetString(nativeAdminForumDeleteReservation)
	if csrf != "" || reservation != "" {
		t.Fatal("token or private reservation retained")
	}
	replay, err := s.Handle(context.Background(), globalForumPageTestPOST(session, form, true))
	if err != nil || replay.Status != http.StatusForbidden || len(writer.ids) != 3 {
		t.Fatal(replay, err, writer.ids)
	}
	if _, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true)); err != nil || seen.Message == "" {
		t.Fatal("delete result not read back on unchanged page", err, seen.Message)
	}
}
func TestNativeAdminForumDeleteHTTPInputIsNotReviewOrMobileDelete(t *testing.T) {
	base := url.Values{"CommandType": {"Del"}, "hidHangBiaoShis": {"71,8,71"}, "csrf": {"token"}, "chkSelect": {"71", "8", "71"}}
	values, _ := legacy.ParseRequestValues("page=2", []byte(base.Encode()), "utf-8")
	intent, err := nativeAdminForumDeleteInput(values)
	if err != nil || intent.Command != "del" || intent.Selection != "71,8,71" {
		t.Fatal(intent, err)
	}
	for _, command := range []string{"Check", "UnCheck", "godel"} {
		base.Set("CommandType", command)
		values, _ := legacy.ParseRequestValues("", []byte(base.Encode()), "utf-8")
		if _, err := nativeAdminForumDeleteInput(values); !errors.Is(err, auth.ErrNativeAdminForumDeleteInput) {
			t.Fatal(command, err)
		}
	}
	base.Set("CommandType", "Del")
	for _, field := range []string{"siteid", "ActorRole", "userid", "ownerid", "DDL", "action", "needpassword"} {
		base.Set(field, "1")
		values, _ := legacy.ParseRequestValues("", []byte(base.Encode()), "utf-8")
		if _, err := nativeAdminForumDeleteInput(values); err == nil {
			t.Fatal("posted authority admitted", field)
		}
		base.Del(field)
	}
	filtered, err := nativeAdminForumDeleteFilterIntent(intent, legacy.InputFilter{KLIn: "8"})
	if err != nil || filtered.Selection != "71,*,71" {
		t.Fatal(filtered, err)
	}
}
func TestNativeAdminForumDeleteHTTPNoRole01Or04Capability(t *testing.T) {
	for _, role := range []string{"01", "04"} {
		s, reads, _, _, session := globalForumPageTestService(t, role, globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
			t.Fatal("global list called by scoped actor")
			return globalForumBinderPage(f), nil
		}), func(NativeAdminGlobalForumPresentation) (string, error) {
			t.Fatal("global presenter called by scoped actor")
			return "", nil
		})
		called := false
		s.deletion = &NativeAdminForumDeleteService{reads: reads, command: func(auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteWriter, error) {
			called = true
			return nil, nil
		}}
		r, err := s.Handle(context.Background(), globalForumPageTestPOST(session, url.Values{"CommandType": {"Del"}, "hidHangBiaoShis": {"71"}, "csrf": {"fake"}}, true))
		if err != nil || r.Status != 403 || called {
			t.Fatal(role, r, err, called)
		}
	}
}
func TestNativeAdminForumDeleteExistingDisplaySlotUsesRequestTokenOnly(t *testing.T) {
	input := nativeGlobalForumPresenterFixture()
	input.DeleteToken = "real-request-token"
	body, err := NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{})(input)
	if err != nil || !strings.Contains(body, `data-delete-action="/admin/forum.html"`) || !strings.Contains(body, `data-delete-token="real-request-token"`) || strings.Contains(body, `data-pending="delete"`) {
		t.Fatal(body, err)
	}
	input.DeleteToken = ""
	body, err = NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{})(input)
	if err != nil || !strings.Contains(body, `data-pending="delete"`) {
		t.Fatal("actor inferred delete capability", err)
	}
}
