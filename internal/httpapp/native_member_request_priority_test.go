package httpapp

import (
	"context"
	"net/http"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeMyFilePasswordUsesLatestFormPriority(t *testing.T) {
	s, f := nativeMyFileTestService(t, "1")
	result, err := s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodPost, "&needpassword=wrong", "secret"))
	if err != nil || result.View.Outcome != frontend.MyFileReady || len(f.trace) != 4 {
		t.Fatalf("old query password took precedence: %#v %v", result, err)
	}
	s, f = nativeMyFileTestService(t, "1")
	result, err = s.LoadMyFilePage(context.Background(), nativeMyFileTestRequest(http.MethodPost, "&needpassword=secret", "wrong"))
	if err != nil || result.View.Outcome != frontend.MyFilePasswordRejected || len(f.trace) != 1 {
		t.Fatal("query secret bypassed wrong submitted form password")
	}
}

func TestNativeMemberLoginUsesLatestFormPriority(t *testing.T) {
	s, f := nativeMemberLoginTestService(t)
	result, err := s.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "&action=weixin&logname=other&logpass=wrong&savesid=1", nativeMemberLoginTestForm("0")))
	if err != nil || result.View.Outcome != frontend.LoginAuthenticated || len(f.findNames) != 1 || f.findNames[0].String() != "member" {
		t.Fatalf("ordinary Query-first helper still selected: %#v %v", result, err)
	}
}
