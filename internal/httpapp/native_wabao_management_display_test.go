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

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

type waBaoManagementDisplaySpy struct {
	waBaoHTTPPresentation
	calls        int
	cause        error
	displayError error
	missing      bool
}

func (s *waBaoManagementDisplaySpy) WaBaoManagementPassword(_ context.Context, _ *http.Request, p NativeWaBaoRequest, page frontend.WaBaoPage, failure *NativeWaBaoManagerFailure) (*frontend.WaBaoManagementPasswordView, error) {
	s.calls++
	s.cause = failure
	if s.displayError != nil {
		return nil, s.displayError
	}
	if s.missing {
		return nil, nil
	}
	v := &frontend.WaBaoManagementPasswordView{PageContext: frontend.ClonePageContext(p.Context), Page: page, SourceVersion: "2", Prompt: frontend.WaBaoManagementPasswordPrompt(failure.Outcome), OriginalPromptConfirmed: true, TerminalConfirmed: true}
	if failure.Outcome == "ROLE_FORBIDDEN" {
		v.DenialTitle = "test role denial"
		v.Denial = nativeWaBaoText("test original management denial")
		v.DenialBackURL = nativeWaBaoPath(frontend.WaBaoIndex) + "?siteid=1000&classid=7"
		v.DenialHomeURL = "/wapindex.html?siteid=1000"
	} else {
		v.FormActionURL = nativeWaBaoPath(page)
		v.HomeURL = "/wapindex.html?siteid=1000"
		v.ClientIP = "127.0.0.1"
	}
	return v, nil
}

func TestNativeWaBaoTypedManagerFailuresReachOriginalPresentationWithoutQueries(t *testing.T) {
	for _, page := range []frontend.WaBaoPage{frontend.WaBaoRebate, frontend.WaBaoRanking} {
		for _, tc := range []struct {
			outcome auth.NativeMemberPasswordGateOutcome
			status  int
		}{
			{auth.NativeMemberPasswordRequired, 200}, {auth.NativeMemberPasswordRejected, 200},
			{auth.NativeMemberPasswordLoginRequired, 302}, {"ROLE_FORBIDDEN", 403},
		} {
			t.Run(string(page)+"/"+string(tc.outcome), func(t *testing.T) {
				service, store, manager, _, releases := waBaoHTTPBaseline(t)
				failure := &NativeWaBaoManagerFailure{Outcome: tc.outcome}
				manager.fail = failure
				display := &waBaoManagementDisplaySpy{}
				service.Presentation = display
				request := httptest.NewRequest(http.MethodGet, nativeWaBaoPath(page)+"?siteid=1000&classid=7&type=2", nil)
				result, err := service.LoadWaBaoPage(context.Background(), request, page)
				wantCalls := 1
				if tc.status == 302 {
					wantCalls = 0
				}
				if err != nil || result.Status != tc.status || display.calls != wantCalls || store.rankCalls != 0 || manager.calls != 1 || *releases != 1 {
					t.Fatal(result, err, display, store, manager, *releases)
				}
				if !reflect.DeepEqual(result.View, frontend.WaBaoView{}) {
					t.Fatal("terminal gate retained ordinary body", result.View)
				}
				if tc.status == 302 {
					if err = frontend.ValidateWaBaoLoginRedirectResult(result); err != nil {
						t.Fatal(err)
					}
				} else {
					if display.cause != failure {
						t.Fatal("typed gate not projected")
					}
					if err = frontend.ValidateWaBaoManagementPasswordResult(result, page); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestNativeWaBaoPOSTManagerPromptStopsBeforeRebateAndReleasesOnce(t *testing.T) {
	service, store, manager, _, releases := waBaoHTTPBaseline(t)
	manager.fail = &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordRequired}
	display := &waBaoManagementDisplaySpy{}
	service.Presentation = display
	waBaoAttachTestSession(t, service)
	q := url.Values{"siteid": {"1000"}, "classid": {"7"}, "sid": {"sid"}, "action": {"gomod"}, "type": {"1"}, "num": {"0"}, "per": {"2"}, "message": {"original [per] [money]"}}
	request := httptest.NewRequest(http.MethodPost, nativeWaBaoPath(frontend.WaBaoRebate), strings.NewReader(q.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result, err := service.SubmitWaBaoRebate(context.Background(), request, frontend.WaBaoRebateCommand{SiteID: "1000", ClassID: "7", SID: "sid", Action: "gomod", Type: "1", Num: "0", Percent: "2", Message: "original [per] [money]"})
	if err != nil || result.Status != 200 || result.View.Info != "" || result.View.MutationCommitted || result.View.OriginalNoMutationSuccessConfirmed || display.calls != 1 || store.rankCalls != 0 || manager.calls != 1 || *releases != 1 {
		t.Fatal(result, err, store, manager, *releases)
	}
	if result.PasswordChallenge == nil || !reflect.DeepEqual(result.View, frontend.WaBaoView{}) {
		t.Fatal(result)
	}
	if err := frontend.ValidateWaBaoManagementPasswordResult(result, frontend.WaBaoRebate); err != nil {
		t.Fatal(err)
	}
}

func TestNativeWaBaoManagerDisplayMissingOrFailedCannotBecomeNormalSuccess(t *testing.T) {
	for _, kind := range []string{"nil", "error", "untyped", "unexpected-outcome"} {
		t.Run(kind, func(t *testing.T) {
			service, store, manager, _, releases := waBaoHTTPBaseline(t)
			sentinel := errors.New("test private internal detail")
			manager.fail = &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordRejected}
			display := &waBaoManagementDisplaySpy{}
			service.Presentation = display
			switch kind {
			case "nil":
				display.missing = true
			case "error":
				display.displayError = sentinel
			case "untyped":
				manager.fail = sentinel
			case "unexpected-outcome":
				manager.fail = &NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordGranted}
			}
			request := httptest.NewRequest(http.MethodGet, nativeWaBaoPath(frontend.WaBaoRebate)+"?siteid=1000&classid=7", nil)
			result, err := service.LoadWaBaoPage(context.Background(), request, frontend.WaBaoRebate)
			if err == nil || store.rankCalls != 0 || *releases != 1 || result.View.Info == "OK" || result.View.MutationCommitted || result.View.OriginalNoMutationSuccessConfirmed {
				t.Fatal(result, err, store, *releases)
			}
			if (kind == "untyped" || kind == "unexpected-outcome") && display.calls != 0 {
				t.Fatal("arbitrary error entered the original management formatter", display.calls)
			}
		})
	}
}
