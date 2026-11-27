package httpapp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeWAPLinkAdminManagerState(userID, level, classAdmin string, classID int64) *auth.WAPLinkAdminListState {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdminListState(x("fixture"))
	s.LinkPaths.AdminList = nativeWAPLinkAdminListPath
	s.SiteID, s.SID1 = x("1000"), x("sid-proof")
	s.ClassID = x(strconv.FormatInt(classID, 10))
	s.UserID = x(userID)
	s.User = &auth.WAPUserModel{UserID: mustNativeInt64(userID), SiteID: 1000, ManagerLevel: x(level)}
	s.Site = &auth.WAPUserModel{UserID: 1000, SiteID: 1000}
	s.Class = &auth.WAPClassModel{UserID: 1000, ClassID: classID, TypeID: 6, TypePath: x("link/index.aspx"), Admin: x(classAdmin)}
	return s
}

func mustNativeInt64(value string) int64 {
	n, _ := strconv.ParseInt(value, 10, 64)
	return n
}

func nativeWAPLinkManagerSteps(login func(legacy.Text) error, password func() error) auth.WAPInputManagerActionSteps {
	x := legacy.TextFromString
	return auth.WAPInputManagerActionSteps{
		WAPInputManagerSteps: auth.WAPInputManagerSteps{
			IndexOf: func(source, value legacy.Text) (int, error) {
				return strings.Index(source.String(), value.String()), nil
			},
			Lower: legacy.CLRLowerZhCN,
			StartsWith: func(source, value legacy.Text) (bool, error) {
				return strings.HasPrefix(source.String(), value.String()), nil
			},
			RequestURL: func() (legacy.Text, error) { return x("/link/admin_userlistwap.html"), nil },
		},
		IsLogin:             func(user, _ legacy.Text) error { return login(user) },
		GetLang:             func(value legacy.Text) (legacy.Text, error) { return value, nil },
		ShowTip:             func(_, _ legacy.Text) error { return nil },
		NeedPasswordToAdmin: password,
	}
}

func TestNativeWAPLinkAdminRequestShape(t *testing.T) {
	x := legacy.TextFromString
	v := func(name, value string) legacy.Parameter { return legacy.Parameter{Name: x(name), Value: x(value)} }
	for _, tt := range []struct {
		name, method string
		query, form  legacy.Values
		wantAction   string
		wantErr      bool
	}{
		{"first-page", http.MethodGet, legacy.Values{v("siteid", "1000"), v("classid", "7"), v("getTotal", "12")}, nil, "", false},
		{"pagination-gettotal-is-display-only", http.MethodGet, legacy.Values{v("page", "2"), v("getTotal", "999999")}, nil, "", false},
		{"post-review", http.MethodPost, nil, legacy.Values{v("action", "gocheck"), v("siteid", "1000"), v("classid", "7"), v("id", "5"), v("ishidden", "0"), v("csrf", "token")}, "gocheck", false},
		{"get-mutation", http.MethodGet, legacy.Values{v("action", "gocheck"), v("id", "5"), v("ishidden", "0")}, nil, "", true},
		{"forged-query-mutation-on-post", http.MethodPost, legacy.Values{v("action", "gocheckall")}, legacy.Values{v("siteid", "1000"), v("classid", "7"), v("csrf", "token"), v("ishidden", "0")}, "", true},
		{"query-write-fields", http.MethodPost, legacy.Values{v("csrf", "query-token")}, legacy.Values{v("action", "gocheckall"), v("siteid", "1000"), v("classid", "7"), v("csrf", "token"), v("ishidden", "0")}, "", true},
		{"duplicate-field", http.MethodPost, nil, legacy.Values{v("action", "gocheck"), v("action", "gocheckall")}, "", true},
		{"duplicate-total-alias", http.MethodGet, legacy.Values{v("getTotal", "1"), v("gettotal", "2")}, nil, "", true},
		{"wrong-case-name", http.MethodGet, legacy.Values{v("Action", "class")}, nil, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			action, err := nativeWAPLinkAdminRequest(tt.method, legacy.RequestValues{Query: tt.query, Form: tt.form})
			if (err != nil) != tt.wantErr || action != tt.wantAction {
				t.Fatalf("shape: action=%q err=%v", action, err)
			}
		})
	}
	seen := 0
	read := nativeWAPLinkCountRequestValue(func(legacy.Text) (legacy.Text, error) { seen++; return x("caller-value"), nil })
	if value, err := read(x("getTotal")); err != nil || len(value) != 0 || seen != 0 {
		t.Fatalf("pagination total became writable: %v %v %d", value, err, seen)
	}
}

func TestCheckNativeWAPLinkAdminManagerGuestRedirectAndScopes(t *testing.T) {
	x := legacy.TextFromString
	redirect := errors.New("native login redirect")
	t.Run("guest-reaches-natural-login", func(t *testing.T) {
		s := nativeWAPLinkAdminManagerState("0", "", "", 7)
		s.User = auth.NewWAPUserModel()
		loginCalls, passwordCalls := 0, 0
		steps := nativeWAPLinkManagerSteps(func(user legacy.Text) error {
			loginCalls++
			if user.String() != "0" {
				t.Fatalf("unexpected login identity %q", user)
			}
			return redirect
		}, func() error { passwordCalls++; return nil })
		if _, err := checkNativeWAPLinkAdminManager(s, x("back"), steps); !errors.Is(err, redirect) || loginCalls != 1 || passwordCalls != 0 {
			t.Fatalf("guest did not reach login: %v calls=%d/%d", err, loginCalls, passwordCalls)
		}
		steps.IsLogin = func(_, _ legacy.Text) error { return nil }
		if _, err := checkNativeWAPLinkAdminManager(s, x("back"), steps); !errors.Is(err, errWAPLinkAdminListNativeDenied) || passwordCalls != 0 {
			t.Fatalf("returning guest login did not fail closed: %v password=%d", err, passwordCalls)
		}
	})
	t.Run("class-admin-is-column-only", func(t *testing.T) {
		s := nativeWAPLinkAdminManagerState("42", "04", "|42|", 7)
		passwordCalls := 0
		steps := nativeWAPLinkManagerSteps(func(legacy.Text) error { return nil }, func() error { passwordCalls++; return nil })
		scope, err := checkNativeWAPLinkAdminManager(s, x("back"), steps)
		if err != nil || scope.site != 1000 || scope.column != 7 || passwordCalls != 0 {
			t.Fatalf("class role escaped its column: %#v %v password=%d", scope, err, passwordCalls)
		}
	})
	t.Run("password-confirmed-site-manager-is-site-wide", func(t *testing.T) {
		s := nativeWAPLinkAdminManagerState("43", "01", "", 7)
		passwordCalls := 0
		steps := nativeWAPLinkManagerSteps(func(legacy.Text) error { return nil }, func() error { passwordCalls++; return nil })
		scope, err := checkNativeWAPLinkAdminManager(s, x("back"), steps)
		if err != nil || scope.site != 1000 || scope.column != 0 || passwordCalls != 1 {
			t.Fatalf("password-confirmed manager scope: %#v %v password=%d", scope, err, passwordCalls)
		}
	})
	t.Run("unconfirmed-site-manager-denied", func(t *testing.T) {
		s := nativeWAPLinkAdminManagerState("43", "01", "", 0)
		steps := nativeWAPLinkManagerSteps(func(legacy.Text) error { return nil }, nil)
		if _, err := checkNativeWAPLinkAdminManager(s, x("back"), steps); !errors.Is(err, errWAPLinkAdminListNativeDenied) {
			t.Fatalf("class-zero site access escaped password branch: %v", err)
		}
	})
}

func TestNativeWAPLinkAdminModelsRejectRequestScopeSubstitution(t *testing.T) {
	x := legacy.TextFromString
	for _, mutate := range []func(*auth.WAPLinkAdminListState){
		func(s *auth.WAPLinkAdminListState) { s.SiteID = x("2000") },
		func(s *auth.WAPLinkAdminListState) { s.ClassID = x("8") },
		func(s *auth.WAPLinkAdminListState) { s.Class.UserID = 2000 },
		func(s *auth.WAPLinkAdminListState) { s.Class.TypePath = x("bbs/index.aspx") },
		func(s *auth.WAPLinkAdminListState) { s.LinkPaths.AdminList = "/link/admin_userlistWAP.html" },
	} {
		s := nativeWAPLinkAdminManagerState("43", "01", "", 7)
		mutate(s)
		if _, err := nativeWAPLinkAdminModels(s); !errors.Is(err, errWAPLinkAdminListNativeDenied) {
			t.Errorf("request-substituted site/class accepted: %v", err)
		}
	}
}
